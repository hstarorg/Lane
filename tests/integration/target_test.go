package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/hstarorg/lane/internal/feature/target"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/hstarorg/lane/internal/server"
)

func TestTargetsCRUDAndAgentLongPoll(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("target-test-key", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}
	srv := server.New(database, nil, "test-target")
	authSvc := auth.NewService(database)
	hub := provider.NewAgentHub()
	targetSvc := target.NewService(database, secretKey, hub)

	api := srv.Group("/api/v1")
	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)

	// Setup owner and get cookie.
	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "admin",
		"password": "password-123",
	}, nil, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d", rec.Code)
	}
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	// Unauthenticated /targets returns 401.
	if rec := doJSON(srv, http.MethodGet, "/api/v1/targets", nil, nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /targets unauth = %d, want 401", rec.Code)
	}

	// Create external docker_compose target -> returns self-contained Base64URL token.
	rec = doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
		"name":        "hk-vps-01",
		"target_type": "docker_compose",
		"server_url":  "http://192.168.31.252:8080",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /targets = %d %s", rec.Code, rec.Body.String())
	}
	var createResp struct {
		Target target.TargetView `json:"target"`
		Token  string            `json:"token"`
	}
	decodeJSON(t, rec, &createResp)
	if createResp.Target.Status != "waiting" || createResp.Target.IsOnline {
		t.Fatalf("expected waiting target, got %+v", createResp.Target)
	}
	rawToken, err := base64.RawURLEncoding.DecodeString(createResp.Token)
	if err != nil {
		t.Fatalf("decode Base64URL token: %v", err)
	}
	var tokenPayload struct {
		ServerURL string `json:"server_url"`
		Secret    string `json:"secret"`
	}
	if err := json.Unmarshal(rawToken, &tokenPayload); err != nil {
		t.Fatalf("unmarshal token payload: %v", err)
	}
	if tokenPayload.ServerURL != "http://192.168.31.252:8080" || tokenPayload.Secret == "" {
		t.Fatalf("unexpected token payload: %+v", tokenPayload)
	}

	// Duplicate target name rejected with 409.
	rec = doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
		"name":        "hk-vps-01",
		"target_type": "docker_compose",
	}, cookie, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate POST /targets = %d, want 409", rec.Code)
	}

	// Agent poll with valid secret updates agent_info and brings target online.
	rec = doJSON(srv, http.MethodPost, "/api/v1/agent/poll", map[string]any{
		"timeout_ms": 50,
		"agent_info": map[string]string{
			"hostname":        "hk-edge",
			"os":              "linux",
			"arch":            "amd64",
			"agent_version":   "v0.1.0",
			"runtime_version": "Docker 27.4",
			"work_dir":        "/var/lib/lane",
		},
	}, nil, map[string]string{"Authorization": "Bearer " + tokenPayload.Secret})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("agent poll = %d %s, want 204", rec.Code, rec.Body.String())
	}

	// List targets now shows online + metadata.
	rec = doJSON(srv, http.MethodGet, "/api/v1/targets", nil, cookie, nil)
	var listResp struct {
		Targets []target.TargetView `json:"targets"`
	}
	decodeJSON(t, rec, &listResp)
	if len(listResp.Targets) != 1 || listResp.Targets[0].Status != "online" || listResp.Targets[0].AgentInfo.Hostname != "hk-edge" {
		t.Fatalf("unexpected targets after poll: %+v", listResp.Targets)
	}

	// Rename target.
	rec = doJSON(srv, http.MethodPatch, fmt.Sprintf("/api/v1/targets/%d", createResp.Target.ID), map[string]string{
		"name": "hk-edge-01",
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /targets/:id = %d %s", rec.Code, rec.Body.String())
	}

	// Retrieve stored install token anytime without rotating or disconnecting.
	rec = doJSON(srv, http.MethodGet, fmt.Sprintf("/api/v1/targets/%d/token", createResp.Target.ID), nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /targets/:id/token = %d %s", rec.Code, rec.Body.String())
	}
	var fetchedResp struct {
		Target target.TargetView `json:"target"`
		Token  string            `json:"token"`
	}
	decodeJSON(t, rec, &fetchedResp)
	if fetchedResp.Token != createResp.Token {
		t.Fatalf("GET /token returned %q, want original %q", fetchedResp.Token, createResp.Token)
	}

	// Reset token disconnects agent immediately and invalidates old secret.
	rec = doJSON(srv, http.MethodPost, fmt.Sprintf("/api/v1/targets/%d/reset-token", createResp.Target.ID), map[string]string{}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /reset-token = %d %s", rec.Code, rec.Body.String())
	}
	var resetResp struct {
		Target target.TargetView `json:"target"`
		Token  string            `json:"token"`
	}
	decodeJSON(t, rec, &resetResp)
	if resetResp.Token == "" || resetResp.Token == createResp.Token {
		t.Fatalf("reset token should differ from original token")
	}

	// Subsequent GET /token returns the newly rotated token.
	rec = doJSON(srv, http.MethodGet, fmt.Sprintf("/api/v1/targets/%d/token", createResp.Target.ID), nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /token after reset = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &fetchedResp)
	if fetchedResp.Token != resetResp.Token {
		t.Fatalf("GET /token after reset = %q, want %q", fetchedResp.Token, resetResp.Token)
	}
	if hub.IsOnline(createResp.Target.ID) {
		t.Fatalf("expected target disconnected immediately on token reset")
	}
	rec = doJSON(srv, http.MethodPost, "/api/v1/agent/poll", map[string]any{"timeout_ms": 20}, nil, map[string]string{
		"Authorization": "Bearer " + tokenPayload.Secret,
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("old agent secret should return 401, got %d", rec.Code)
	}

	// Delete succeeds when no projects reference the target, and allows reusing the same name.
	rec = doJSON(srv, http.MethodDelete, fmt.Sprintf("/api/v1/targets/%d", createResp.Target.ID), nil, cookie, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /targets/:id = %d %s", rec.Code, rec.Body.String())
	}

	// Verify partial unique index lets deleted name be reused.
	rec = doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
		"name":        "hk-edge-01",
		"target_type": "docker_compose",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("recreating deleted target name = %d %s, want 201", rec.Code, rec.Body.String())
	}
}
