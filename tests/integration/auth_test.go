package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/hstarorg/lane/internal/feature/target"
	"github.com/hstarorg/lane/internal/provider"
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

func TestAuthSessionsKickAndChangePassword(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	srv := server.New(database, nil, "test-auth-sessions")
	authSvc := auth.NewService(database)
	var kickedIDs []int64
	authSvc.SetSessionKickHook(func(sessionID int64) {
		kickedIDs = append(kickedIDs, sessionID)
	})
	auth.RegisterRoutes(srv.Group("/api/v1"), authSvc)

	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "password-1",
	}, nil, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d %s", rec.Code, rec.Body.String())
	}
	c1 := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	// Open two more sessions from other devices with realistic UA & proxy headers.
	rec = doJSON(srv, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "owner",
		"password": "password-1",
	}, nil, map[string]string{
		"User-Agent":      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0",
		"X-Forwarded-For": "130.211.243.209",
		"CF-IPCountry":    "TW",
	})
	c2 := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	rec = doJSON(srv, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "owner",
		"password": "password-1",
	}, nil, map[string]string{
		"User-Agent": "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1",
	})
	c3 := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	// Simulate legacy session (c1 created with empty UA) making an authenticated request from Chrome on Windows -> TouchSession backfills and persists metadata.
	rec = doJSON(srv, http.MethodGet, "/api/v1/auth/sessions", nil, c1, map[string]string{
		"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /sessions = %d %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Sessions []struct {
			ID         int64  `json:"id"`
			IsCurrent  bool   `json:"is_current"`
			Device     string `json:"device"`
			DeviceType string `json:"device_type"`
			OS         string `json:"os"`
			Browser    string `json:"browser"`
			IP         string `json:"ip"`
			Location   string `json:"location"`
			LastSeenAt string `json:"last_seen_at"`
		} `json:"sessions"`
	}
	decodeJSON(t, rec, &listResp)
	if len(listResp.Sessions) != 3 {
		t.Fatalf("expected 3 sessions, got %d", len(listResp.Sessions))
	}
	var sawMacEdge, sawIPhoneSafari, sawBackfilledWinChrome bool
	for _, s := range listResp.Sessions {
		if s.LastSeenAt == "" {
			t.Fatalf("expected last_seen_at populated for session %d", s.ID)
		}
		if s.Device == "Macintosh" && s.OS == "macOS" && s.Browser == "Edge" && s.IP == "130.211.243.209" && s.Location == "TW" && s.DeviceType == "desktop" {
			sawMacEdge = true
		}
		if s.Device == "iPhone" && s.OS == "iOS" && s.Browser == "Safari" && s.DeviceType == "mobile" {
			sawIPhoneSafari = true
		}
		if s.IsCurrent && s.Device == "PC" && s.OS == "Windows" && s.Browser == "Chrome" && s.Location == "Local network" {
			sawBackfilledWinChrome = true
		}
	}
	if !sawMacEdge || !sawIPhoneSafari || !sawBackfilledWinChrome {
		t.Fatalf("expected parsed session metadata (macEdge=%v, iPhoneSafari=%v, backfilled=%v), got %+v", sawMacEdge, sawIPhoneSafari, sawBackfilledWinChrome, listResp.Sessions)
	}

	// Kick one non-current session individually.
	var otherID int64
	for _, s := range listResp.Sessions {
		if !s.IsCurrent {
			otherID = s.ID
			break
		}
	}
	rec = doJSON(srv, http.MethodDelete, fmt.Sprintf("/api/v1/auth/sessions/%d", otherID), nil, c1, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /sessions/:id = %d %s", rec.Code, rec.Body.String())
	}
	if len(kickedIDs) != 1 || kickedIDs[0] != otherID {
		t.Fatalf("expected kick hook called for %d, got %v", otherID, kickedIDs)
	}

	// Kick all remaining other sessions from c1.
	rec = doJSON(srv, http.MethodDelete, "/api/v1/auth/sessions", nil, c1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /sessions = %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(srv, http.MethodGet, "/api/v1/auth/me", nil, c2, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("c2 should be 401 after kick, got %d", rec.Code)
	}
	if rec := doJSON(srv, http.MethodGet, "/api/v1/auth/me", nil, c3, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("c3 should be 401 after kick, got %d", rec.Code)
	}
	if rec := doJSON(srv, http.MethodGet, "/api/v1/auth/me", nil, c1, nil); rec.Code != http.StatusOK {
		t.Fatalf("c1 should remain 200, got %d", rec.Code)
	}

	// Change password rejects wrong or oversized current password, then revokes all sessions on success.
	rec = doJSON(srv, http.MethodPost, "/api/v1/auth/password", map[string]string{
		"current_password": string(bytes.Repeat([]byte("a"), 200)),
		"new_password":     "password-2",
	}, c1, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized current password = %d, want 400", rec.Code)
	}

	rec = doJSON(srv, http.MethodPost, "/api/v1/auth/password", map[string]string{
		"current_password": "wrong",
		"new_password":     "password-2",
	}, c1, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong current password = %d, want 400", rec.Code)
	}

	rec = doJSON(srv, http.MethodPost, "/api/v1/auth/password", map[string]string{
		"current_password": "password-1",
		"new_password":     "password-2",
	}, c1, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("change password = %d %s, want 204", rec.Code, rec.Body.String())
	}
	if rec := doJSON(srv, http.MethodGet, "/api/v1/auth/me", nil, c1, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("c1 should be invalidated after password change, got %d", rec.Code)
	}
	if rec := doJSON(srv, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "owner",
		"password": "password-2",
	}, nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("login with new password = %d, want 200", rec.Code)
	}
}

