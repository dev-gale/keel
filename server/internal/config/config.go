package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Duration struct{ time.Duration }

func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	parsed, err := time.ParseDuration(node.Value)
	if err != nil {
		return err
	}
	d.Duration = parsed
	return nil
}

type AppConfig struct {
	Name            string   `yaml:"name"`
	Env             string   `yaml:"env"`
	HTTPAddr        string   `yaml:"http_addr"`
	CORSOrigins     []string `yaml:"cors_allowed_origins"`
	TrustedProxies  []string `yaml:"trusted_proxies"`
	ShutdownTimeout Duration `yaml:"shutdown_timeout"`
}

type DatabaseConfig struct {
	DSN                string   `yaml:"dsn"`
	RuntimeDSN         string   `yaml:"runtime_dsn"`
	MaxOpenConns       int      `yaml:"max_open_conns"`
	MaxIdleConns       int      `yaml:"max_idle_conns"`
	ConnMaxLifetime    Duration `yaml:"conn_max_lifetime"`
	ConnMaxIdleTime    Duration `yaml:"conn_max_idle_time"`
	TenantMaxOpenConns int      `yaml:"tenant_max_open_conns"`
	TenantMaxIdleConns *int     `yaml:"tenant_max_idle_conns"`
	TenantConnBudget   int      `yaml:"tenant_conn_budget"`
	TenantColdConnects int      `yaml:"tenant_cold_connects"`
	LogLevel           string   `yaml:"log_level"`
}

type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

type MFAConfig struct {
	Enabled       bool     `yaml:"enabled"`
	RequireSuper  bool     `yaml:"require_super"`
	Issuer        string   `yaml:"issuer"`
	EncryptionKey string   `yaml:"encryption_key"`
	ChallengeTTL  Duration `yaml:"challenge_ttl"`
	RecoveryCodes int      `yaml:"recovery_codes"`
}

type OIDCProviderConfig struct {
	Name         string   `yaml:"name"`
	DisplayName  string   `yaml:"display_name"`
	Issuer       string   `yaml:"issuer"`
	ClientID     string   `yaml:"client_id"`
	ClientSecret string   `yaml:"client_secret"`
	RedirectURL  string   `yaml:"redirect_url"`
	Scopes       []string `yaml:"scopes"`
}

type OIDCConfig struct {
	Enabled     bool                 `yaml:"enabled"`
	FrontendURL string               `yaml:"frontend_url"`
	Providers   []OIDCProviderConfig `yaml:"providers"`
}

type AuthConfig struct {
	HashSecret         string     `yaml:"hash_secret"`
	AccessTTL          Duration   `yaml:"access_ttl"`
	RefreshTTL         Duration   `yaml:"refresh_ttl"`
	SessionAbsoluteTTL Duration   `yaml:"session_absolute_ttl"`
	MaxSessionsPerUser int        `yaml:"max_sessions_per_user"`
	CookieName         string     `yaml:"cookie_name"`
	CookieSecure       bool       `yaml:"cookie_secure"`
	CookieSameSite     string     `yaml:"cookie_same_site"`
	LoginMaxFailures   int64      `yaml:"login_max_failures"`
	LoginWindow        Duration   `yaml:"login_window"`
	PasswordMinLength  int        `yaml:"password_min_length"`
	CaptchaEnabled     bool       `yaml:"captcha_enabled"`
	MFA                MFAConfig  `yaml:"mfa"`
	OIDC               OIDCConfig `yaml:"oidc"`
}

type AdminConfig struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

type Features struct {
	TenantEnabled bool `yaml:"tenant_enabled"`
}

type QiniuConfig struct {
	AccessKey string `yaml:"access_key"`
	SecretKey string `yaml:"secret_key"`
	Bucket    string `yaml:"bucket"`
	Domain    string `yaml:"domain"`
}

type COSConfig struct {
	SecretID  string `yaml:"secret_id"`
	SecretKey string `yaml:"secret_key"`
	Bucket    string `yaml:"bucket"`
	Region    string `yaml:"region"`
	BaseURL   string `yaml:"base_url"`
}

type StorageConfig struct {
	DefaultProvider string      `yaml:"default_provider"`
	LocalRoot       string      `yaml:"local_root"`
	MaxUploadMB     int64       `yaml:"max_upload_mb"`
	Qiniu           QiniuConfig `yaml:"qiniu"`
	COS             COSConfig   `yaml:"cos"`
}

type HTTPTarget struct {
	URL     string            `yaml:"url"`
	Method  string            `yaml:"method"`
	Headers map[string]string `yaml:"headers"`
	Body    string            `yaml:"body"`
}

