// Package captcha issues arithmetic captchas and enforces login rate limits.
package captcha

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"keel/server/internal/config"
	"keel/server/internal/platform/auth/token"
	"keel/server/internal/platform/observability"
)

// Captcha is the challenge payload returned to the login screen.
type Captcha struct {
	Enabled bool   `json:"enabled"`
	ID      string `json:"captcha_id,omitempty"`
	Image   string `json:"image,omitempty"`
}

// Service owns captcha storage and the per-IP and per-account login counters.
type Service struct {
	redis   *redis.Client
	cfg     *config.AuthConfig
	tokens  *token.Manager
	metrics *observability.Metrics
}

func New(redisClient *redis.Client, cfg *config.AuthConfig, tokens *token.Manager, metrics *observability.Metrics) *Service {
	return &Service{redis: redisClient, cfg: cfg, tokens: tokens, metrics: metrics}
}

// New issues a captcha challenge, or reports that captcha is disabled.
func (s *Service) New(ctx context.Context) (Captcha, error) {
	if !s.cfg.CaptchaEnabled {
		return Captcha{Enabled: false}, nil
	}
	a, err := rand.Int(rand.Reader, big.NewInt(9))
	if err != nil {
		return Captcha{}, err
	}
	b, err := rand.Int(rand.Reader, big.NewInt(9))
	if err != nil {
		return Captcha{}, err
	}
	answer := fmt.Sprint(a.Int64() + b.Int64())
	id := uuid.NewString()
	if err := s.redis.Set(ctx, "auth:captcha:"+id, s.tokens.CaptchaAnswer(id, answer), 2*time.Minute).Err(); err != nil {
		return Captcha{}, err
	}
	question := fmt.Sprintf("%d + %d = ?", a.Int64(), b.Int64())
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="140" height="48"><rect width="100%%" height="100%%" rx="8" fill="#f2f5fa"/><path d="M8 18L132 14M5 34L134 30" stroke="#91a4bd" stroke-width="1"/><text x="18" y="33" font-family="monospace" font-size="22" font-weight="700" fill="#20304a" transform="rotate(-3 18 33)">%s</text></svg>`, question)
	return Captcha{Enabled: true, ID: id, Image: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))}, nil
}

// Verify consumes a captcha answer. A disabled captcha always verifies.
func (s *Service) Verify(ctx context.Context, id, answer string) bool {
	if !s.cfg.CaptchaEnabled {
		return true
	}
	if id == "" || strings.TrimSpace(answer) == "" {
		return false
	}
	key := "auth:captcha:" + id
	expected, err := s.redis.Get(ctx, key).Result()
	if err != nil {
		return false
	}
	s.redis.Del(ctx, key)
	return hmac.Equal([]byte(expected), []byte(s.tokens.CaptchaAnswer(id, strings.TrimSpace(answer))))
}

// Allowed reports whether neither the IP nor the account is rate limited.
func (s *Service) Allowed(ctx context.Context, ip, username string) bool {
	for _, key := range rateKeys(ip, username) {
		count, err := s.redis.Get(ctx, key).Int64()
		if err == nil && count >= s.cfg.LoginMaxFailures {
			return false
		}
	}
	return true
}

// RecordFailure increments every login failure counter for the pair.
func (s *Service) RecordFailure(ctx context.Context, ip, username string) {
	for _, key := range rateKeys(ip, username) {
		pipe := s.redis.Pipeline()
		pipe.Incr(ctx, key)
		pipe.Expire(ctx, key, s.cfg.LoginWindow.Duration)
		_, _ = pipe.Exec(ctx)
	}
	s.metrics.LoginFailed()
}

// ClearFailures resets the counters after a successful password check.
func (s *Service) ClearFailures(ctx context.Context, ip, username string) {
	s.redis.Del(ctx, rateKeys(ip, username)...)
}

func rateKeys(ip, username string) []string {
	name := strings.ToLower(username)
	return []string{
		"auth:login:rl:" + ip + ":" + name,
		"auth:login:rl:user:" + name,
		"auth:login:rl:ip:" + ip,
	}
}
