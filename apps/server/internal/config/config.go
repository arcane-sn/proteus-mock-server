// Package config loads and validates server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	SignupOpen   = "open"
	SignupClosed = "closed"

	DefaultPort       = 8080
	DefaultDBPath     = "./data/proteus.db"
	DefaultSignupMode = SignupOpen
)

// Config holds the server settings.
type Config struct {
	Port       int
	DBPath     string
	JWTSecret  string
	SignupMode string
}

// Load reads configuration from the process environment.
func Load() (Config, error) {
	return LoadFrom(os.Getenv)
}

// LoadFrom reads configuration using the given env getter.
func LoadFrom(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:       DefaultPort,
		DBPath:     DefaultDBPath,
		JWTSecret:  getenv("JWT_SECRET"),
		SignupMode: DefaultSignupMode,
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

	if v := getenv("SIGNUP_MODE"); v != "" {
		if v != SignupOpen && v != SignupClosed {
			return Config{}, fmt.Errorf("invalid SIGNUP_MODE %q: valid values are %q or %q", v, SignupOpen, SignupClosed)
		}
		cfg.SignupMode = v
	}

	return cfg, nil
}
