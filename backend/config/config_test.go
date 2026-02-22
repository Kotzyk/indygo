package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var loadEnvKeys = []string{
	"EVE_ESI_CLIENT_ID",
	"EVE_ESI_REDIRECT_URI",
	"DATABASE_URL",
	"REDIS_URL",
	"SESSION_TTL",
	"COOKIE_SECURE",
	"TRUST_PROXY_HEADERS",
	"EVE_ESI_SCOPES",
}

func TestLoad_FromEnvFile(t *testing.T) {
	unsetEnvForTest(t, loadEnvKeys...)

	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env.test")
	content := "" +
		"EVE_ESI_CLIENT_ID=test-client\n" +
		"EVE_ESI_REDIRECT_URI=http://localhost:8080/auth/callback\n" +
		"DATABASE_URL=postgres://user:pass@localhost:5432/indygo?sslmode=disable\n" +
		"EVE_ESI_SCOPES=publicData, esi-assets.read_assets.v1\n"
	if err := os.WriteFile(envPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	t.Setenv("ENV_FILE", envPath)
	t.Setenv("PORT", "")
	t.Setenv("EVE_ESI_USER_AGENT", "indygo-test-agent")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Port != "8080" {
		t.Fatalf("Port = %q, want 8080", cfg.Port)
	}
	if cfg.ESI.ClientID != "test-client" {
		t.Fatalf("ClientID = %q, want test-client", cfg.ESI.ClientID)
	}
	if len(cfg.ESI.Scopes) != 2 {
		t.Fatalf("Scopes len = %d, want 2", len(cfg.ESI.Scopes))
	}
	if cfg.ESI.Scopes[0] != "publicData" || cfg.ESI.Scopes[1] != "esi-assets.read_assets.v1" {
		t.Fatalf("Scopes = %#v, want expected values", cfg.ESI.Scopes)
	}
	if !cfg.CookieSecure {
		t.Fatal("CookieSecure = false, want true default")
	}
	if cfg.TrustProxyHeaders {
		t.Fatal("TrustProxyHeaders = true, want false default")
	}
	if cfg.RedisURL != "redis://localhost:6379/0" {
		t.Fatalf("RedisURL = %q, want default redis://localhost:6379/0", cfg.RedisURL)
	}
	if cfg.SessionTTL != 7*24*time.Hour {
		t.Fatalf("SessionTTL = %v, want 168h", cfg.SessionTTL)
	}
}

func TestLoadDotEnvFile_DoesNotOverrideExistingValue(t *testing.T) {
	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env.test")
	content := "DATABASE_URL=postgres://from-file\n"
	if err := os.WriteFile(envPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	t.Setenv("DATABASE_URL", "postgres://already-set")

	if err := loadDotEnvFile(envPath); err != nil {
		t.Fatalf("loadDotEnvFile() error = %v", err)
	}

	if got := os.Getenv("DATABASE_URL"); got != "postgres://already-set" {
		t.Fatalf("DATABASE_URL = %q, want existing value", got)
	}
}

func TestLoad_RejectsInvalidBooleanToggle(t *testing.T) {
	unsetEnvForTest(t, loadEnvKeys...)
	t.Setenv("ENV_FILE", "")
	t.Setenv("EVE_ESI_CLIENT_ID", "test-client")
	t.Setenv("EVE_ESI_REDIRECT_URI", "http://localhost:8080/auth/callback")
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/indygo?sslmode=disable")
	t.Setenv("COOKIE_SECURE", "maybe")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want invalid COOKIE_SECURE error")
	}
}

func TestLoad_ParsesBooleanToggles(t *testing.T) {
	unsetEnvForTest(t, loadEnvKeys...)

	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env.test")
	content := "" +
		"EVE_ESI_CLIENT_ID=test-client\n" +
		"EVE_ESI_REDIRECT_URI=http://localhost:8080/auth/callback\n" +
		"DATABASE_URL=postgres://user:pass@localhost:5432/indygo?sslmode=disable\n" +
		"REDIS_URL=redis://localhost:6379/1\n" +
		"SESSION_TTL=24h\n" +
		"COOKIE_SECURE=false\n" +
		"TRUST_PROXY_HEADERS=true\n"
	if err := os.WriteFile(envPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	t.Setenv("ENV_FILE", envPath)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.CookieSecure {
		t.Fatal("CookieSecure = true, want false")
	}
	if !cfg.TrustProxyHeaders {
		t.Fatal("TrustProxyHeaders = false, want true")
	}
	if cfg.RedisURL != "redis://localhost:6379/1" {
		t.Fatalf("RedisURL = %q, want redis://localhost:6379/1", cfg.RedisURL)
	}
	if cfg.SessionTTL != 24*time.Hour {
		t.Fatalf("SessionTTL = %v, want 24h", cfg.SessionTTL)
	}
}

func TestLoad_RejectsInvalidSessionTTL(t *testing.T) {
	unsetEnvForTest(t, loadEnvKeys...)
	t.Setenv("ENV_FILE", "")
	t.Setenv("EVE_ESI_CLIENT_ID", "test-client")
	t.Setenv("EVE_ESI_REDIRECT_URI", "http://localhost:8080/auth/callback")
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/indygo?sslmode=disable")
	t.Setenv("SESSION_TTL", "not-a-duration")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want invalid SESSION_TTL error")
	}
}

func TestLoad_UsesDefaultScopesWhenUnset(t *testing.T) {
	unsetEnvForTest(t, loadEnvKeys...)
	t.Setenv("ENV_FILE", "")
	t.Setenv("EVE_ESI_CLIENT_ID", "test-client")
	t.Setenv("EVE_ESI_REDIRECT_URI", "http://localhost:8080/auth/callback")
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/indygo?sslmode=disable")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	want := []string{
		"publicData",
		"esi-skills.read_skills.v1",
		"esi-skills.read_skillqueue.v1",
		"esi-assets.read_assets.v1",
		"esi-wallet.read_character_wallet.v1",
		"esi-industry.read_character_jobs.v1",
		"esi-markets.read_character_orders.v1",
		"esi-characters.read_blueprints.v1",
	}
	if len(cfg.ESI.Scopes) != len(want) {
		t.Fatalf("Scopes len = %d, want %d", len(cfg.ESI.Scopes), len(want))
	}
	for i := range want {
		if cfg.ESI.Scopes[i] != want[i] {
			t.Fatalf("Scopes[%d] = %q, want %q", i, cfg.ESI.Scopes[i], want[i])
		}
	}
}