func TestAuthLoginRateLimit(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	uiFS := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!doctype html>")}}
	srv := server.New(database, uiFS, "test-auth-ratelimit")
	auth.RegisterRoutes(srv.Group("/api/v1"), auth.NewService(database))

	// Exhaust the per-IP burst (10) from 127.0.0.1 using fast-failing empty credentials.
	for i := range 10 {
		rec := doJSON(srv, http.MethodPost, "/api/v1/auth/login", map[string]string{
			"username": "",
			"password": "",
		}, nil, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status = %d, want 401", i+1, rec.Code)
		}
	}

	// 11th rapid attempt from the same IP is rejected with 429 Too Many Requests.
	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "",
		"password": "",
	}, nil, nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("11th attempt: status = %d %s, want 429", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatalf("expected Retry-After header on 429 response")
	}
	var errResp struct {
		Code string `json:"code"`
	}
	decodeJSON(t, rec, &errResp)
	if errResp.Code != "too_many_requests" {
		t.Fatalf("error code = %q, want too_many_requests", errResp.Code)
	}

	// A different client IP keeps its own independent bucket.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"","password":""}`))
	req.RemoteAddr = "198.51.100.7:43210"
	req.Header.Set("Content-Type", "application/json")
	otherRec := httptest.NewRecorder()
	srv.ServeHTTP(otherRec, req)
	if otherRec.Code != http.StatusUnauthorized {
		t.Fatalf("different IP status = %d, want 401", otherRec.Code)
	}

	// Default server ignores untrusted X-Forwarded-For (cannot spoof around 429).
	spoofRec := doJSON(srv, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "",
		"password": "",
	}, nil, map[string]string{"X-Forwarded-For": "203.0.113.99"})
	if spoofRec.Code != http.StatusTooManyRequests {
		t.Fatalf("untrusted XFF should stay rate-limited (429), got %d", spoofRec.Code)
	}

	// Behind a configured trusted reverse proxy, distinct XFF clients get independent buckets
	// while leftmost client-spoofed XFF entries still map to the real rightmost untrusted IP.
	proxiedSrv := server.New(database, uiFS, "test-auth-proxied")
	if err := server.ConfigureTrustedProxies(proxiedSrv, "127.0.0.1/32"); err != nil {
		t.Fatalf("ConfigureTrustedProxies: %v", err)
	}
	auth.RegisterRoutes(proxiedSrv.Group("/api/v1"), auth.NewService(database))

	for i := range 10 {
		r := doJSON(proxiedSrv, http.MethodPost, "/api/v1/auth/login", map[string]string{
			"username": "",
			"password": "",
		}, nil, map[string]string{"X-Forwarded-For": fmt.Sprintf("1.2.3.%d, 198.51.100.55", i)})
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("proxied attacker attempt %d = %d, want 401", i+1, r.Code)
		}
	}
	// 11th attempt from same real client (even with a different spoofed leftmost IP) MUST be 429.
	if r := doJSON(proxiedSrv, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "",
		"password": "",
	}, nil, map[string]string{"X-Forwarded-For": "9.9.9.9, 198.51.100.55"}); r.Code != http.StatusTooManyRequests {
		t.Fatalf("proxied spoofed leftmost XFF should hit 429, got %d", r.Code)
	}
	// Legitimate owner coming through the SAME reverse proxy (127.0.0.1) from a different client IP MUST NOT be locked out.
	if r := doJSON(proxiedSrv, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "",
		"password": "",
	}, nil, map[string]string{"X-Forwarded-For": "203.0.113.10"}); r.Code != http.StatusUnauthorized {
		t.Fatalf("legitimate client behind trusted proxy was locked out: got %d, want 401", r.Code)
	}

	// Database-level singleton owner index blocks inserting a second distinct user row even outside Setup's fast-check.
	now := time.Now().UTC()
	if _, err := database.NewInsert().Model(&db.User{
		Username:     "owner1",
		PasswordHash: "hash1",
		CreatedAt:    now,
		UpdatedAt:    now,
	}).Exec(ctx); err != nil {
		t.Fatalf("insert first owner: %v", err)
	}
	if _, err := database.NewInsert().Model(&db.User{
		Username:     "owner2",
		PasswordHash: "hash2",
		CreatedAt:    now,
		UpdatedAt:    now,
	}).Exec(ctx); err == nil {
		t.Fatal("expected uk_users_singleton to reject second user row")
	}
}

