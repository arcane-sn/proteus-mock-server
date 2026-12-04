package auth

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

func newRegisterServer(t *testing.T, signupEnabled bool) (http.Handler, *sql.DB) {
	t.Helper()
	db := store.OpenTest(t)
	r := chi.NewRouter()
	NewRegisterHandler(NewUserRepository(db), signupEnabled).Mount(r)
	return r, db
}

func register(h http.Handler, email, password string) *httptest.ResponseRecorder {
	body := `{"email":"` + email + `","password":"` + password + `"}`
	req := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func roleOf(t *testing.T, db *sql.DB, email string) string {
	t.Helper()
	var role string
	if err := db.QueryRow("SELECT role FROM users WHERE email = ?", email).Scan(&role); err != nil {
		t.Fatalf("read role: %v", err)
	}
	return role
}

func TestRegisterFirstUserIsAdminEvenWhenSignupClosed(t *testing.T) {
	h, db := newRegisterServer(t, false)
	rec := register(h, "Admin@Example.com", "password123")
	if rec.Code != http.StatusCreated {
		t.Fatalf("want 201, got %d: %s", rec.Code, rec.Body)
	}
	if got := roleOf(t, db, "admin@example.com"); got != RoleAdmin {
		t.Fatalf("want admin, got %q", got)
	}
}

func TestRegisterSecondUserForbiddenWhenSignupClosed(t *testing.T) {
	h, db := newRegisterServer(t, false)
	register(h, "a@example.com", "password123")
	rec := register(h, "b@example.com", "password123")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", rec.Code)
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&n); err != nil || n != 1 {
		t.Fatalf("want 1 user, got %d (err %v)", n, err)
	}
}

func TestRegisterSecondUserSucceedsWhenSignupOpen(t *testing.T) {
	h, db := newRegisterServer(t, true)
	register(h, "a@example.com", "password123")
	rec := register(h, "b@example.com", "password123")
	if rec.Code != http.StatusCreated {
		t.Fatalf("want 201, got %d: %s", rec.Code, rec.Body)
	}
	if got := roleOf(t, db, "b@example.com"); got != RoleUser {
		t.Fatalf("want user, got %q", got)
	}
}

func TestRegisterDuplicateEmail(t *testing.T) {
	h, _ := newRegisterServer(t, true)
	register(h, "a@example.com", "password123")
	rec := register(h, "A@example.com", "password123")
	if rec.Code != http.StatusConflict {
		t.Fatalf("want 409, got %d", rec.Code)
	}
}

func TestRegisterRejectsInvalidInput(t *testing.T) {
	h, _ := newRegisterServer(t, true)
	cases := map[string][2]string{
		"bad email":      {"not-an-email", "password123"},
		"short password": {"a@example.com", "short"},
		"long password":  {"a@example.com", strings.Repeat("x", MaxPasswordLength+1)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rec := register(h, c[0], c[1])
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("want 422, got %d", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), `"error"`) {
				t.Fatalf("want error message, got %s", rec.Body)
			}
		})
	}
}

func TestRegisterRejectsMalformedBody(t *testing.T) {
	h, _ := newRegisterServer(t, true)
	req := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader("{"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rec.Code)
	}
}

func TestRegisterStoresArgon2idHash(t *testing.T) {
	h, db := newRegisterServer(t, false)
	const password = "password123"
	register(h, "a@example.com", password)
	var hash string
	if err := db.QueryRow("SELECT password_hash FROM users WHERE email = ?", "a@example.com").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") || strings.Contains(hash, password) {
		t.Fatalf("not an argon2id hash: %q", hash)
	}
	if ok, err := VerifyPassword(password, hash); err != nil || !ok {
		t.Fatalf("hash does not verify: %v", err)
	}
}