type JobsConfig struct {
	HTTPTargets map[string]HTTPTarget `yaml:"http_targets"`
}

type ScanningConfig struct {
	Enabled     bool     `yaml:"enabled"`
	Engine      string   `yaml:"engine"`
	Address     string   `yaml:"address"`
	Timeout     Duration `yaml:"timeout"`
	MaxScanMB   int64    `yaml:"max_scan_mb"`
	BatchSize   int      `yaml:"batch_size"`
	MaxAttempts int      `yaml:"max_attempts"`
	InlineScan  bool     `yaml:"inline_scan"`
}

type OpsConfig struct {
	AuthToken string `yaml:"auth_token"`
}

type ObservabilityConfig struct {
	MetricsEnabled   bool      `yaml:"metrics_enabled"`
	MetricsAddr      string    `yaml:"metrics_addr"`
	PProfEnabled     bool      `yaml:"pprof_enabled"`
	PProfAddr        string    `yaml:"pprof_addr"`
	PProfAllowInProd bool      `yaml:"pprof_allow_in_prod"`
	Ops              OpsConfig `yaml:"ops"`
	OTelEnabled      bool      `yaml:"otel_enabled"`
	OTelEndpoint     string    `yaml:"otel_endpoint"`
	OTelInsecure     bool      `yaml:"otel_insecure"`
	OTelSampleRate   float64   `yaml:"otel_sample_rate"`
	OTelTimeout      Duration  `yaml:"otel_timeout"`
}

type Config struct {
	App           AppConfig           `yaml:"app"`
	Database      DatabaseConfig      `yaml:"database"`
	Redis         RedisConfig         `yaml:"redis"`
	Auth          AuthConfig          `yaml:"auth"`
	Admin         AdminConfig         `yaml:"admin"`
	Features      Features            `yaml:"features"`
	Storage       StorageConfig       `yaml:"storage"`
	Jobs          JobsConfig          `yaml:"jobs"`
	Scanning      ScanningConfig      `yaml:"scanning"`
	Observability ObservabilityConfig `yaml:"observability"`
}

