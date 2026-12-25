package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/hstarorg/lane/internal/server"
)

func TestAuthSetupLoginLogoutFlow(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	uiFS := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>Lane</title>")},
	}
	srv := server.New(database, uiFS, "test-auth")
	authSvc := auth.NewService(database)
	auth.RegisterRoutes(srv.Group("/api/v1"), authSvc)

	// 1. Fresh instance is uninitialized and unauthenticated.
	rec := doJSON(srv, http.MethodGet, "/api/v1/auth/status", nil, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /status = %d, want 200", rec.Code)
	}
	var status struct {
		Initialized   bool `json:"initialized"`
		Authenticated bool `json:"authenticated"`
		User          *struct {
			ID       int64  `json:"id"`
			Username string `json:"username"`
		} `json:"user"`
	}
	decodeJSON(t, rec, &status)
	if status.Initialized || status.Authenticated || status.User != nil {
		t.Fatalf("unexpected fresh status: %+v", status)
	}

	// 2. Unauthenticated /me returns 401.
	rec = doJSON(srv, http.MethodGet, "/api/v1/auth/me", nil, nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /me unauthenticated = %d, want 401", rec.Code)
	}

	// 3. Setup rejects invalid username/password.
	for _, body := range []map[string]string{
		{"username": "a", "password": "strongpassword"},
		{"username": "bad user", "password": "strongpassword"},
		{"username": "admin", "password": "short"},
	} {
		rec = doJSON(srv, http.MethodPost, "/api/v1/auth/setup", body, nil, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST /setup(%+v) = %d, want 400", body, rec.Code)
		}
	}

	// 4. First valid setup creates owner + HttpOnly SameSite=Lax cookie (Secure=false on HTTP).
	rec = doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "admin",
		"password": "correct-password-1",
	}, nil, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /setup = %d %s, want 201", rec.Code, rec.Body.String())
	}
	setupCookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)
	if setupCookie == nil || setupCookie.Value == "" {
		t.Fatalf("expected %s cookie on setup", auth.SessionCookieName)
	}
	if !setupCookie.HttpOnly || setupCookie.SameSite != http.SameSiteLaxMode || setupCookie.Secure {
		t.Fatalf("unexpected HTTP cookie attributes: %+v", setupCookie)
	}

	// 5. Setup is permanently locked once initialized.
	rec = doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "second",
		"password": "correct-password-2",
	}, nil, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("second POST /setup = %d, want 409", rec.Code)
	}

	// 6. Authenticated /me and /status succeed with setup cookie.
	rec = doJSON(srv, http.MethodGet, "/api/v1/auth/me", nil, setupCookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /me = %d %s, want 200", rec.Code, rec.Body.String())
	}
	rec = doJSON(srv, http.MethodGet, "/api/v1/auth/status", nil, setupCookie, nil)
	decodeJSON(t, rec, &status)
	if !status.Initialized || !status.Authenticated || status.User == nil || status.User.Username != "admin" {
		t.Fatalf("unexpected authenticated status: %+v", status)
	}

	// 7. Logout physically removes session and invalidates cookie immediately.
	rec = doJSON(srv, http.MethodPost, "/api/v1/auth/logout", nil, setupCookie, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST /logout = %d, want 204", rec.Code)
	}
	rec = doJSON(srv, http.MethodGet, "/api/v1/auth/me", nil, setupCookie, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /me after logout = %d, want 401", rec.Code)
	}

	// 8. Login rejects wrong credentials.
	for _, body := range []map[string]string{
		{"username": "nobody", "password": "correct-password-1"},
		{"username": "admin", "password": "wrong-password"},
	} {
		rec = doJSON(srv, http.MethodPost, "/api/v1/auth/login", body, nil, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("POST /login(%+v) = %d, want 401", body, rec.Code)
		}
	}

	// 9. Login over HTTPS proxy sets Secure=true and rotates previous session.
	rec = doJSON(srv, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": "correct-password-1",
	}, nil, map[string]string{"X-Forwarded-Proto": "https"})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /login = %d %s, want 200", rec.Code, rec.Body.String())
	}
	loginCookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)
	if loginCookie == nil || !loginCookie.Secure {
		t.Fatalf("expected Secure=true cookie under X-Forwarded-Proto=https, got %+v", loginCookie)
	}

	// Re-login carrying loginCookie should rotate it (old cookie immediately stops working).
	rec = doJSON(srv, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": "correct-password-1",
	}, loginCookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("second POST /login = %d, want 200", rec.Code)
	}
	rotatedCookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)
	if rotatedCookie == nil || rotatedCookie.Value == loginCookie.Value {
		t.Fatalf("expected rotated session token")
	}
	if rec := doJSON(srv, http.MethodGet, "/api/v1/auth/me", nil, loginCookie, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old rotated cookie should return 401, got %d", rec.Code)
	}
	if rec := doJSON(srv, http.MethodGet, "/api/v1/auth/me", nil, rotatedCookie, nil); rec.Code != http.StatusOK {
		t.Fatalf("new rotated cookie should return 200, got %d", rec.Code)
	}

	// 10. Expired session is rejected immediately.
	if _, err := database.NewUpdate().
		Model((*db.Session)(nil)).
		Set("expires_at = ?", time.Now().UTC().Add(-time.Minute)).
		Where("1 = 1").
		Exec(ctx); err != nil {
		t.Fatalf("expire sessions: %v", err)
	}
	if rec := doJSON(srv, http.MethodGet, "/api/v1/auth/me", nil, rotatedCookie, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired session should return 401, got %d", rec.Code)
	}

	// 11. SPA routes /setup and /login still serve index.html.
	for _, p := range []string{"/setup", "/login"} {
		rec = doReq(srv, http.MethodGet, p)
		if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("<title>Lane</title>")) {
			t.Fatalf("GET %s = %d %s", p, rec.Code, rec.Body.String())
		}
	}
}

func doJSON(h http.Handler, method, target string, payload any, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	var body bytes.Buffer
	if payload != nil {
		_ = json.NewEncoder(&body).Encode(payload)
	}
	req := httptest.NewRequest(method, target, &body)
	req.RemoteAddr = "127.0.0.1:12345"
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatalf("decode JSON (%s): %v", rec.Body.String(), err)
	}
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}
