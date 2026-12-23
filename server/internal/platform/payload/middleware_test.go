package payload

import (
	"bytes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

const echoPath = "/api/v1/echo?q=%E5%AD%97&value=a+b"

func testRouter() (*Transport, *gin.Engine, *atomic.Int32) {
	transport := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	router := gin.New()
	router.POST("/api/v1/auth/payload-key", transport.Handshake)
	router.GET("/health/live", func(c *gin.Context) { c.String(200, "ok") })
	api := router.Group("/api/v1", transport.Middleware(3<<20))
	var handled atomic.Int32
	api.POST("/echo", func(c *gin.Context) {
		handled.Add(1)
		var body struct{ Value string }
		if err := c.ShouldBindJSON(&body); err != nil {
			c.String(400, "bad DTO")
			return
		}
		c.JSON(201, gin.H{"got": body.Value, "query": c.Query("q")})
	})
	api.POST("/auth/refresh", func(c *gin.Context) {
		if cookie, _ := c.Cookie("refresh"); cookie != "old" {
			c.JSON(401, gin.H{"message": "missing cookie"})
			return
		}
		c.SetCookie("refresh", "new", 1800, "/api/v1/auth", "", true, true)
		c.JSON(200, gin.H{"access_token": "opaque-access"})
	})
	api.GET("/empty", func(c *gin.Context) { c.Status(204) })
	api.GET("/panic", func(c *gin.Context) {
		c.Header("Set-Cookie", "partial=do-not-send")
		c.String(200, "partial sensitive response")
		c.Writer.Flush()
		panic("test partial response")
	})
	api.POST("/files", func(c *gin.Context) {
		if file, err := c.FormFile("file"); err != nil || file.Filename != "test.txt" {
			c.Status(400)
			return
		}
		c.JSON(200, gin.H{"source": c.PostForm("source")})
	})
	api.GET("/files/:id/download", func(c *gin.Context) { c.String(200, "file bytes") })
	api.GET("/auth/oidc/:provider/login", func(c *gin.Context) { c.Redirect(302, "/provider") })
	api.GET("/auth/oidc/:provider/callback", func(c *gin.Context) { c.Redirect(302, "/") })
	return transport, router, &handled
}

type testPeer struct {
	id                string
	request, response cipher.AEAD
}

func handshake(t *testing.T, router http.Handler) testPeer {
	t.Helper()
	private, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"version":"v1","public_key":%q}`, wireEncoding.EncodeToString(private.PublicKey().Bytes()))
	w := perform(router, httptest.NewRequest(http.MethodPost, "/api/v1/auth/payload-key", strings.NewReader(body)))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("handshake status %d, body %s", w.Code, w.Body)
	}
	var reply struct {
		ID  string `json:"key_id"`
		Key string `json:"public_key"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	publicBytes, err := wireEncoding.DecodeString(reply.Key)
	if err != nil {
		t.Fatal(err)
	}
	public, err := ecdh.P256().NewPublicKey(publicBytes)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := private.ECDH(public)
	if err != nil {
		t.Fatal(err)
	}
	salt, err := wireEncoding.DecodeString(reply.ID)
	if err != nil {
		t.Fatal(err)
	}
	request, err := derive(secret, salt, "request")
	if err != nil {
		t.Fatal(err)
	}
	response, err := derive(secret, salt, "response")
	if err != nil {
		t.Fatal(err)
	}
	return testPeer{reply.ID, request, response}
}

func (p testPeer) seal(method, path string, sequence uint32, body []byte) (*http.Request, []byte, string) {
	nonce := make([]byte, 12)
	binary.BigEndian.PutUint32(nonce[8:], sequence)
	aad := "keel/payload/v1\nrequest\n" + p.id + "\n" + method + "\n" + path + "\nBearer opaque\n"
	sealed := p.request.Seal(nil, nonce, body, []byte(aad))
	marker := fmt.Sprintf("v1.%s.%d", p.id, sequence)
	var encrypted io.Reader
	if len(body) == 0 {
		marker += "." + wireEncoding.EncodeToString(sealed)
	} else {
		encrypted = bytes.NewReader(sealed)
	}
	r := httptest.NewRequest(method, path, encrypted)
	r.Header.Set(Header, marker)
	r.Header.Set("Authorization", "Bearer opaque")
	if encrypted != nil {
		r.Header.Set("Content-Type", "application/octet-stream")
	}
	return r, nonce, aad
}

