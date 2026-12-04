package template

import (
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestGeneratorsDefaults(t *testing.T) {
	before := time.Now().Unix()

	now, err := Render("{{ now }}", RequestData{})
	if err != nil {
		t.Fatalf("now: %v", err)
	}
	if _, err := time.Parse(time.RFC3339, now); err != nil {
		t.Errorf("now %q is not RFC3339: %v", now, err)
	}

	tsText, err := Render("{{timestamp}}", RequestData{})
	if err != nil {
		t.Fatalf("timestamp: %v", err)
	}
	ts, err := strconv.ParseInt(tsText, 10, 64)
	if err != nil {
		t.Fatalf("timestamp %q is not an integer: %v", tsText, err)
	}
	if ts < before || ts > time.Now().Unix()+1 {
		t.Errorf("timestamp %d not close to current time", ts)
	}

	id, err := Render("{{ uuid }}", RequestData{})
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		t.Fatalf("uuid %q invalid: %v", id, err)
	}
	if parsed.Version() != 4 {
		t.Errorf("uuid version = %d, want 4", parsed.Version())
	}
}

func TestGeneratorsInjected(t *testing.T) {
	fixed := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)
	e := &Engine{
		Clock:      func() time.Time { return fixed },
		UUIDSource: func() string { return "fixed-uuid" },
	}
	tests := []struct {
		name string
		tmpl string
		want string
	}{
		{"uuid", "{{ uuid }}", "fixed-uuid"},
		{"uuid no spaces", "{{uuid}}", "fixed-uuid"},
		{"now", "{{ now }}", "2024-05-06T07:08:09Z"},
		{"timestamp", "{{ timestamp }}", strconv.FormatInt(fixed.Unix(), 10)},
		{"combined", "{{ uuid }}@{{ now }}", "fixed-uuid@2024-05-06T07:08:09Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := e.Render(tt.tmpl, RequestData{})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEngineZeroValueUsesDefaults(t *testing.T) {
	got, err := (&Engine{}).Render("{{ uuid }}", RequestData{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := uuid.Parse(got); err != nil {
		t.Errorf("uuid %q invalid: %v", got, err)
	}
}
