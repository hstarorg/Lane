package integration_test

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/hstarorg/lane/internal/feature/project"
	"github.com/hstarorg/lane/internal/feature/registry"
	"github.com/hstarorg/lane/internal/feature/release"
	"github.com/hstarorg/lane/internal/feature/target"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/hstarorg/lane/internal/server"
)

func findPGliteServer() string {
	if p, err := exec.LookPath("pglite-server"); err == nil {
		return p
	}
	candidate := filepath.Join("..", "e2e", "node_modules", ".bin", "pglite-server")
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		if abs, err := filepath.Abs(candidate); err == nil {
			return abs
		}
		return candidate
	}
	return ""
}

func freeLoopbackPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate loopback port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

// resolvePostgresDSN returns LANE_TEST_PG_DSN when set, otherwise starts an
// ephemeral in-memory pglite-server bound to a random loopback port and tears
// it down cleanly in t.Cleanup.
func resolvePostgresDSN(t *testing.T) string {
	t.Helper()
	if dsn := os.Getenv("LANE_TEST_PG_DSN"); dsn != "" {
		return dsn
	}

	bin := findPGliteServer()
	if bin == "" {
		t.Skip("pglite-server not found and LANE_TEST_PG_DSN not set; run 'pnpm --dir tests/e2e install' or set LANE_TEST_PG_DSN")
	}

	port := freeLoopbackPort(t)
	var logs bytes.Buffer
	cmd := exec.Command(bin,
		"-d", "memory://",
		"-h", "127.0.0.1",
		"-p", fmt.Sprintf("%d", port),
		"-m", "10",
	)
	cmd.Stdout = &logs
	cmd.Stderr = &logs
	// Isolate process group so cleanup kills the entire tree cleanly.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		t.Fatalf("start pglite-server: %v", err)
	}

	waitDone := make(chan error, 1)
	go func() { waitDone <- cmd.Wait() }()

	t.Cleanup(func() {
		if cmd.Process == nil {
			return
		}
		pgid := cmd.Process.Pid
		_ = syscall.Kill(-pgid, syscall.SIGTERM)
		select {
		case <-waitDone:
		case <-time.After(3 * time.Second):
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			<-waitDone
		}
	})

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-waitDone:
			t.Fatalf("pglite-server exited early: %v\n%s", err, logs.String())
		default:
		}
		conn, err := net.DialTimeout("tcp", addr, 150*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return fmt.Sprintf("postgres://postgres:postgres@%s/postgres?sslmode=disable", addr)
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("pglite-server did not listen on %s in time:\n%s", addr, logs.String())
	return ""
}

