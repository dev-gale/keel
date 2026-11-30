// Package token issues opaque bearer tokens and derives the keyed hashes that
// are persisted in PostgreSQL and used as Redis key material. It is a leaf
// package so every auth sub-package can share one hashing scheme.
package token

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"time"
)

// Manager issues tokens and hashes them with the server secret.
type Manager struct {
	secret []byte
}

func NewManager(secret string) *Manager {
	return &Manager{secret: []byte(secret)}
}

// NewToken returns a 256-bit URL-safe random token.
func (m *Manager) NewToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// Hash returns the hex HMAC-SHA256 of token under the server secret.
func (m *Manager) Hash(token string) string {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

// CaptchaAnswer binds a captcha id to its expected answer.
func (m *Manager) CaptchaAnswer(id, answer string) string {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = fmt.Fprintf(mac, "%s:%s", id, answer)
	return hex.EncodeToString(mac.Sum(nil))
}

// Expired reports whether an absolute expiry instant has already passed.
func Expired(t time.Time) bool {
	return !t.After(time.Now())
}
