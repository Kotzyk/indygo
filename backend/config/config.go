package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	esiclient "github.com/kotzyk/indygo/esi_client"
)

// AppConfig contains backend runtime configuration.
type AppConfig struct {
	Port              string
	DatabaseURL       string
	RedisURL          string
	SessionTTL        time.Duration
	CookieSecure      bool
	TrustProxyHeaders bool
	ESI               esiclient.Config
}

// Load reads configuration from the process environment.
//
// It attempts to preload variables from .env files without overriding already
// exported environment variables.
func Load() (AppConfig, error) {
	if err := loadDotEnvFiles(); err != nil {
		return AppConfig{}, err
	}

	clientID, err := requiredEnv("EVE_ESI_CLIENT_ID")
	if err != nil {
		return AppConfig{}, err
	}
	redirectURI, err := requiredEnv("EVE_ESI_REDIRECT_URI")
	if err != nil {
		return AppConfig{}, err
	}
	databaseURL, err := requiredEnv("DATABASE_URL")
	if err != nil {
		return AppConfig{}, err
	}
	redisURL := strings.TrimSpace(os.Getenv("REDIS_URL"))
	if redisURL == "" {
		redisURL = "redis://localhost:6379/0"
	}
	sessionTTL, err := durationEnv("SESSION_TTL", 7*24*time.Hour)
	if err != nil {
		return AppConfig{}, err
	}
	cookieSecure, err := boolEnv("COOKIE_SECURE", true)
	if err != nil {
		return AppConfig{}, err
	}
	trustProxyHeaders, err := boolEnv("TRUST_PROXY_HEADERS", false)
	if err != nil {
		return AppConfig{}, err
	}

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}

	return AppConfig{
		Port:              port,
		DatabaseURL:       databaseURL,
		RedisURL:          redisURL,
		SessionTTL:        sessionTTL,
		CookieSecure:      cookieSecure,
		TrustProxyHeaders: trustProxyHeaders,
		ESI: esiclient.Config{
			ClientID:    clientID,
			RedirectURI: redirectURI,
			UserAgent:   strings.TrimSpace(os.Getenv("EVE_ESI_USER_AGENT")),
			Scopes:      parseScopes(os.Getenv("EVE_ESI_SCOPES")),
		},
	}, nil
}

func requiredEnv(name string) (string, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return "", fmt.Errorf("missing %s", name)
	}
	return value, nil
}

func boolEnv(name string, defaultValue bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return defaultValue, nil
	}

	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("invalid %s: %w", name, err)
	}
	return value, nil
}

func durationEnv(name string, defaultValue time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return defaultValue, nil
	}

	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", name, err)
	}
	if value <= 0 {
		return 0, fmt.Errorf("%s must be > 0", name)
	}
	return value, nil
}

func parseScopes(raw string) []string {
	replacer := strings.NewReplacer(",", " ", "\n", " ", "\t", " ")
	parts := strings.Fields(replacer.Replace(raw))
	if len(parts) == 0 {
		return nil
	}

	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func loadDotEnvFiles() error {
	envFile := strings.TrimSpace(os.Getenv("ENV_FILE"))
	if envFile != "" {
		return loadDotEnvFile(envFile)
	}

	// Support running from repository root and from backend/.
	paths := []string{".env", "../.env"}
	for _, path := range paths {
		if err := loadDotEnvFile(path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		return nil
	}

	return nil
}

func loadDotEnvFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	lines := strings.Split(string(data), "\n")
	for i, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("%s:%d invalid env assignment", path, i+1)
		}

		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" {
			return fmt.Errorf("%s:%d empty env key", path, i+1)
		}

		if len(value) >= 2 {
			if strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"") {
				value = strings.Trim(value, "\"")
			} else if strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'") {
				value = strings.Trim(value, "'")
			}
		}

		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("set env %s from %s:%d: %w", key, path, i+1, err)
		}
	}

	return nil
}
