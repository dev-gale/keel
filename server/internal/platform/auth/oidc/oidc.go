// Package oidc implements OIDC provider discovery, the authorize callback and
// external identity linking.
package oidc

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"
	"gorm.io/gorm"

	"keel/server/internal/config"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth/session"
	"keel/server/internal/platform/auth/token"
	"keel/server/internal/shared/apperror"
)

// stateTTL bounds how long a pending authorize round-trip stays valid.
const stateTTL = 10 * time.Minute

type provider struct {
	config   config.OIDCProviderConfig
	provider *gooidc.Provider
	verifier *gooidc.IDTokenVerifier
	oauth    *oauth2.Config
}

// State is the Redis payload binding a state token to its nonce and PKCE
// verifier. It is exported so the auth facade and its tests can decode it.
type State struct {
	Provider   string    `json:"provider"`
	Nonce      string    `json:"nonce"`
	Verifier   string    `json:"verifier"`
	LinkUserID int64     `json:"link_user_id,omitempty"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// Service owns provider registry and the callback exchange.
type Service struct {
	db         *gorm.DB
	redis      *redis.Client
	cfg        config.OIDCConfig
	providers  map[string]*provider
	tokens     *token.Manager
	logger     *slog.Logger
	login      LoginCompleter
	identities *Identities
}

// ProviderView is the public provider descriptor.
type ProviderView struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	LoginURL    string `json:"login_url"`
}

// CallbackResult is the outcome of an authorize callback.
type CallbackResult struct {
	Login      *session.LoginResult
	LinkUserID int64
	Provider   string
}

// LoginCompleter finishes authentication for an already resolved local user.
// It is implemented by the auth facade because login orchestration combines
// profile, MFA policy and session issuance.
type LoginCompleter interface {
	CompleteAuthentication(ctx context.Context, user model.User, ip, userAgent, deviceName, method string) (*session.LoginResult, error)
}

func NewService(ctx context.Context, db *gorm.DB, redisClient *redis.Client, cfg config.OIDCConfig, tokens *token.Manager, identities *Identities, login LoginCompleter, logger *slog.Logger) (*Service, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	service := &Service{
		db: db, redis: redisClient, cfg: cfg, providers: make(map[string]*provider),
		tokens: tokens, logger: logger, login: login, identities: identities,
	}
	for _, providerConfig := range cfg.Providers {
		discoveryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		discovered, err := gooidc.NewProvider(discoveryCtx, providerConfig.Issuer)
		cancel()
		if err != nil {
			return nil, fmt.Errorf("discover OIDC provider %q: %w", providerConfig.Name, err)
		}
		displayName := providerConfig.DisplayName
		if displayName == "" {
			displayName = providerConfig.Name
		}
		service.providers[providerConfig.Name] = &provider{
			config:   providerConfig,
			provider: discovered,
			verifier: discovered.Verifier(&gooidc.Config{ClientID: providerConfig.ClientID}),
			oauth: &oauth2.Config{
				ClientID: providerConfig.ClientID, ClientSecret: providerConfig.ClientSecret,
				Endpoint: discovered.Endpoint(), RedirectURL: providerConfig.RedirectURL,
				Scopes: providerConfig.Scopes,
			},
		}
		scopes, _ := json.Marshal(providerConfig.Scopes)
		var record model.AuthProvider
		err = db.WithContext(ctx).Where("name = ?", providerConfig.Name).First(&record).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			record = model.AuthProvider{Name: providerConfig.Name, DisplayName: displayName, Issuer: providerConfig.Issuer, ClientID: providerConfig.ClientID, ScopesJSON: string(scopes), Status: "enabled"}
			if err := db.WithContext(ctx).Create(&record).Error; err != nil {
				return nil, err
			}
		} else if err != nil {
			return nil, err
		} else if err := db.WithContext(ctx).Model(&record).Updates(map[string]any{
			"display_name": displayName, "issuer": providerConfig.Issuer, "client_id": providerConfig.ClientID,
			"scopes_json": string(scopes), "status": "enabled",
		}).Error; err != nil {
			return nil, err
		}
	}
	return service, nil
}

// Logger exposes the service logger to the HTTP layer.
func (s *Service) Logger() *slog.Logger { return s.logger }

// Providers lists the enabled providers.
func (s *Service) Providers() []ProviderView {
	result := make([]ProviderView, 0, len(s.providers))
	for _, entry := range s.providers {
		displayName := entry.config.DisplayName
		if displayName == "" {
			displayName = entry.config.Name
		}
		result = append(result, ProviderView{
			Name: entry.config.Name, DisplayName: displayName,
			LoginURL: "/api/v1/auth/oidc/" + entry.config.Name + "/login",
		})
	}
	return result
}

// LoginURL builds the authorize URL and stores state, nonce and PKCE verifier.
func (s *Service) LoginURL(ctx context.Context, name string, linkUserID int64) (string, error) {
	entry, ok := s.providers[name]
	if !ok {
		return "", apperror.NotFound("OIDC provider not found")
	}
	stateToken, err := s.tokens.NewToken()
	if err != nil {
		return "", err
	}
	nonce, err := s.tokens.NewToken()
	if err != nil {
		return "", err
	}
	verifier, err := s.tokens.NewToken()
	if err != nil {
		return "", err
	}
	payload, _ := json.Marshal(State{
		Provider: name, Nonce: nonce, Verifier: verifier, LinkUserID: linkUserID,
		ExpiresAt: time.Now().Add(stateTTL),
	})
	if err := s.redis.Set(ctx, "auth:oidc:state:"+s.tokens.Hash(stateToken), payload, stateTTL).Err(); err != nil {
		return "", err
	}
	challengeHash := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(challengeHash[:])
	return entry.oauth.AuthCodeURL(stateToken,
		gooidc.Nonce(nonce),
		oauth2.SetAuthURLParam("code_challenge", challenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	), nil
}

// Callback exchanges the authorization code, verifies the ID token and either
// links the identity or completes a login.
func (s *Service) Callback(ctx context.Context, providerName, stateToken, code, ip, userAgent string) (*CallbackResult, error) {
	entry, ok := s.providers[providerName]
	if !ok {
		return nil, apperror.NotFound("OIDC provider not found")
	}
	if stateToken == "" || code == "" {
		return nil, apperror.Invalid("OIDC callback is missing state or code")
	}
	data, err := s.redis.GetDel(ctx, "auth:oidc:state:"+s.tokens.Hash(stateToken)).Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil, apperror.Invalid("OIDC state is invalid or expired")
		}
		return nil, err
	}
	var pending State
	if err := json.Unmarshal(data, &pending); err != nil || time.Now().After(pending.ExpiresAt) {
		return nil, apperror.Invalid("OIDC state is invalid or expired")
	}
	if pending.Provider != providerName {
		return nil, apperror.Invalid("OIDC state provider mismatch")
	}
	exchangeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	exchanged, err := entry.oauth.Exchange(exchangeCtx, code,
		oauth2.SetAuthURLParam("code_verifier", pending.Verifier),
	)
	if err != nil {
		s.logger.Warn("OIDC code exchange failed", "provider", providerName, "error", err)
		return nil, apperror.Unauthorized("OIDC exchange failed")
	}
	rawIDToken, ok := exchanged.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return nil, apperror.Unauthorized("OIDC provider did not return an ID token")
	}
	idToken, err := entry.verifier.Verify(exchangeCtx, rawIDToken)
	if err != nil {
		s.logger.Warn("OIDC ID token verification failed", "provider", providerName, "error", err)
		return nil, apperror.Unauthorized("OIDC token verification failed")
	}
	if idToken.Nonce != pending.Nonce {
		return nil, apperror.Unauthorized("OIDC nonce mismatch")
	}
	var claims struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	_ = idToken.Claims(&claims)
	if idToken.Subject == "" {
		return nil, apperror.Unauthorized("OIDC subject is missing")
	}
	if pending.LinkUserID != 0 {
		if err := s.identities.Link(ctx, providerName, idToken.Subject, pending.LinkUserID, claims.Email); err != nil {
			return nil, err
		}
		return &CallbackResult{LinkUserID: pending.LinkUserID, Provider: providerName}, nil
	}
	var identity model.AuthIdentity
	if err := s.db.WithContext(ctx).Where("provider = ? AND subject = ?", providerName, idToken.Subject).First(&identity).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperror.Forbidden("external identity is not linked to a local user")
		}
		return nil, err
	}
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", identity.UserID, identity.TenantID).First(&user).Error; err != nil {
		return nil, apperror.Forbidden("linked user is unavailable")
	}
	if user.Status != "enabled" {
		return nil, session.ErrAccountDisabled
	}
	login, err := s.login.CompleteAuthentication(ctx, user, ip, userAgent, "", "oidc:"+providerName)
	if err != nil {
		return nil, err
	}
	return &CallbackResult{Login: login, Provider: providerName}, nil
}

// FrontendBase returns the configured frontend origin without a path.
func (s *Service) FrontendBase() string { return s.cfg.FrontendURL }

// FrontendURL builds an absolute frontend URL for a callback outcome.
func (s *Service) FrontendURL(path string) string {
	base := strings.TrimRight(s.cfg.FrontendURL, "/")
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return base + path
}

// ErrorRedirect sends the browser back to the login screen with a reason code.
func ErrorRedirect(w http.ResponseWriter, r *http.Request, frontendURL, reason string) {
	http.Redirect(w, r, strings.TrimRight(frontendURL, "/")+"/login?oidc_error="+reason, http.StatusFound)
}
