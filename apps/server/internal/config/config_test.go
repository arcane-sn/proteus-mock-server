package config

import (
	"strings"
	"testing"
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
			want: Config{Port: 8080, DBPath: "./data/proteus.db", JWTSecret: "s", SignupMode: "open"},
		},
		{
			name: "closed signup accepted and overrides",
			env:  map[string]string{"JWT_SECRET": "s", "SIGNUP_MODE": "closed", "PORT": "9000", "DB_PATH": "/tmp/x.db"},
			want: Config{Port: 9000, DBPath: "/tmp/x.db", JWTSecret: "s", SignupMode: "closed"},
		},
		{
			name:    "invalid signup mode",
			env:     map[string]string{"JWT_SECRET": "s", "SIGNUP_MODE": "invite"},
			wantErr: "open",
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
