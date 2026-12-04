package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const mwSecret = "test-secret-test-secret-test-secret"

func mwServer(t *testing.T) http.Handler {
	t.Helper()
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := IdentityFromContext(r.Context())
		_, _ = w.Write([]byte(id.UserID + ":" + id.Role))
	})
	mux := http.NewServeMux()
	mux.Handle("/data", ok)
	mux.Handle("/admin", requireAdmin(ok))
	return Authenticate(mwSecret)(mux)
}

func doReq(h http.Handler, path, authz string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func jwtFor(t *testing.T, role string, now time.Time, ttl time.Duration) string {
	t.Helper()
	tok, err := IssueAccessJWT([]byte(mwSecret), "u1", role, ttl, now)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestAuthenticateRejectsBadTokens(t *testing.T) {
	h := mwServer(t)
	valid := jwtFor(t, RoleUser, time.Now(), time.Minute)
	expired := jwtFor(t, RoleUser, time.Now().Add(-time.Hour), time.Minute)
	other, _ := IssueAccessJWT([]byte("another-secret"), "u1", RoleUser, time.Minute, time.Now())

	cases := map[string]string{
		"missing":      "",
		"no scheme":    valid,
		"wrong scheme": "Basic " + valid,
		"malformed":    "Bearer not.a.jwt",
		"garbage":      "Bearer abc",
		"expired":      "Bearer " + expired,
		"bad sig":      "Bearer " + other,
	}
	for name, authz := range cases {
		if rec := doReq(h, "/data", authz); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: status = %d, want 401", name, rec.Code)
		}
	}
}

func TestAuthenticatePutsIdentityInContext(t *testing.T) {
	rec := doReq(mwServer(t), "/data", "Bearer "+jwtFor(t, RoleUser, time.Now(), time.Minute))
	if rec.Code != http.StatusOK || rec.Body.String() != "u1:user" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestRequireAdmin(t *testing.T) {
	h := mwServer(t)
	user := jwtFor(t, RoleUser, time.Now(), time.Minute)
	admin := jwtFor(t, RoleAdmin, time.Now(), time.Minute)
	if rec := doReq(h, "/admin", "Bearer "+user); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin status = %d, want 403", rec.Code)
	}
	if rec := doReq(h, "/admin", "Bearer "+admin); rec.Code != http.StatusOK {
		t.Fatalf("admin status = %d, want 200", rec.Code)
	}
	if rec := doReq(h, "/admin", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d, want 401", rec.Code)
	}
}
