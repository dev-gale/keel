package payload

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	version      = "v1"
	protocol     = "keel/payload/" + version
	keyTTL       = 5 * time.Minute
	maxKeys      = 4096
	maxRequests  = 256
	keyIDSize    = 16
	keyBodyLimit = 1024
)

var wireEncoding = base64.RawURLEncoding.Strict()

type Transport struct {
	logger   *slog.Logger
	disabled bool
	mu       sync.Mutex
	keys     map[string]*channel
}

// Option customizes a Transport.
type Option func(*Transport)

// WithoutEncryption leaves /api/v1 in plaintext for local debugging.
func WithoutEncryption() Option {
	return func(t *Transport) {
		t.disabled = true
	}
}

type channel struct {
	request, response cipher.AEAD
	expires           time.Time
	mu                sync.Mutex
	used              [maxRequests / 64]uint64
}

func New(logger *slog.Logger, opts ...Option) *Transport {
	transport := &Transport{logger: logger, keys: make(map[string]*channel)}
	for _, opt := range opts {
		opt(transport)
	}
	return transport
}

func (t *Transport) Handshake(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if t.disabled {
		c.JSON(http.StatusOK, gin.H{"version": version, "disabled": true})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, keyBodyLimit)
	var input struct {
		Version   string `json:"version"`
		PublicKey string `json:"public_key"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || input.Version != version {
		reject(c, http.StatusBadRequest)
		return
	}
	publicBytes, err := wireEncoding.DecodeString(input.PublicKey)
	if err != nil {
		reject(c, http.StatusBadRequest)
		return
	}
	peer, err := ecdh.P256().NewPublicKey(publicBytes)
	if err != nil {
		reject(c, http.StatusBadRequest)
		return
	}
	private, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		reject(c, http.StatusInternalServerError)
		return
	}
	secret, err := private.ECDH(peer)
	if err != nil {
		reject(c, http.StatusBadRequest)
		return
	}
	defer clear(secret)
	var salt [keyIDSize]byte
	rand.Read(salt[:])
	id := wireEncoding.EncodeToString(salt[:])
	request, err := derive(secret, salt[:], "request")
	if err != nil {
		reject(c, http.StatusInternalServerError)
		return
	}
	response, err := derive(secret, salt[:], "response")
	if err != nil {
		reject(c, http.StatusInternalServerError)
		return
	}
	if !t.register(id, request, response) {
		reject(c, http.StatusServiceUnavailable)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"version": version, "key_id": id, "public_key": wireEncoding.EncodeToString(private.PublicKey().Bytes()),
		"ttl_seconds": int(keyTTL / time.Second), "max_requests": maxRequests,
	})
}

func derive(secret, salt []byte, direction string) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, secret, salt, protocol+" "+direction, 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (t *Transport) register(id string, request, response cipher.AEAD) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.keys) >= maxKeys || t.keys[id] != nil {
		return false
	}
	t.keys[id] = &channel{request: request, response: response, expires: time.Now().Add(keyTTL)}
	time.AfterFunc(keyTTL, func() {
		t.mu.Lock()
		delete(t.keys, id)
		t.mu.Unlock()
	})
	return true
}

func (t *Transport) lookup(id string) *channel {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.keys[id]
}

func (k *channel) claim(sequence int) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	word := &k.used[sequence/64]
	bit := uint64(1) << (sequence % 64)
	if *word&bit != 0 || !time.Now().Before(k.expires) {
		return false
	}
	*word |= bit
	return true
}
