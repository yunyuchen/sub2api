package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration for spool-analytics.
type Config struct {
	ListenAddr    string
	DatabaseURL   string
	DemoMode      bool
	Timezone      string
	Location      *time.Location
	AdminPassword string
	AdminAPIToken string
	SessionSecret []byte
	CookieSecure  bool
	NoAuth        bool
}

// Load parses environment variables and command-line flags into Config.
func Load(args []string) (*Config, error) {
	fs := flag.NewFlagSet("spool-analytics", flag.ContinueOnError)

	listenDefault := envOr("LISTEN_ADDR", ":10088")
	dbDefault := os.Getenv("DATABASE_URL")
	demoDefault := envBool("ANALYTICS_DEMO", false)
	tzDefault := envOr("ANALYTICS_TIMEZONE", "Asia/Shanghai")
	passDefault := os.Getenv("ADMIN_PASSWORD")
	tokenDefault := os.Getenv("ADMIN_API_TOKEN")
	secretDefault := os.Getenv("SESSION_SECRET")
	cookieSecureDefault := envBool("COOKIE_SECURE", false)
	noAuthDefault := envBool("ANALYTICS_NO_AUTH", false)

	var cfg Config
	var secretStr string

	fs.StringVar(&cfg.ListenAddr, "listen", listenDefault, "HTTP listen address (LISTEN_ADDR)")
	fs.StringVar(&cfg.DatabaseURL, "database-url", dbDefault, "PostgreSQL read-only DSN (DATABASE_URL)")
	fs.BoolVar(&cfg.DemoMode, "demo", demoDefault, "Enable deterministic demo dataset (ANALYTICS_DEMO)")
	fs.StringVar(&cfg.Timezone, "timezone", tzDefault, "IANA timezone for period boundaries (ANALYTICS_TIMEZONE)")
	fs.StringVar(&cfg.AdminPassword, "admin-password", passDefault, "Admin login password (ADMIN_PASSWORD)")
	fs.StringVar(&cfg.AdminAPIToken, "admin-token", tokenDefault, "Optional Bearer API token (ADMIN_API_TOKEN)")
	fs.StringVar(&secretStr, "session-secret", secretDefault, "HMAC session secret (SESSION_SECRET)")
	fs.BoolVar(&cfg.CookieSecure, "cookie-secure", cookieSecureDefault, "Set Secure flag on session cookie (COOKIE_SECURE)")
	fs.BoolVar(&cfg.NoAuth, "no-auth", noAuthDefault, "Disable authentication for local development (ANALYTICS_NO_AUTH)")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", cfg.Timezone, err)
	}
	cfg.Location = loc

	if !cfg.DemoMode && strings.TrimSpace(cfg.DatabaseURL) == "" {
		return nil, errors.New("DATABASE_URL is required unless --demo / ANALYTICS_DEMO=true is set")
	}

	if !cfg.NoAuth && strings.TrimSpace(cfg.AdminPassword) == "" {
		return nil, errors.New("ADMIN_PASSWORD is required unless --no-auth / ANALYTICS_NO_AUTH=true is set")
	}

	if strings.TrimSpace(secretStr) != "" {
		cfg.SessionSecret = []byte(secretStr)
	} else {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return nil, fmt.Errorf("generate session secret: %w", err)
		}
		cfg.SessionSecret = []byte(hex.EncodeToString(buf))
	}

	return &cfg, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}
