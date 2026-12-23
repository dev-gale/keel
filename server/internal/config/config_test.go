package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const minimalConfig = `
app:
  env: local
database:
  dsn: "postgres://user@127.0.0.1/db"
redis:
  addr: "127.0.0.1:6379"
auth:
  hash_secret: "01234567890123456789012345678901"
admin:
  username: admin
  password: TestFixture@1234567
observability:
  metrics_enabled: true
  metrics_addr: "127.0.0.1:19090"
  pprof_addr: ""
  otel_enabled: false
  otel_endpoint: ""
  otel_insecure: true
  otel_sample_rate: 0.5
  otel_timeout: 5s
`

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "server.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadObservabilityConfiguration(t *testing.T) {
	cfg, err := Load(writeConfig(t, minimalConfig))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Observability.OTelEnabled {
		t.Fatal("expected tracing to be disabled")
	}
	if cfg.Observability.OTelSampleRate != 0.5 || cfg.Observability.OTelTimeout.Duration != 5*time.Second {
		t.Fatalf("unexpected defaults: %#v", cfg.Observability)
	}
}

func TestObservabilityEnvironmentOverrides(t *testing.T) {
	t.Setenv("OTEL_ENABLED", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "collector:4317")
	t.Setenv("OTEL_INSECURE", "false")
	t.Setenv("OTEL_SAMPLE_RATE", "0.25")
	t.Setenv("OTEL_TIMEOUT", "3s")
	cfg, err := Load(writeConfig(t, minimalConfig))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Observability.OTelEnabled || cfg.Observability.OTelEndpoint != "collector:4317" || cfg.Observability.OTelInsecure {
		t.Fatalf("environment overrides not applied: %#v", cfg.Observability)
	}
	if cfg.Observability.OTelSampleRate != 0.25 || cfg.Observability.OTelTimeout.Duration != 3*time.Second {
		t.Fatalf("numeric environment overrides not applied: %#v", cfg.Observability)
	}
}

func TestTracingRequiresEndpoint(t *testing.T) {
	body := minimalConfig
	body = replaceOnce(body, "otel_enabled: false", "otel_enabled: true")
	if _, err := Load(writeConfig(t, body)); err == nil {
		t.Fatal("expected tracing without endpoint to fail validation")
	}
}

func TestSampleRateValidation(t *testing.T) {
	body := replaceOnce(minimalConfig, "otel_sample_rate: 0.5", "otel_sample_rate: 1.5")
	if _, err := Load(writeConfig(t, body)); err == nil {
		t.Fatal("expected invalid sample rate to fail validation")
	}
}

func replaceOnce(value, old, next string) string {
	for i := 0; i+len(old) <= len(value); i++ {
		if value[i:i+len(old)] == old {
			return value[:i] + next + value[i+len(old):]
		}
	}
	return value
}

