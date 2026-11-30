package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"keel/server/internal/config"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/observability"
)

type fakeOIDC struct {
	server   *httptest.Server
	key      *rsa.PrivateKey
	kid      string
	mu       sync.Mutex
	nonce    string
	subject  string
	issuer   string
	clientID string
}

func newFakeOIDC(t *testing.T, clientID string) *fakeOIDC {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeOIDC{key: key, kid: "test-key", nonce: "", subject: "external-subject", clientID: clientID}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": fake.issuer, "authorization_endpoint": fake.issuer + "/authorize",
			"token_endpoint": fake.issuer + "/token", "jwks_uri": fake.issuer + "/keys",
			"response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
			"grant_types_supported":                 []string{"authorization_code"},
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		pub := key.PublicKey
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "use": "sig", "kid": fake.kid, "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.FormValue("code") != "valid-code" {
			http.Error(w, "invalid code", http.StatusBadRequest)
			return
		}
		fake.mu.Lock()
		nonce, subject := fake.nonce, fake.subject
		fake.mu.Unlock()
		signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", fake.kid).WithType("JWT"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		now := time.Now()
		payload, _ := json.Marshal(map[string]any{
			"iss": fake.issuer, "sub": subject, "aud": fake.clientID, "nonce": nonce,
			"email": "oidc@example.com", "name": "OIDC User",
			"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		})
		jws, err := signer.Sign(payload)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		idToken, _ := jws.CompactSerialize()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "access", "token_type": "Bearer", "id_token": idToken})
	})
	fake.server = httptest.NewServer(mux)
	fake.issuer = fake.server.URL
	t.Cleanup(fake.server.Close)
	return fake
}

func TestOIDCLoginStateNonceAndIdentity(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set")
	}
	redisAddr := os.Getenv("TEST_REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr, DB: 13})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		t.Skipf("test redis unavailable: %v", err)
	}
	_ = rdb.FlushDB(context.Background()).Err()
	t.Cleanup(func() { _ = rdb.FlushDB(context.Background()).Err(); _ = rdb.Close() })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	providerName := "test_" + suffix
	clientID := "client-" + suffix
	fake := newFakeOIDC(t, clientID)
	authConfig := config.AuthConfig{
		HashSecret: "oidc-integration-secret-0123456789", AccessTTL: config.Duration{Duration: 5 * time.Minute},
		RefreshTTL: config.Duration{Duration: time.Hour}, SessionAbsoluteTTL: config.Duration{Duration: time.Hour},
		MaxSessionsPerUser: 5, CookieName: "test_refresh", LoginMaxFailures: 20,
		LoginWindow: config.Duration{Duration: time.Minute}, PasswordMinLength: 12,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authService, err := NewService(db, rdb, authConfig, config.Features{}, observability.NewMetrics(), logger)
	if err != nil {
		t.Fatal(err)
	}
	oidcCfg := config.OIDCConfig{
		Enabled: true, FrontendURL: "http://localhost:5173",
		Providers: []config.OIDCProviderConfig{{
			Name: providerName, DisplayName: "Test IdP", Issuer: fake.issuer, ClientID: clientID,
			ClientSecret: "secret", RedirectURL: fake.issuer + "/callback", Scopes: []string{"openid", "email"},
		}},
	}
	oidcService, err := NewOIDCService(context.Background(), db, rdb, oidcCfg, authService, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Where("name = ?", providerName).Delete(&model.AuthProvider{}).Error
	})
	hash, _ := HashPassword("OidcUser@Test123")
	user := model.User{TenantID: DefaultTenantID, Username: "oidc_user_" + suffix, PasswordHash: hash, Status: "enabled"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	identity := model.AuthIdentity{TenantID: DefaultTenantID, Provider: providerName, Subject: fake.subject, UserID: user.ID, Email: "oidc@example.com"}
	if err := db.Create(&identity).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Where("user_id = ?", user.ID).Delete(&model.AuthIdentity{}).Error
		_ = db.Where("type = ? AND username = ?", "login", user.Username).Delete(&model.SysLog{}).Error
		_ = db.Unscoped().Delete(&user).Error
	})

	loginURL, err := oidcService.LoginURL(context.Background(), providerName, 0)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(loginURL)
	if err != nil {
		t.Fatal(err)
	}
	state := parsed.Query().Get("state")
	if state == "" {
		t.Fatal("missing OIDC state")
	}
	stateData, err := rdb.Get(context.Background(), "auth:oidc:state:"+authService.tokens.Hash(state)).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	var pending oidcState
	if err := json.Unmarshal(stateData, &pending); err != nil {
		t.Fatal(err)
	}
	challengeHash := sha256.Sum256([]byte(pending.Verifier))
	if parsed.Query().Get("code_challenge") != base64.RawURLEncoding.EncodeToString(challengeHash[:]) || parsed.Query().Get("code_challenge_method") != "S256" {
		t.Fatal("PKCE S256 challenge was not sent")
	}
	fake.mu.Lock()
	fake.nonce = pending.Nonce
	fake.mu.Unlock()

	result, err := oidcService.Callback(context.Background(), providerName, state, "valid-code", "127.0.0.1", "oidc-test")
	if err != nil {
		t.Fatal(err)
	}
	if result.Login == nil || result.Login.AccessToken == "" || result.Login.Profile.User.ID != user.ID {
		t.Fatalf("unexpected OIDC login result: %#v", result)
	}
	if _, err := oidcService.Callback(context.Background(), providerName, state, "valid-code", "127.0.0.1", "oidc-test"); err == nil {
		t.Fatal("OIDC state must be one-time")
	}

	loginURL, err = oidcService.LoginURL(context.Background(), providerName, 0)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ = url.Parse(loginURL)
	state = parsed.Query().Get("state")
	fake.mu.Lock()
	fake.nonce = "wrong-nonce"
	fake.mu.Unlock()
	if _, err := oidcService.Callback(context.Background(), providerName, state, "valid-code", "127.0.0.1", "oidc-test"); err == nil {
		t.Fatal("nonce mismatch must be rejected")
	}
}