func (p testPeer) open(t *testing.T, w *httptest.ResponseRecorder, nonce []byte, aad string, status int) string {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, want %d", w.Code, status)
	}
	marker := w.Header().Get(Header)
	sealed := w.Body.Bytes()
	if status == 204 {
		if !strings.HasPrefix(marker, "v1.") || len(sealed) != 0 {
			t.Fatalf("invalid empty response: %q", marker)
		}
		var err error
		sealed, err = wireEncoding.DecodeString(strings.TrimPrefix(marker, "v1."))
		if err != nil {
			t.Fatal(err)
		}
	} else if marker != "v1" || w.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("unencrypted response: %v", w.Header())
	}
	plain, err := p.response.Open(nil, nonce, sealed, []byte(fmt.Sprintf("%s\nresponse\n%d", aad, status)))
	if err != nil {
		t.Fatal(err)
	}
	return string(plain)
}

func perform(router http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	return w
}

func TestEncryptedRoundTrip(t *testing.T) {
	_, router, _ := testRouter()
	peer := handshake(t, router)
	r, nonce, aad := peer.seal("POST", echoPath, 0, []byte("application/json\n{\"value\":\"private message\"}"))
	w := perform(router, r)
	if bytes.Contains(w.Body.Bytes(), []byte("private message")) {
		t.Fatal("response exposed plaintext")
	}
	if got := peer.open(t, w, nonce, aad, 201); got != `{"got":"private message","query":"字"}` {
		t.Fatalf("response: %s", got)
	}
	r, nonce, aad = peer.seal("POST", "/api/v1/auth/refresh", 1, nil)
	r.AddCookie(&http.Cookie{Name: "refresh", Value: "old"})
	w = perform(router, r)
	if got := peer.open(t, w, nonce, aad, 200); got != `{"access_token":"opaque-access"}` {
		t.Fatalf("refresh response: %s", got)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].Value != "new" {
		t.Fatalf("refresh cookie: %v", cookies)
	}
	r, nonce, aad = peer.seal("POST", "/api/v1/auth/refresh", 2, nil)
	if got := peer.open(t, perform(router, r), nonce, aad, 401); !strings.Contains(got, "missing cookie") {
		t.Fatalf("auth failure: %s", got)
	}
	r, nonce, aad = peer.seal("GET", "/api/v1/empty", 3, nil)
	if got := peer.open(t, perform(router, r), nonce, aad, 204); got != "" {
		t.Fatal("expected authenticated empty response")
	}
}

func TestEncryptedRejectionAndReplay(t *testing.T) {
	transport, router, handled := testRouter()
	peer := handshake(t, router)
	other := handshake(t, router)
	wrongKey := testPeer{id: peer.id, request: other.request}
	body := []byte("application/json\n{\"value\":\"secret\"}")
	assertRejected := func(r *http.Request, status int) {
		t.Helper()
		w := perform(router, r)
		if w.Code != status || w.Body.Len() != 0 || w.Header().Get(Header) != "" {
			t.Fatalf("expected empty %d, got %d (%s)", status, w.Code, w.Body)
		}
	}
	assertRejected(httptest.NewRequest("POST", echoPath, bytes.NewReader(body)), 428)
	r, _, _ := wrongKey.seal("POST", echoPath, 0, body)
	assertRejected(r, 400)
	r, _, _ = peer.seal("POST", echoPath, 0, body)
	r.URL.RawQuery = "q=tampered"
	assertRejected(r, 400)
	r, _, _ = peer.seal("POST", echoPath, 0, body)
	r.Header.Set("Authorization", "Bearer tampered")
	assertRejected(r, 400)
	if handled.Load() != 0 {
		t.Fatal("handler ran for a rejected request")
	}
	var concurrent sync.WaitGroup
	statuses := make(chan int, 8)
	for range cap(statuses) {
		concurrent.Go(func() {
			r, _, _ := peer.seal("POST", echoPath, 0, body)
			statuses <- perform(router, r).Code
		})
	}
	concurrent.Wait()
	close(statuses)
	for status := range statuses {
		if status != 201 && status != 409 {
			t.Fatalf("unexpected replay status %d", status)
		}
	}
	if handled.Load() != 1 {
		t.Fatalf("handler ran %d times", handled.Load())
	}
	transport.lookup(peer.id).expires = time.Now().Add(-time.Second)
	r, _, _ = peer.seal("POST", echoPath, 1, body)
	assertRejected(r, 428)
}

