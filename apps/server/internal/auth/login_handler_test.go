package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

const testSecret = "test-secret"

func newLoginServer(t *testing.T) (http.Handler, *sql.DB) {
	t.Helper()
	db := store.OpenTest(t)
	users := NewUserRepository(db)
	r := chi.NewRouter()
	NewRegisterHandler(users, true).Mount(r)
	NewLoginHandler(users, NewRefreshTokenRepository(db), testSecret, 15*time.Minute, 7*24*time.Hour).Mount(r)
	return r, db
}

func login(h http.Handler, email, password string) *httptest.ResponseRecorder {
	body := `{"email":"` + email + `","password":"` + password + `"}`
	req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestLoginSuccessReturnsJWTAndRefreshCookie(t *testing.T) {
	h, db := newLoginServer(t)
	register(h, "a@example.com", "password123")

	rec := login(h, "A@Example.com", "password123")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body)
	}
	var body loginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	claims, err := ParseAccessJWT([]byte(testSecret), body.AccessToken, time.Now())
	if err != nil {
		t.Fatalf("access token invalid: %v", err)
	}
	if claims.Role != RoleAdmin || claims.Subject == "" {
		t.Fatalf("unexpected claims %+v", claims)
	}
	if ttl := claims.Expires - claims.Issued; ttl != int64((15 * time.Minute).Seconds()) {
		t.Fatalf("want 15 min lifetime, got %ds", ttl)
	}

	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == RefreshCookieName {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("refresh cookie not set")
	}
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode ||
		cookie.Path != AuthCookiePath || cookie.MaxAge != int((7*24*time.Hour).Seconds()) {
		t.Fatalf("wrong cookie attributes: %+v", cookie)
	}

	// Only the hash is stored.
	var n int
	err = db.QueryRow("SELECT COUNT(*) FROM refresh_tokens WHERE token_hash = ? AND family_id <> ''",
		HashRefreshToken(cookie.Value)).Scan(&n)
	if err != nil || n != 1 {
		t.Fatalf("want stored hashed token, n=%d err=%v", n, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM refresh_tokens WHERE token_hash = ?", cookie.Value).Scan(&n); err != nil || n != 0 {
		t.Fatalf("plain token must not be stored, n=%d err=%v", n, err)
	}
}

func TestLoginSameUnauthorizedForWrongPasswordAndUnknownEmail(t *testing.T) {
	h, _ := newLoginServer(t)
	register(h, "a@example.com", "password123")

	wrong := login(h, "a@example.com", "wrong-password")
	unknown := login(h, "nobody@example.com", "password123")
	if wrong.Code != http.StatusUnauthorized || unknown.Code != http.StatusUnauthorized {
		t.Fatalf("want 401/401, got %d/%d", wrong.Code, unknown.Code)
	}
	if wrong.Body.String() != unknown.Body.String() {
		t.Fatalf("bodies differ: %q vs %q", wrong.Body, unknown.Body)
	}
	if len(wrong.Result().Cookies()) != 0 || len(unknown.Result().Cookies()) != 0 {
		t.Fatal("no cookie expected on failed login")
	}
}

func TestLoginRejectsMalformedBody(t *testing.T) {
	h, _ := newLoginServer(t)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader("{"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rec.Code)
	}
}

func TestAccessJWTRejectsExpiredAndTampered(t *testing.T) {
	secret := []byte(testSecret)
	now := time.Now()
	tok, err := IssueAccessJWT(secret, "u1", RoleUser, time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseAccessJWT(secret, tok, now.Add(2*time.Minute)); err == nil {
		t.Fatal("expired token accepted")
	}
	if _, err := ParseAccessJWT([]byte("other"), tok, now); err == nil {
		t.Fatal("token with wrong secret accepted")
	}
}

func TestRefreshTokenRotateAndRevokeFamily(t *testing.T) {
	db := store.OpenTest(t)
	users := NewUserRepository(db)
	repo := NewRefreshTokenRepository(db)
	u := newUser(t, users, "a@example.com")
	ctx := context.Background()

	first := &RefreshToken{UserID: u.ID, TokenHash: "h1", ExpiresAt: time.Now().Add(time.Hour)}
	if err := repo.Create(ctx, u.ID, first); err != nil {
		t.Fatal(err)
	}
	next := &RefreshToken{TokenHash: "h2", ExpiresAt: time.Now().Add(time.Hour)}
	if err := repo.Rotate(ctx, u.ID, first, next); err != nil {
		t.Fatal(err)
	}
	if next.FamilyID != first.FamilyID {
		t.Fatal("rotated token must keep the family")
	}
	if err := repo.Rotate(ctx, u.ID, first, &RefreshToken{TokenHash: "h3"}); err == nil {
		t.Fatal("rotating a used token must fail")
	}
	used, err := repo.LookupByTokenHash(ctx, "h1")
	if err != nil || used.UsedAt == nil {
		t.Fatalf("used token should be visible: %+v %v", used, err)
	}

	if err := repo.RevokeFamily(ctx, u.ID, first.FamilyID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.FindByTokenHash(ctx, "h2"); err != ErrNotFound {
		t.Fatalf("family member should be revoked, got %v", err)
	}
}