func Load(path string) (*Config, error) {
	if path == "" {
		path = "configs/server.local.yaml"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	applyEnv(&cfg)
	applyDefaults(&cfg)
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func applyEnv(cfg *Config) {
	set := func(key string, target *string) {
		if value := os.Getenv(key); value != "" {
			*target = value
		}
	}
	set("APP_ENV", &cfg.App.Env)
	set("HTTP_ADDR", &cfg.App.HTTPAddr)
	set("DATABASE_DSN", &cfg.Database.DSN)
	set("RUNTIME_DATABASE_DSN", &cfg.Database.RuntimeDSN)
	set("DATABASE_LOG_LEVEL", &cfg.Database.LogLevel)
	set("REDIS_ADDR", &cfg.Redis.Addr)
	set("REDIS_PASSWORD", &cfg.Redis.Password)
	set("AUTH_HASH_SECRET", &cfg.Auth.HashSecret)
	set("ADMIN_USERNAME", &cfg.Admin.Username)
	set("ADMIN_PASSWORD", &cfg.Admin.Password)
	set("METRICS_ADDR", &cfg.Observability.MetricsAddr)
	set("PPROF_ADDR", &cfg.Observability.PProfAddr)
	set("OPS_AUTH_TOKEN", &cfg.Observability.Ops.AuthToken)
	if value := os.Getenv("PPROF_ENABLED"); value != "" {
		cfg.Observability.PProfEnabled = strings.EqualFold(value, "true")
	}
	set("OTEL_EXPORTER_OTLP_ENDPOINT", &cfg.Observability.OTelEndpoint)
	set("AUTH_COOKIE_SAME_SITE", &cfg.Auth.CookieSameSite)
	set("MFA_ISSUER", &cfg.Auth.MFA.Issuer)
	set("MFA_ENCRYPTION_KEY", &cfg.Auth.MFA.EncryptionKey)
	set("OIDC_FRONTEND_URL", &cfg.Auth.OIDC.FrontendURL)
	if value := os.Getenv("MFA_ENABLED"); value != "" {
		cfg.Auth.MFA.Enabled = strings.EqualFold(value, "true")
	}
	if value := os.Getenv("MFA_REQUIRE_SUPER"); value != "" {
		cfg.Auth.MFA.RequireSuper = strings.EqualFold(value, "true")
	}
	if value := os.Getenv("OIDC_ENABLED"); value != "" {
		cfg.Auth.OIDC.Enabled = strings.EqualFold(value, "true")
	}
	set("SCANNER_ENGINE", &cfg.Scanning.Engine)
	set("SCANNER_ADDRESS", &cfg.Scanning.Address)
	if value := os.Getenv("SCANNER_ENABLED"); value != "" {
		cfg.Scanning.Enabled = strings.EqualFold(value, "true")
	}
	if value := os.Getenv("SCANNER_INLINE"); value != "" {
		cfg.Scanning.InlineScan = strings.EqualFold(value, "true")
	}
	if value := os.Getenv("SCANNER_TIMEOUT"); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil {
			cfg.Scanning.Timeout.Duration = parsed
		}
	}
	if value := os.Getenv("SCANNER_BATCH_SIZE"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			cfg.Scanning.BatchSize = parsed
		}
	}
	if value := os.Getenv("SCANNER_MAX_ATTEMPTS"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			cfg.Scanning.MaxAttempts = parsed
		}
	}
	if value := os.Getenv("OTEL_ENABLED"); value != "" {
		cfg.Observability.OTelEnabled = strings.EqualFold(value, "true")
	}
	if value := os.Getenv("OTEL_INSECURE"); value != "" {
		cfg.Observability.OTelInsecure = strings.EqualFold(value, "true")
	}
	if value := os.Getenv("OTEL_SAMPLE_RATE"); value != "" {
		if parsed, err := strconv.ParseFloat(value, 64); err == nil {
			cfg.Observability.OTelSampleRate = parsed
		}
	}
	if value := os.Getenv("OTEL_TIMEOUT"); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil {
			cfg.Observability.OTelTimeout.Duration = parsed
		}
	}
	if value := os.Getenv("AUTH_COOKIE_SECURE"); value != "" {
		cfg.Auth.CookieSecure = strings.EqualFold(value, "true")
	}
	if value := os.Getenv("TRUSTED_PROXIES"); value != "" {
		cfg.App.TrustedProxies = nil
		for _, proxy := range strings.Split(value, ",") {
			if proxy = strings.TrimSpace(proxy); proxy != "" {
				cfg.App.TrustedProxies = append(cfg.App.TrustedProxies, proxy)
			}
		}
	}
	if value := os.Getenv("CORS_ALLOWED_ORIGINS"); value != "" {
		cfg.App.CORSOrigins = nil
		for _, origin := range strings.Split(value, ",") {
			if origin = strings.TrimSpace(origin); origin != "" {
				cfg.App.CORSOrigins = append(cfg.App.CORSOrigins, origin)
			}
		}
	}
	if value := os.Getenv("METRICS_ENABLED"); value != "" {
		cfg.Observability.MetricsEnabled = strings.EqualFold(value, "true")
	}
}

