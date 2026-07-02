package config

import (
	"bufio"
	"log/slog"
	"os"
	"strings"
)

type Config struct {
	DatabaseURL       string
	SessionSecret     string
	AppURL            string
	Port              string
	Env               string // development | production
	ResendAPIKey      string
	TwilioAccountSID  string
	TwilioAuthToken   string
	TwilioPhoneNumber string
}

// Load reads configuration from a .env file (if present) and environment
// variables. Environment variables take precedence over .env entries.
func Load() (*Config, error) {
	loadDotEnv(".env")

	cfg := &Config{
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		SessionSecret:     os.Getenv("SESSION_SECRET"),
		AppURL:            envOr("APP_URL", "http://localhost:8080"),
		Port:              envOr("PORT", "8080"),
		Env:               envOr("APP_ENV", "development"),
		ResendAPIKey:      os.Getenv("RESEND_API_KEY"),
		TwilioAccountSID:  os.Getenv("TWILIO_ACCOUNT_SID"),
		TwilioAuthToken:   os.Getenv("TWILIO_AUTH_TOKEN"),
		TwilioPhoneNumber: os.Getenv("TWILIO_PHONE_NUMBER"),
	}

	if cfg.SessionSecret == "" {
		if cfg.IsProduction() {
			return nil, errMissing("SESSION_SECRET")
		}
		cfg.SessionSecret = "dev-insecure-session-secret-do-not-use-in-prod"
		slog.Warn("SESSION_SECRET is not set; using an insecure development default")
	}
	if cfg.DatabaseURL == "" && cfg.IsProduction() {
		return nil, errMissing("DATABASE_URL")
	}
	return cfg, nil
}

func (c *Config) IsProduction() bool { return c.Env == "production" }

// SecureCookies reports whether session cookies should be marked Secure.
func (c *Config) SecureCookies() bool { return strings.HasPrefix(c.AppURL, "https://") }

type missingVarError string

func (e missingVarError) Error() string { return "required environment variable not set: " + string(e) }

func errMissing(name string) error { return missingVarError(name) }

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// loadDotEnv parses a simple KEY=VALUE file and sets any keys that are not
// already present in the environment. Missing file is not an error.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		val = strings.Trim(val, `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, val)
		}
	}
}
