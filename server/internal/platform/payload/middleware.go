package payload

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"mime"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
	"keel/server/internal/shared/response"
)

const (
	Header = "X-Payload"

	binaryType      = "application/octet-stream"
	maxRequestBody  = 2 << 20
	maxResponseBody = 8 << 20
	maxContentType  = 1024
	tagSize         = 16
)

// Middleware wraps the API group before auth, policy, and business handlers.
func (t *Transport) Middleware(uploadLimit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if t.disabled || exempt(c) {
			c.Next()
			return
		}
		r := c.Request
		parts := strings.SplitN(r.Header.Get(Header), ".", 5)
		if len(parts) < 3 || len(parts) > 4 || parts[0] != version || len(parts[1]) != wireEncoding.EncodedLen(keyIDSize) {
			reject(c, http.StatusPreconditionRequired)
			return
		}
		sequence, err := strconv.Atoi(parts[2])
		if err != nil || sequence < 0 || sequence >= maxRequests || strconv.Itoa(sequence) != parts[2] {
			reject(c, http.StatusBadRequest)
			return
		}
		key := t.lookup(parts[1])
		if key == nil || !time.Now().Before(key.expires) {
			reject(c, http.StatusPreconditionRequired)
			return
		}
		var nonce [12]byte
		binary.BigEndian.PutUint32(nonce[8:], uint32(sequence))
		aad := strings.Join([]string{protocol, "request", parts[1], r.Method, r.URL.RequestURI(),
			r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key")}, "\n")
		limit := int64(maxRequestBody)
		if r.Method == http.MethodPost && c.FullPath() == "/api/v1/files" {
			limit = uploadLimit
		}
		ciphertext, err := readCiphertext(c, parts, limit)
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				reject(c, http.StatusRequestEntityTooLarge)
			} else {
				reject(c, http.StatusBadRequest)
			}
			return
		}
		plain, err := key.request.Open(ciphertext[:0], nonce[:], ciphertext, []byte(aad))
		if err != nil {
			reject(c, http.StatusBadRequest)
			return
		}
		if status := restoreBody(r, plain, len(parts) == 4, limit); status != 0 {
			reject(c, status)
			return
		}
		if !key.claim(sequence) {
			reject(c, http.StatusConflict)
			return
		}
		t.writeResponse(c, key, nonce[:], aad)
	}
}

func exempt(c *gin.Context) bool {
	if c.Request.Method != http.MethodGet {
		return false
	}
	switch c.FullPath() {
	case "/api/v1/auth/oidc/:provider/login", "/api/v1/auth/oidc/:provider/callback", "/api/v1/files/:id/download":
		return true
	}
	return false
}

func reject(c *gin.Context, status int) {
	c.AbortWithStatus(status)
}

func readCiphertext(c *gin.Context, parts []string, limit int64) ([]byte, error) {
	r := c.Request
	if len(parts) == 4 {
		if r.ContentLength != 0 || len(parts[3]) != wireEncoding.EncodedLen(tagSize) {
			return nil, errors.New("expected bodyless payload proof")
		}
		return wireEncoding.DecodeString(parts[3])
	}
	if r.Header.Get("Content-Type") != binaryType || r.Method == http.MethodGet || r.Method == http.MethodHead {
		return nil, errors.New("expected encrypted request body")
	}
	return io.ReadAll(http.MaxBytesReader(c.Writer, r.Body, limit+maxContentType+1+tagSize))
}

func restoreBody(r *http.Request, plain []byte, proofOnly bool, limit int64) int {
	r.Header.Del("Content-Length")
	r.Header.Del("Content-Encoding")
	r.TransferEncoding = nil
	if proofOnly {
		r.Header.Del("Content-Type")
		r.Body = http.NoBody
		r.ContentLength = 0
		return 0
	}
	contentType, body, found := bytes.Cut(plain, []byte{'\n'})
	if !found || len(contentType) > maxContentType {
		return http.StatusBadRequest
	}
	if _, _, err := mime.ParseMediaType(string(contentType)); err != nil {
		return http.StatusBadRequest
	}
	if int64(len(body)) > limit {
		return http.StatusRequestEntityTooLarge
	}
	r.Header.Set("Content-Type", string(contentType))
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	return 0
}

func (t *Transport) writeResponse(c *gin.Context, key *channel, nonce []byte, aad string) {
	original := c.Writer
	headers := original.Header().Clone()
	buffer := &bufferedWriter{ResponseWriter: original, status: original.Status()}
	c.Writer = buffer
	defer func() {
		if recovered := recover(); recovered != nil {
			t.logger.Error("panic recovered", "panic", recovered, "request_id", contextx.RequestID(c.Request.Context()), "stack", string(debug.Stack()))
			buffer.failed = true
		}
		if buffer.failed {
			clear(original.Header())
			for name, values := range headers {
				original.Header()[name] = values
			}
			buffer.body.Reset()
			buffer.written = false
			response.Fail(c, apperror.Internal(nil))
		}
		c.Writer = original
		status := buffer.Status()
		responseAAD := []byte(aad + "\nresponse\n" + strconv.Itoa(status))
		c.Header("Cache-Control", "no-store")
		for _, name := range []string{"Content-Length", "Content-Encoding", "Content-Type", "ETag"} {
			original.Header().Del(name)
		}
		if c.Request.Method == http.MethodHead || status == http.StatusNoContent || status == http.StatusResetContent || status == http.StatusNotModified {
			tag := key.response.Seal(nil, nonce, nil, responseAAD)
			c.Header(Header, version+"."+wireEncoding.EncodeToString(tag))
			c.Status(status)
			return
		}
		ciphertext := key.response.Seal(nil, nonce, buffer.body.Bytes(), responseAAD)
		c.Header(Header, version)
		c.Data(status, binaryType, ciphertext)
	}()
	c.Next()
}