func applyDefaults(cfg *Config) {
	if cfg.App.HTTPAddr == "" {
		cfg.App.HTTPAddr = ":8080"
	}
	if cfg.App.ShutdownTimeout.Duration == 0 {
		cfg.App.ShutdownTimeout.Duration = 10 * time.Second
	}
	if cfg.Auth.AccessTTL.Duration == 0 {
		cfg.Auth.AccessTTL.Duration = 15 * time.Minute
	}
	if cfg.Auth.RefreshTTL.Duration == 0 {
		cfg.Auth.RefreshTTL.Duration = 7 * 24 * time.Hour
	}
	if cfg.Auth.SessionAbsoluteTTL.Duration == 0 {
		cfg.Auth.SessionAbsoluteTTL.Duration = 30 * 24 * time.Hour
	}
	if cfg.Auth.MaxSessionsPerUser == 0 {
		cfg.Auth.MaxSessionsPerUser = 10
	}
	if cfg.Auth.CookieName == "" {
		cfg.Auth.CookieName = "keel_refresh"
	}
	if cfg.Auth.PasswordMinLength == 0 {
		cfg.Auth.PasswordMinLength = 12
	}
	if cfg.Auth.LoginMaxFailures == 0 {
		cfg.Auth.LoginMaxFailures = 5
	}
	if cfg.Auth.LoginWindow.Duration == 0 {
		cfg.Auth.LoginWindow.Duration = time.Minute
	}
	if cfg.Auth.MFA.Issuer == "" {
		cfg.Auth.MFA.Issuer = cfg.App.Name
	}
	if cfg.Auth.MFA.ChallengeTTL.Duration == 0 {
		cfg.Auth.MFA.ChallengeTTL.Duration = 5 * time.Minute
	}
	if cfg.Auth.MFA.RecoveryCodes == 0 {
		cfg.Auth.MFA.RecoveryCodes = 10
	}
	for i := range cfg.Auth.OIDC.Providers {
		if len(cfg.Auth.OIDC.Providers[i].Scopes) == 0 {
			cfg.Auth.OIDC.Providers[i].Scopes = []string{"openid", "profile", "email"}
		}
	}
	if cfg.Storage.LocalRoot == "" {
		cfg.Storage.LocalRoot = "./data/uploads"
	}
	if cfg.Storage.MaxUploadMB == 0 {
		cfg.Storage.MaxUploadMB = 20
	}
	if cfg.Storage.DefaultProvider == "" {
		cfg.Storage.DefaultProvider = "local"
	}
	if cfg.Scanning.Engine == "" {
		cfg.Scanning.Engine = "noop"
	}
	if cfg.Scanning.Timeout.Duration == 0 {
		cfg.Scanning.Timeout.Duration = 30 * time.Second
	}
	if cfg.Scanning.MaxScanMB == 0 {
		cfg.Scanning.MaxScanMB = cfg.Storage.MaxUploadMB
	}
	if cfg.Scanning.BatchSize == 0 {
		cfg.Scanning.BatchSize = 20
	}
	if cfg.Scanning.MaxAttempts == 0 {
		cfg.Scanning.MaxAttempts = 3
	}
	if cfg.Observability.MetricsAddr == "" {
		cfg.Observability.MetricsAddr = "127.0.0.1:19090"
	}
	if cfg.Observability.OTelSampleRate == 0 {
		cfg.Observability.OTelSampleRate = 1
	}
	if cfg.Observability.OTelTimeout.Duration == 0 {
		cfg.Observability.OTelTimeout.Duration = 10 * time.Second
	}
}

