package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadFrom(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr string
	}{
		{
			name: "defaults with only jwt secret",
			env:  map[string]string{"JWT_SECRET": "s"},
			want: Config{Port: 8080, DBPath: "./data/proteus.db", JWTSecret: "s",
				AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: 7 * 24 * time.Hour},
		},
		{
			name: "overrides",
			env: map[string]string{"JWT_SECRET": "s", "SIGNUP_ENABLED": "true", "PORT": "9000", "DB_PATH": "/tmp/x.db",
				"ACCESS_TOKEN_TTL": "30m", "REFRESH_TOKEN_TTL": "14d"},
			want: Config{Port: 9000, DBPath: "/tmp/x.db", JWTSecret: "s", SignupEnabled: true,
				AccessTokenTTL: 30 * time.Minute, RefreshTokenTTL: 14 * 24 * time.Hour},
		},
		{
			name:    "invalid signup enabled",
			env:     map[string]string{"JWT_SECRET": "s", "SIGNUP_ENABLED": "maybe"},
			wantErr: "SIGNUP_ENABLED",
		},
		{
			name:    "invalid access ttl",
			env:     map[string]string{"JWT_SECRET": "s", "ACCESS_TOKEN_TTL": "soon"},
			wantErr: "ACCESS_TOKEN_TTL",
		},
		{
			name:    "non-positive refresh ttl",
			env:     map[string]string{"JWT_SECRET": "s", "REFRESH_TOKEN_TTL": "0s"},
			wantErr: "REFRESH_TOKEN_TTL",
		},
		{
			name:    "missing jwt secret",
			env:     map[string]string{},
			wantErr: "JWT_SECRET is required",
		},
		{
			name:    "port not a number",
			env:     map[string]string{"JWT_SECRET": "s", "PORT": "abc"},
			wantErr: "abc",
		},
		{
			name:    "port zero",
			env:     map[string]string{"JWT_SECRET": "s", "PORT": "0"},
			wantErr: "PORT",
		},
		{
			name:    "port too large",
			env:     map[string]string{"JWT_SECRET": "s", "PORT": "70000"},
			wantErr: "70000",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LoadFrom(func(k string) string { return tt.env[k] })
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %q does not contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
