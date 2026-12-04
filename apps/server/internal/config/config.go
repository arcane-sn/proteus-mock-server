// Package config loads and validates server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultPort            = 8080
	DefaultDBPath          = "./data/proteus.db"
	DefaultSignupEnabled   = false
	DefaultAccessTokenTTL  = 15 * time.Minute
	DefaultRefreshTokenTTL = 7 * 24 * time.Hour
)

// Config holds the server settings.
type Config struct {
	Port            int
	DBPath          string
	JWTSecret       string
	SignupEnabled   bool
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
}

// parseTTL parses a positive duration such as "15m", "168h" or "7d".
func parseTTL(name, v string) (time.Duration, error) {
	v = strings.TrimSpace(v)
	var d time.Duration
	var err error
	if days, ok := strings.CutSuffix(v, "d"); ok {
		var n int
		n, err = strconv.Atoi(days)
		d = time.Duration(n) * 24 * time.Hour
	} else {
		d, err = time.ParseDuration(v)
	}
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid %s %q: must be a positive duration like 15m, 24h or 7d", name, v)
	}
	return d, nil
}

// Load reads configuration from the process environment.
func Load() (Config, error) {
	return LoadFrom(os.Getenv)
}

// LoadFrom reads configuration using the given env getter.
func LoadFrom(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:            DefaultPort,
		DBPath:          DefaultDBPath,
		JWTSecret:       getenv("JWT_SECRET"),
		SignupEnabled:   DefaultSignupEnabled,
		AccessTokenTTL:  DefaultAccessTokenTTL,
		RefreshTokenTTL: DefaultRefreshTokenTTL,
	}

	if v := getenv("DB_PATH"); v != "" {
		cfg.DBPath = v
	}

	if cfg.JWTSecret == "" {
		return Config{}, errors.New("JWT_SECRET is required")
	}

	if v := getenv("PORT"); v != "" {
		p, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || p < 1 || p > 65535 {
			return Config{}, fmt.Errorf("invalid PORT %q: must be a number between 1 and 65535", v)
		}
		cfg.Port = p
	}

	if v := getenv("SIGNUP_ENABLED"); v != "" {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return Config{}, fmt.Errorf("invalid SIGNUP_ENABLED %q: valid values are true or false", v)
		}
		cfg.SignupEnabled = b
	}

	if v := getenv("ACCESS_TOKEN_TTL"); v != "" {
		d, err := parseTTL("ACCESS_TOKEN_TTL", v)
		if err != nil {
			return Config{}, err
		}
		cfg.AccessTokenTTL = d
	}

	if v := getenv("REFRESH_TOKEN_TTL"); v != "" {
		d, err := parseTTL("REFRESH_TOKEN_TTL", v)
		if err != nil {
			return Config{}, err
		}
		cfg.RefreshTokenTTL = d
	}

	return cfg, nil
}