func TestAuthSlowBodyRequestBlockedAfterSessionRevoke(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("slow-auth-test-key", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}

	srv := server.New(database, nil, "test-auth-slow-body")
	api := srv.Group("/api/v1")
	authSvc := auth.NewService(database)
	targetSvc := target.NewService(database, secretKey, provider.NewAgentHub())
	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// Create owner (session 1) and login a second session (session 2).
	rec1 := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "correct-password-1",
	}, nil, nil)
	c1 := findCookie(rec1.Result().Cookies(), auth.SessionCookieName)

	rec2 := doJSON(srv, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "owner",
		"password": "correct-password-1",
	}, nil, nil)
	c2 := findCookie(rec2.Result().Cookies(), auth.SessionCookieName)

	// Find session 2 ID from session 1.
	listRec := doJSON(srv, http.MethodGet, "/api/v1/auth/sessions", nil, c1, nil)
	var listResp struct {
		Sessions []struct {
			ID        int64 `json:"id"`
			IsCurrent bool  `json:"is_current"`
		} `json:"sessions"`
	}
	decodeJSON(t, listRec, &listResp)
	var session2ID int64
	for _, s := range listResp.Sessions {
		if !s.IsCurrent {
			session2ID = s.ID
		}
	}
	if session2ID == 0 {
		t.Fatal("missing second session ID")
	}

	// Start a slow-body POST /api/v1/targets using session 2 so RequireAuth succeeds before body completes.
	pr, pw := io.Pipe()
	slowReq, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/v1/targets", pr)
	if err != nil {
		t.Fatalf("new slow req: %v", err)
	}
	slowReq.AddCookie(c2)
	slowReq.Header.Set("Content-Type", "application/json")

	statusCh := make(chan int, 1)
	go func() {
		resp, err := http.DefaultClient.Do(slowReq)
		if err != nil {
			statusCh <- -1
			return
		}
		_ = resp.Body.Close()
		statusCh <- resp.StatusCode
	}()

	_, _ = pw.Write([]byte(`{"name":"hijacked-target",`))
	time.Sleep(60 * time.Millisecond)

	// Revoke session 2 while its slow-body request is in flight.
	revokeRec := doJSON(srv, http.MethodDelete, fmt.Sprintf("/api/v1/auth/sessions/%d", session2ID), nil, c1, nil)
	if revokeRec.Code != http.StatusNoContent {
		t.Fatalf("revoke session 2 = %d %s", revokeRec.Code, revokeRec.Body.String())
	}

	// Release the rest of the slow body.
	_, _ = pw.Write([]byte(`"target_type":"docker_compose"}`))
	_ = pw.Close()

	if status := <-statusCh; status != http.StatusUnauthorized {
		t.Fatalf("slow-body request after session revoke = %d, want 401", status)
	}

	// Verify no target was created by the revoked session.
	targetsRec := doJSON(srv, http.MethodGet, "/api/v1/targets", nil, c1, nil)
	var targetsResp struct {
		Targets []target.TargetView `json:"targets"`
	}
	decodeJSON(t, targetsRec, &targetsResp)
	for _, tg := range targetsResp.Targets {
		if tg.Name == "hijacked-target" {
			t.Fatal("revoked slow-body request unexpectedly created target")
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