func (c *Config) Validate() error {
	if c.Database.DSN == "" {
		return fmt.Errorf("database.dsn is required")
	}
	d := c.Database
	if d.MaxOpenConns < 0 || d.MaxIdleConns < 0 || d.TenantMaxOpenConns < 0 ||
		d.TenantConnBudget < 0 || d.TenantColdConnects < 0 ||
		(d.TenantMaxIdleConns != nil && *d.TenantMaxIdleConns < 0) ||
		d.ConnMaxLifetime.Duration < 0 || d.ConnMaxIdleTime.Duration < 0 {
		return fmt.Errorf("database pool settings must be non-negative")
	}
	if d.LogLevel != "" && d.LogLevel != "warn" && d.LogLevel != "info" {
		return fmt.Errorf("database.log_level must be warn or info")
	}
	if c.Redis.Addr == "" {
		return fmt.Errorf("redis.addr is required")
	}
	if c.Features.TenantEnabled && c.App.Env == "production" && c.Database.RuntimeDSN == "" {
		return fmt.Errorf("database.runtime_dsn is required for multi-tenant production")
	}
	if len(c.Auth.HashSecret) < 32 {
		return fmt.Errorf("auth.hash_secret must contain at least 32 characters")
	}
	if c.Auth.MFA.Enabled {
		if len(c.Auth.MFA.EncryptionKey) < 32 {
			return fmt.Errorf("auth.mfa.encryption_key must contain at least 32 characters")
		}
		if c.Auth.MFA.RecoveryCodes < 5 || c.Auth.MFA.RecoveryCodes > 20 {
			return fmt.Errorf("auth.mfa.recovery_codes must be between 5 and 20")
		}
	}
	if c.Auth.OIDC.Enabled {
		if c.Auth.OIDC.FrontendURL == "" {
			return fmt.Errorf("auth.oidc.frontend_url is required")
		}
		if len(c.Auth.OIDC.Providers) == 0 {
			return fmt.Errorf("auth.oidc.providers must not be empty")
		}
		names := map[string]struct{}{}
		for _, provider := range c.Auth.OIDC.Providers {
			if provider.Name == "" || provider.Issuer == "" || provider.ClientID == "" || provider.ClientSecret == "" || provider.RedirectURL == "" {
				return fmt.Errorf("auth.oidc provider %q is missing required fields", provider.Name)
			}
			if _, exists := names[provider.Name]; exists {
				return fmt.Errorf("duplicate auth.oidc provider %q", provider.Name)
			}
			names[provider.Name] = struct{}{}
		}
	}
	if err := c.validateOpsEndpoints(); err != nil {
		return err
	}
	if c.Observability.OTelSampleRate < 0 || c.Observability.OTelSampleRate > 1 {
		return fmt.Errorf("observability.otel_sample_rate must be between 0 and 1")
	}
	if c.Observability.OTelEnabled && c.Observability.OTelEndpoint == "" {
		return fmt.Errorf("observability.otel_endpoint is required when tracing is enabled")
	}
	if c.Scanning.Engine != "clamav" && c.Scanning.Engine != "noop" {
		return fmt.Errorf("scanning.engine must be clamav or noop")
	}
	if c.Scanning.Enabled && c.Scanning.Engine == "clamav" && c.Scanning.Address == "" {
		return fmt.Errorf("scanning.address is required for clamav")
	}
	if c.Scanning.MaxScanMB < c.Storage.MaxUploadMB {
		return fmt.Errorf("scanning.max_scan_mb must be greater than or equal to storage.max_upload_mb")
	}
	if c.Scanning.BatchSize < 1 || c.Scanning.BatchSize > 100 {
		return fmt.Errorf("scanning.batch_size must be between 1 and 100")
	}
	if c.Scanning.MaxAttempts < 1 || c.Scanning.MaxAttempts > 10 {
		return fmt.Errorf("scanning.max_attempts must be between 1 and 10")
	}
	if c.App.Env == "production" {
		if strings.Contains(c.Auth.HashSecret, "local-only") || strings.Contains(c.Auth.HashSecret, "CHANGE") {
			return fmt.Errorf("auth.hash_secret must not use the example value in production")
		}
		if !c.Auth.CookieSecure {
			return fmt.Errorf("auth.cookie_secure must be true in production")
		}
		if c.Admin.Password == "" {
			return fmt.Errorf("admin.password is required for first-time production initialization")
		}
		if !c.Scanning.Enabled || c.Scanning.Engine != "clamav" {
			return fmt.Errorf("production requires scanning.enabled=true and scanning.engine=clamav")
		}
		if c.Auth.MFA.Enabled {
			if strings.Contains(c.Auth.MFA.EncryptionKey, "CHANGE") || strings.Contains(c.Auth.MFA.EncryptionKey, "local-") {
				return fmt.Errorf("auth.mfa.encryption_key must not use the example value in production")
			}
			if !c.Auth.MFA.RequireSuper {
				return fmt.Errorf("auth.mfa.require_super must be true in production")
			}
		}
		if c.Auth.OIDC.Enabled {
			if !strings.HasPrefix(c.Auth.OIDC.FrontendURL, "https://") {
				return fmt.Errorf("auth.oidc.frontend_url must use HTTPS in production")
			}
			for _, provider := range c.Auth.OIDC.Providers {
				if !strings.HasPrefix(provider.RedirectURL, "https://") {
					return fmt.Errorf("auth.oidc provider %q redirect_url must use HTTPS in production", provider.Name)
				}
			}
		}
		for _, origin := range c.App.CORSOrigins {
			if origin == "*" {
				return fmt.Errorf("wildcard CORS origin is not allowed")
			}
		}
	}
	return nil
}

// validateOpsEndpoints enforces BE-P1-09: metrics/pprof listeners default to
// loopback; a non-loopback bind must be paired with an ops bearer token, and
// pprof stays off in production unless explicitly allowed.
func (c *Config) validateOpsEndpoints() error {
	obs := c.Observability
	if token := obs.Ops.AuthToken; token != "" && len(token) < 16 {
		return fmt.Errorf("observability.ops.auth_token must contain at least 16 characters")
	}
	if obs.MetricsAddr != "" {
		if err := c.validateOpsAddr("observability.metrics_addr", obs.MetricsAddr); err != nil {
			return err
		}
	}
	if obs.PProfEnabled {
		if obs.PProfAddr == "" {
			return fmt.Errorf("observability.pprof_addr is required when pprof is enabled")
		}
		if err := c.validateOpsAddr("observability.pprof_addr", obs.PProfAddr); err != nil {
			return err
		}
		if c.App.Env == "production" && !obs.PProfAllowInProd {
			return fmt.Errorf("pprof must stay disabled in production; set observability.pprof_allow_in_prod=true to override")
		}
	}
	return nil
}

func (c *Config) validateOpsAddr(field, addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%s must be host:port, got %q", field, addr)
	}
	if isLoopbackHost(host) {
		return nil
	}
	if c.Observability.Ops.AuthToken == "" {
		return fmt.Errorf("%s %q binds a non-loopback interface; set observability.ops.auth_token to require a Bearer token, or bind 127.0.0.1", field, addr)
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