func TestMFAValidation(t *testing.T) {
	body := replaceOnce(minimalConfig, "auth:\n", "auth:\n  mfa:\n    enabled: true\n    encryption_key: short\n")
	if _, err := Load(writeConfig(t, body)); err == nil {
		t.Fatal("expected short MFA encryption key to fail validation")
	}
	body = replaceOnce(minimalConfig, "auth:\n", "auth:\n  mfa:\n    enabled: true\n    encryption_key: 01234567890123456789012345678901\n")
	cfg, err := Load(writeConfig(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Auth.MFA.Enabled || cfg.Auth.MFA.ChallengeTTL.Duration != 5*time.Minute || cfg.Auth.MFA.RecoveryCodes != 10 {
		t.Fatalf("unexpected MFA defaults: %#v", cfg.Auth.MFA)
	}
}

func TestPayloadEncryptionToggle(t *testing.T) {
	body := replaceOnce(minimalConfig, "app:\n  env: local\n", "app:\n  env: local\n  payload_encryption: disabled\n")
	cfg, err := Load(writeConfig(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.PayloadEncryption != "disabled" {
		t.Fatalf("expected disabled payload encryption, got %q", cfg.App.PayloadEncryption)
	}

	t.Setenv("PAYLOAD_ENCRYPTION", "disabled")
	cfg, err = Load(writeConfig(t, minimalConfig))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.PayloadEncryption != "disabled" {
		t.Fatalf("expected env override to disable payload encryption, got %q", cfg.App.PayloadEncryption)
	}

	production := minimalProductionConfig()
	production.App.PayloadEncryption = "disabled"
	if err := production.Validate(); err == nil {
		t.Fatal("expected production to reject disabled payload encryption")
	}

	local := minimalProductionConfig()
	local.App.Env = "local"
	local.App.PayloadEncryption = "disabled"
	if err := local.Validate(); err != nil {
		t.Fatalf("expected local to allow disabled payload encryption: %v", err)
	}

	local.App.PayloadEncryption = "sometimes"
	if err := local.Validate(); err == nil {
		t.Fatal("expected invalid payload_encryption value to fail")
	}
}

func TestOIDCValidation(t *testing.T) {
	body := replaceOnce(minimalConfig, "auth:\n", "auth:\n  oidc:\n    enabled: true\n    frontend_url: http://localhost:5173\n")
	if _, err := Load(writeConfig(t, body)); err == nil {
		t.Fatal("expected OIDC without providers to fail validation")
	}
}

func TestOpsNonLoopbackAddrRequiresToken(t *testing.T) {
	body := replaceOnce(minimalConfig, `metrics_addr: "127.0.0.1:19090"`, `metrics_addr: "0.0.0.0:19090"`)
	if _, err := Load(writeConfig(t, body)); err == nil {
		t.Fatal("expected non-loopback metrics addr without ops token to fail validation")
	}
	body = replaceOnce(body, "observability:", "observability:\n  ops:\n    auth_token: \"0123456789abcdef\"\n  ")
	cfg, err := Load(writeConfig(t, body))
	if err != nil {
		t.Fatalf("expected ops token to satisfy non-loopback metrics addr, got %v", err)
	}
	if cfg.Observability.Ops.AuthToken == "" {
		t.Fatal("expected ops token to be loaded")
	}
}

func TestOpsLoopbackAddrNeedsNoToken(t *testing.T) {
	if _, err := Load(writeConfig(t, minimalConfig)); err != nil {
		t.Fatalf("loopback metrics addr must not require an ops token, got %v", err)
	}
}

func TestOpsTokenMinimumLength(t *testing.T) {
	body := replaceOnce(minimalConfig, "observability:", "observability:\n  ops:\n    auth_token: short\n  ")
	if _, err := Load(writeConfig(t, body)); err == nil {
		t.Fatal("expected short ops token to fail validation")
	}
}

func TestPProfDisabledByDefault(t *testing.T) {
	body := replaceOnce(minimalConfig, `pprof_addr: ""`, `pprof_addr: "127.0.0.1:6060"`)
	cfg, err := Load(writeConfig(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Observability.PProfEnabled {
		t.Fatal("setting pprof_addr alone must not enable pprof")
	}
	body = replaceOnce(body, "pprof_addr:", "pprof_enabled: true\n  pprof_addr:")
	cfg, err = Load(writeConfig(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Observability.PProfEnabled {
		t.Fatal("expected pprof_enabled=true to enable pprof")
	}
}

func TestPProfForbiddenInProduction(t *testing.T) {
	cfg := minimalProductionConfig()
	cfg.Observability.PProfEnabled = true
	cfg.Observability.PProfAddr = "127.0.0.1:6060"
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "pprof_allow_in_prod") {
		t.Fatalf("expected pprof production gate error, got %v", err)
	}
	cfg.Observability.PProfAllowInProd = true
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected pprof_allow_in_prod to override, got %v", err)
	}
	cfg.Observability.PProfAddr = "0.0.0.0:6060"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected non-loopback pprof addr without token to fail validation")
	}
	cfg.Observability.Ops.AuthToken = "0123456789abcdef"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected ops token to satisfy non-loopback pprof addr, got %v", err)
	}
}

func minimalProductionConfig() *Config {
	cfg := &Config{}
	cfg.App.Env = "production"
	cfg.Database.DSN = "postgres://user@127.0.0.1/db"
	cfg.Redis.Addr = "127.0.0.1:6379"
	cfg.Auth.HashSecret = strings.Repeat("p", 32)
	cfg.Auth.CookieSecure = true
	cfg.Admin.Password = "TestFixture@1234567"
	cfg.Storage.MaxUploadMB = 20
	cfg.Scanning.Enabled = true
	cfg.Scanning.Engine = "clamav"
	cfg.Scanning.Address = "clamav:3310"
	cfg.Scanning.MaxScanMB = 20
	cfg.Scanning.BatchSize = 20
	cfg.Scanning.MaxAttempts = 3
	return cfg
}