func TestLoad_ParsesJSONScopesAndDeduplicates(t *testing.T) {
	unsetEnvForTest(t, loadEnvKeys...)
	t.Setenv("ENV_FILE", "")
	t.Setenv("EVE_ESI_CLIENT_ID", "test-client")
	t.Setenv("EVE_ESI_REDIRECT_URI", "http://localhost:8080/auth/callback")
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/indygo?sslmode=disable")
	t.Setenv("EVE_ESI_SCOPES", `["publicData","esi-assets.read_assets.v1","publicData"]`)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if len(cfg.ESI.Scopes) != 2 {
		t.Fatalf("Scopes len = %d, want 2", len(cfg.ESI.Scopes))
	}
	if cfg.ESI.Scopes[0] != "publicData" || cfg.ESI.Scopes[1] != "esi-assets.read_assets.v1" {
		t.Fatalf("Scopes = %#v, want deduplicated values", cfg.ESI.Scopes)
	}
}

func TestLoad_RejectsUnsupportedScope(t *testing.T) {
	unsetEnvForTest(t, loadEnvKeys...)
	t.Setenv("ENV_FILE", "")
	t.Setenv("EVE_ESI_CLIENT_ID", "test-client")
	t.Setenv("EVE_ESI_REDIRECT_URI", "http://localhost:8080/auth/callback")
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/indygo?sslmode=disable")
	t.Setenv("EVE_ESI_SCOPES", "publicData esi-unknown.scope.v1")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want unsupported scope error")
	}
}

func unsetEnvForTest(t *testing.T, keys ...string) {
	t.Helper()

	saved := make(map[string]string, len(keys))
	present := make(map[string]bool, len(keys))
	for _, key := range keys {
		value, exists := os.LookupEnv(key)
		if exists {
			saved[key] = value
			present[key] = true
		}
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset env %s: %v", key, err)
		}
	}

	t.Cleanup(func() {
		for _, key := range keys {
			if present[key] {
				_ = os.Setenv(key, saved[key])
			} else {
				_ = os.Unsetenv(key)
			}
		}
	})
}