func TestPostgresSingleOwnerMigrationRetry(t *testing.T) {
	conn, err := sql.Open("pgx", resolvePostgresDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	exec := func(query string) {
		t.Helper()
		if _, err := conn.ExecContext(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	schema := fmt.Sprintf("lane_retry_%d", time.Now().UnixNano())
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	exec("SET search_path TO " + schema)
	exec("CREATE TABLE users (id bigint PRIMARY KEY)")
	exec("INSERT INTO users VALUES (1), (2)")

	const name = "00007_single_owner_guard.sql"
	data, err := os.ReadFile(filepath.Join("..", "..", "internal", "db", "migrations", "postgres", name))
	if err != nil {
		t.Fatal(err)
	}
	migrations := fstest.MapFS{name: {Data: data}}
	for attempt := 1; attempt <= 2; attempt++ {
		if err := db.Migrate(t.Context(), conn, "postgres", migrations); err == nil {
			t.Fatalf("attempt %d accepted duplicate owners", attempt)
		}
	}
	exec("DELETE FROM users WHERE id = 2")
	if err := db.Migrate(t.Context(), conn, "postgres", migrations); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(t.Context(), "INSERT INTO users VALUES (2)"); err == nil {
		t.Fatal("retry did not restore the single-owner guard")
	}
}

// TestPostgresMigrationsAndCoreCRUD verifies PostgreSQL migrations, JSONB columns,
// partial unique indexes (soft-delete name reuse), unique conflict mapping (23505),
// and core HTTP CRUD end-to-end against PGlite (or LANE_TEST_PG_DSN).
func TestPostgresMigrationsAndCoreCRUD(t *testing.T) {
	dsn := resolvePostgresDSN(t)

	ctx := context.Background()
	database, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	// Registered after resolvePostgresDSN's cleanup so DB closes before pglite-server stops.
	t.Cleanup(func() { _ = database.Close() })

	if err := database.PingContext(ctx); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}

	secretKey, err := crypto.LoadOrCreateSecretKey("pg-integration-secret", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}
	srv := server.New(database, nil, "test-pg")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	logStream := release.NewLiveLogStream()
	targetSvc := target.NewService(database, secretKey, hub)
	registrySvc := registry.NewService(database, secretKey)
	projectSvc := project.NewService(database, secretKey, locker, hub, nil, nil)
	releaseSvc := release.NewService(database, secretKey, locker, hub, nil, nil, logStream)

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	registry.RegisterRoutes(api, registrySvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)
	release.RegisterRoutes(api, releaseSvc, authSvc)

	// 1. Health check.
	if rec := doJSON(srv, http.MethodGet, "/readyz", nil, nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("GET /readyz on postgres = %d %s", rec.Code, rec.Body.String())
	}

	// 2. Owner setup + session cookie + active sessions list (TIMESTAMPTZ, BIGINT IDENTITY).
	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "pgadmin",
		"password": "pg-secret-password-1",
	}, nil, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup on postgres = %d %s", rec.Code, rec.Body.String())
	}
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)
	if cookie == nil {
		t.Fatal("missing session cookie on postgres setup")
	}

	if rec := doJSON(srv, http.MethodGet, "/api/v1/auth/sessions", nil, cookie, nil); rec.Code != http.StatusOK {
		t.Fatalf("GET /auth/sessions on postgres = %d %s", rec.Code, rec.Body.String())
	}

	// 3. Targets: create, duplicate 409 (PG 23505), soft-delete, and name reuse (partial unique index).
	rec = doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
		"name":        "pg-edge-01",
		"target_type": "docker_compose",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create target on postgres = %d %s", rec.Code, rec.Body.String())
	}
	var createdTarget struct {
		Target struct {
			ID int64 `json:"id"`
		} `json:"target"`
	}
	decodeJSON(t, rec, &createdTarget)

	rec = doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
		"name":        "pg-edge-01",
		"target_type": "docker_compose",
	}, cookie, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate target on postgres = %d, want 409", rec.Code)
	}

	rec = doJSON(srv, http.MethodDelete, fmt.Sprintf("/api/v1/targets/%d", createdTarget.Target.ID), nil, cookie, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete target on postgres = %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
		"name":        "pg-edge-01",
		"target_type": "docker_compose",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("recreate soft-deleted target name on postgres = %d %s", rec.Code, rec.Body.String())
	}
	var recreatedTarget struct {
		Target struct {
			ID int64 `json:"id"`
		} `json:"target"`
	}
	decodeJSON(t, rec, &recreatedTarget)

	// 4. Registries: create (BOOLEAN is_insecure), duplicate 409, delete.
	rec = doJSON(srv, http.MethodPost, "/api/v1/registries", map[string]any{
		"server":      "registry.pg.local",
		"username":    "robot",
		"password":    "tok-pg-1",
		"is_insecure": true,
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create registry on postgres = %d %s", rec.Code, rec.Body.String())
	}
	var createdReg struct {
		Registry registry.RegistryView `json:"registry"`
	}
	decodeJSON(t, rec, &createdReg)
	if !createdReg.Registry.IsInsecure {
		t.Fatalf("expected is_insecure=true on postgres, got %+v", createdReg.Registry)
	}

	rec = doJSON(srv, http.MethodPost, "/api/v1/registries", map[string]any{
		"server":   "registry.pg.local",
		"username": "robot2",
		"password": "tok-pg-2",
	}, cookie, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate registry on postgres = %d, want 409", rec.Code)
	}

	rec = doJSON(srv, http.MethodDelete, fmt.Sprintf("/api/v1/registries/%d", createdReg.Registry.ID), nil, cookie, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete registry on postgres = %d %s", rec.Code, rec.Body.String())
	}

	// 5. Projects: JSONB env_vars, encrypted secrets round-trip, release list, and delete.
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects", map[string]any{
		"display_name":  "PG JSONB App",
		"target_type":   "kubernetes",
		"k8s_namespace": "pg-ns",
		"manifest_yaml": "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: demo\n",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project on postgres = %d %s", rec.Code, rec.Body.String())
	}
	var createdProj struct {
		Project project.ProjectView `json:"project"`
	}
	decodeJSON(t, rec, &createdProj)

	rec = doJSON(srv, http.MethodPatch, "/api/v1/projects/"+createdProj.Project.Name, map[string]any{
		"env_vars":    map[string]string{"ENV": "pg", "PORT": "8080"},
		"secrets_set": map[string]string{"DB_PASS": "pg-super-secret"},
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch project on postgres = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &createdProj)
	if createdProj.Project.EnvVars["ENV"] != "pg" || createdProj.Project.EnvVars["PORT"] != "8080" {
		t.Fatalf("unexpected JSONB env_vars round-trip: %+v", createdProj.Project.EnvVars)
	}

	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+createdProj.Project.Name+"/secrets", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("reveal secrets on postgres = %d %s", rec.Code, rec.Body.String())
	}
	var revealed struct {
		Secrets map[string]string `json:"secrets"`
	}
	decodeJSON(t, rec, &revealed)
	if revealed.Secrets["DB_PASS"] != "pg-super-secret" {
		t.Fatalf("unexpected revealed secret on postgres: %+v", revealed.Secrets)
	}

	// Verify empty releases list on PG and RecoverOrphaned on PG.
	if rec := doJSON(srv, http.MethodGet, "/api/v1/releases?summary=1", nil, cookie, nil); rec.Code != http.StatusOK {
		t.Fatalf("list releases on postgres = %d %s", rec.Code, rec.Body.String())
	}
	if err := releaseSvc.RecoverOrphaned(ctx); err != nil {
		t.Fatalf("RecoverOrphaned on postgres: %v", err)
	}

	// Verify uk_users_singleton rejects inserting a second user row directly in PostgreSQL.
	if _, err := database.NewInsert().Model(&db.User{
		Username:     "hidden-owner",
		PasswordHash: "hash",
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}).Exec(ctx); err == nil {
		t.Fatal("expected postgres uk_users_singleton to reject second user row")
	}

	// Clean up project and target.
	if rec := doJSON(srv, http.MethodDelete, "/api/v1/projects/"+createdProj.Project.Name, nil, cookie, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete project on postgres = %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(srv, http.MethodDelete, fmt.Sprintf("/api/v1/targets/%d", recreatedTarget.Target.ID), nil, cookie, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete recreated target on postgres = %d %s", rec.Code, rec.Body.String())
	}
}