func TestExemptRoutesAndMultipart(t *testing.T) {
	_, router, _ := testRouter()
	for path, expected := range map[string]int{
		"/health/live": 200, "/api/v1/files/1/download": 200,
		"/api/v1/auth/oidc/test/login": 302, "/api/v1/auth/oidc/test/callback": 302,
	} {
		w := perform(router, httptest.NewRequest("GET", path, nil))
		if w.Code != expected || w.Header().Get(Header) != "" {
			t.Errorf("%s: status=%d headers=%v", path, w.Code, w.Header())
		}
	}
	if w := perform(router, httptest.NewRequest("GET", "/api/v1/empty", nil)); w.Code != 428 {
		t.Fatalf("protected GET was not rejected: %d", w.Code)
	}
	peer := handshake(t, router)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	fmt.Fprintln(&body, form.FormDataContentType())
	file, err := form.CreateFormFile("file", "test.txt")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(file, "private file")
	if err := form.WriteField("source", "upload"); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	r, nonce, aad := peer.seal("POST", "/api/v1/files", 0, body.Bytes())
	if got := peer.open(t, perform(router, r), nonce, aad, 200); got != `{"source":"upload"}` {
		t.Fatalf("multipart response: %s", got)
	}
}

func TestPanicResponseStaysEncrypted(t *testing.T) {
	_, router, _ := testRouter()
	peer := handshake(t, router)
	r, nonce, aad := peer.seal("GET", "/api/v1/panic", 0, nil)
	w := perform(router, r)
	if result := peer.open(t, w, nonce, aad, 500); strings.Contains(result, "partial") || w.Header().Get("Set-Cookie") != "" {
		t.Fatal("partial response survived panic")
	}
}

func TestDisabledTransportServesPlaintext(t *testing.T) {
	transport := New(slog.New(slog.NewTextHandler(io.Discard, nil)), WithoutEncryption())
	router := gin.New()
	router.POST("/api/v1/auth/payload-key", transport.Handshake)
	api := router.Group("/api/v1", transport.Middleware(1<<20))
	api.POST("/echo", func(c *gin.Context) {
		var body struct{ Value string }
		if err := c.ShouldBindJSON(&body); err != nil {
			c.String(http.StatusBadRequest, "bad DTO")
			return
		}
		c.JSON(http.StatusCreated, gin.H{"got": body.Value})
	})

	w := perform(router, httptest.NewRequest(http.MethodPost, "/api/v1/auth/payload-key", strings.NewReader(`{"version":"v1","public_key":"ignored"}`)))
	if w.Code != http.StatusOK || w.Header().Get(Header) != "" {
		t.Fatalf("handshake: status=%d headers=%v", w.Code, w.Header())
	}
	var reply struct {
		Version  string `json:"version"`
		Disabled bool   `json:"disabled"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || reply.Version != "v1" || !reply.Disabled {
		t.Fatalf("unexpected handshake reply: %s", w.Body.String())
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/echo", strings.NewReader(`{"value":"plain"}`))
	request.Header.Set("Content-Type", "application/json")
	w = perform(router, request)
	if w.Code != http.StatusCreated || w.Header().Get(Header) != "" || !strings.Contains(w.Body.String(), `"got":"plain"`) {
		t.Fatalf("plaintext request failed: status=%d headers=%v body=%s", w.Code, w.Header(), w.Body.String())
	}
}
