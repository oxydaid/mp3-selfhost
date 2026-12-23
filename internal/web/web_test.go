package web_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"musik/internal/auth"
	"musik/internal/store"
	"musik/internal/track"
	"musik/internal/web"
)

func newHandler(t *testing.T) http.Handler {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	svc := track.NewService(db, dir, 1<<20)
	return web.New(svc, auth.New("admin", string(hash)), "https://x.test", 1).Handler()
}

func do(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestGuestBlockedOnAdminRoutes(t *testing.T) {
	h := newHandler(t)
	if r := do(h, "GET", "/"); r.Code != http.StatusSeeOther {
		t.Errorf("GET / = %d", r.Code)
	}
	for _, c := range [][2]string{{"POST", "/tracks"}, {"PATCH", "/tracks/1"}, {"DELETE", "/tracks/1"}} {
		if r := do(h, c[0], c[1]); r.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d", c[0], c[1], r.Code)
		}
	}
}

func TestPublicRouteOnlyServesKnownMP3(t *testing.T) {
	h := newHandler(t)
	for _, p := range []string{"/m/nope.mp3", "/m/nope.txt", "/m/..%2f..%2fetc.mp3"} {
		if r := do(h, "GET", p); r.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d", p, r.Code)
		}
	}
}

func TestLoginRateLimit(t *testing.T) {
	h := newHandler(t)
	var last int
	for i := 0; i < 6; i++ {
		req := httptest.NewRequest("POST", "/login", strings.NewReader("username=admin&password=salah"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		last = rec.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("percobaan ke-6 = %d, want 429", last)
	}
}
