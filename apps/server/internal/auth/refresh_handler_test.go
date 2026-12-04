package auth

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

func newRefreshServer(t *testing.T) (http.Handler, *sql.DB) {
	t.Helper()
	db := store.OpenTest(t)
	users := NewUserRepository(db)
	tokens := NewRefreshTokenRepository(db)
	r := chi.NewRouter()
	NewRegisterHandler(users, true).Mount(r)
	NewLoginHandler(users, tokens, testSecret, 15*time.Minute, 7*24*time.Hour).Mount(r)
	svc := NewRefreshService(users, tokens, testSecret, 15*time.Minute, 7*24*time.Hour)
	NewRefreshHandler(svc, 15*time.Minute, 7*24*time.Hour).Mount(r)
	return r, db
}

func postWithCookie(h http.Handler, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: token})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func cookieOf(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == RefreshCookieName {
			return c
		}
	}
	return nil
}

func loginToken(t *testing.T, h http.Handler) string {
	t.Helper()
	register(h, "a@example.com", "password123")
	rec := login(h, "a@example.com", "password123")
	c := cookieOf(rec)
	if rec.Code != http.StatusOK || c == nil {
		t.Fatalf("login failed: %d", rec.Code)
	}
	return c.Value
}

func assertCleared(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	c := cookieOf(rec)
	if c == nil || c.MaxAge >= 0 || c.Value != "" {
		t.Fatalf("cookie not cleared: %+v", c)
	}
}

func TestRefreshRotatesTokenAndIssuesJWT(t *testing.T) {
	h, _ := newRefreshServer(t)
	old := loginToken(t, h)

	rec := postWithCookie(h, "/auth/refresh", old)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body)
	}
	var body loginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseAccessJWT([]byte(testSecret), body.AccessToken, time.Now()); err != nil {
		t.Fatalf("access token invalid: %v", err)
	}
	c := cookieOf(rec)
	if c == nil || c.Value == "" || c.Value == old {
		t.Fatalf("want a new refresh cookie, got %+v", c)
	}
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != AuthCookiePath {
		t.Fatalf("wrong cookie attributes: %+v", c)
	}

	// Old token no longer works; the new one does (fresh family below to keep this isolated).
	if rec := postWithCookie(h, "/auth/refresh", c.Value); rec.Code != http.StatusOK {
		t.Fatalf("new token should work, got %d", rec.Code)
	}
}

func TestRefreshReuseRevokesFamily(t *testing.T) {
	h, _ := newRefreshServer(t)
	old := loginToken(t, h)

	rec := postWithCookie(h, "/auth/refresh", old)
	newest := cookieOf(rec).Value

	reuse := postWithCookie(h, "/auth/refresh", old)
	if reuse.Code != http.StatusUnauthorized {
		t.Fatalf("reuse: want 401, got %d", reuse.Code)
	}
	assertCleared(t, reuse)

	after := postWithCookie(h, "/auth/refresh", newest)
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("newest token must be revoked, got %d", after.Code)
	}
	assertCleared(t, after)
}

func TestRefreshRejectsMissingUnknownExpiredRevoked(t *testing.T) {
	h, db := newRefreshServer(t)
	tok := loginToken(t, h)

	for name, token := range map[string]string{"missing": "", "unknown": "nope"} {
		rec := postWithCookie(h, "/auth/refresh", token)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s: want 401, got %d", name, rec.Code)
		}
		assertCleared(t, rec)
	}

	hash := HashRefreshToken(tok)
	if _, err := db.Exec("UPDATE refresh_tokens SET expires_at = ? WHERE token_hash = ?",
		time.Now().Add(-time.Hour).UTC(), hash); err != nil {
		t.Fatal(err)
	}
	rec := postWithCookie(h, "/auth/refresh", tok)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired: want 401, got %d", rec.Code)
	}
	assertCleared(t, rec)

	if _, err := db.Exec("UPDATE refresh_tokens SET expires_at = ?, revoked_at = ? WHERE token_hash = ?",
		time.Now().Add(time.Hour).UTC(), time.Now().UTC(), hash); err != nil {
		t.Fatal(err)
	}
	rec = postWithCookie(h, "/auth/refresh", tok)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked: want 401, got %d", rec.Code)
	}
	assertCleared(t, rec)
}

func TestLogoutRevokesRefreshToken(t *testing.T) {
	h, _ := newRefreshServer(t)
	tok := loginToken(t, h)

	rec := postWithCookie(h, "/auth/logout", tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	assertCleared(t, rec)

	if rec := postWithCookie(h, "/auth/refresh", tok); rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout: want 401, got %d", rec.Code)
	}
}

func TestLogoutWithoutSessionSucceeds(t *testing.T) {
	h, _ := newRefreshServer(t)
	for _, token := range []string{"", "garbage"} {
		rec := postWithCookie(h, "/auth/logout", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("token %q: want 200, got %d", token, rec.Code)
		}
		assertCleared(t, rec)
	}
}
