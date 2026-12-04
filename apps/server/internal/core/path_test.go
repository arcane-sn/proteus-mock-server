package core

import (
	"reflect"
	"testing"
)

func TestMatchPath(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		path    string
		wantOK  bool
		want    map[string]string
	}{
		{"exact match", "/users/list", "/users/list", true, map[string]string{}},
		{"literal mismatch", "/users/list", "/users/other", false, nil},
		{"case sensitive", "/users/list", "/Users/list", false, nil},
		{"path has more segments", "/users", "/users/42", false, nil},
		{"path has fewer segments", "/users/:id", "/users", false, nil},
		{"single param", "/users/:id", "/users/42", true, map[string]string{"id": "42"}},
		{"multiple params", "/users/:uid/posts/:pid", "/users/7/posts/99", true, map[string]string{"uid": "7", "pid": "99"}},
		{"param with literal mismatch", "/users/:id/posts", "/users/1/comments", false, nil},
		{"param empty segment", "/users/:id", "/users/", false, nil},
		{"param empty middle segment", "/users/:id/posts", "/users//posts", false, nil},
		{"root path", "/", "/", true, map[string]string{}},
		{"root vs non-root", "/", "/users", false, nil},
		{"trailing slash on path", "/users/:id", "/users/42/", true, map[string]string{"id": "42"}},
		{"trailing slash on pattern", "/users/", "/users", true, map[string]string{}},
		{"no leading slash", "users/:id", "/users/42", true, map[string]string{"id": "42"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := matchPath(tt.pattern, tt.path)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("params = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSpecificity(t *testing.T) {
	tests := []struct {
		pattern string
		want    int
	}{
		{"/", 0},
		{"/users", 1},
		{"/users/:id", 1},
		{"/users/me", 2},
		{"/users/:uid/posts/:pid", 2},
		{"/users/:uid/posts/all", 3},
		{"/users/me/", 2},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			if got := specificity(tt.pattern); got != tt.want {
				t.Errorf("specificity(%q) = %d, want %d", tt.pattern, got, tt.want)
			}
		})
	}
}
