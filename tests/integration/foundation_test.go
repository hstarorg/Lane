package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/server"
	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"
)

func TestServerRoutesAndSPABoundaries(t *testing.T) {
	database, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	uiFS := fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<!doctype html><title>Lane</title>")},
		"favicon.svg":   &fstest.MapFile{Data: []byte("<svg></svg>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log('lane');")},
	}

	srv := server.New(database, uiFS, "test-v1")

	t.Run("system endpoints", func(t *testing.T) {
		for _, p := range []string{"/healthz", "/readyz"} {
			rec := doReq(srv, http.MethodGet, p)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s status = %d, want 200", p, rec.Code)
			}
		}

		rec := doReq(srv, http.MethodGet, "/api/v1/info")
		if rec.Code != http.StatusOK {
			t.Fatalf("/api/v1/info status = %d, want 200", rec.Code)
		}
		var info map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
			t.Fatalf("unmarshal info: %v", err)
		}
		if info["name"] != "lane" || info["version"] != "test-v1" {
			t.Fatalf("unexpected info payload: %+v", info)
		}
	})

	t.Run("unknown API returns JSON 404 for GET and empty 404 for HEAD", func(t *testing.T) {
		rec := doReq(srv, http.MethodGet, "/api/v1/unknown")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET /api/v1/unknown status = %d, want 404", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Fatalf("expected JSON 404 content-type, got %q", ct)
		}

		headRec := doReq(srv, http.MethodHead, "/api/v1/unknown")
		if headRec.Code != http.StatusNotFound {
			t.Fatalf("HEAD /api/v1/unknown status = %d, want 404", headRec.Code)
		}
		if headRec.Body.Len() != 0 {
			t.Fatalf("HEAD /api/v1/unknown expected empty body, got %q", headRec.Body.String())
		}
	})

	t.Run("hashed assets return immutable cache and missing assets return 404", func(t *testing.T) {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := doReq(srv, method, "/assets/app.js")
			if rec.Code != http.StatusOK {
				t.Fatalf("%s /assets/app.js status = %d, want 200", method, rec.Code)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
				t.Fatalf("%s /assets/app.js Cache-Control = %q", method, cc)
			}
		}

		missing := doReq(srv, http.MethodGet, "/assets/missing.js")
		if missing.Code != http.StatusNotFound {
			t.Fatalf("GET /assets/missing.js status = %d, want 404", missing.Code)
		}
		if strings.Contains(missing.Header().Get("Cache-Control"), "immutable") {
			t.Fatalf("missing asset must not have immutable cache header")
		}
		if strings.Contains(missing.Body.String(), "<title>Lane</title>") {
			t.Fatalf("missing asset must not fall back to index.html")
		}
	})

	t.Run("root, index.html, and client routes serve SPA index without 301 redirect", func(t *testing.T) {
		for _, p := range []string{"/", "/index.html", "/environments", "/apps/demo"} {
			rec := doReq(srv, http.MethodGet, p)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want 200", p, rec.Code)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
				t.Fatalf("GET %s Cache-Control = %q, want no-cache", p, cc)
			}
			if !strings.Contains(rec.Body.String(), "<title>Lane</title>") {
				t.Fatalf("GET %s body = %q, want index.html", p, rec.Body.String())
			}
		}

		headRoot := doReq(srv, http.MethodHead, "/")
		if headRoot.Code != http.StatusOK {
			t.Fatalf("HEAD / status = %d, want 200", headRoot.Code)
		}
		if headRoot.Body.Len() != 0 {
			t.Fatalf("HEAD / expected empty body, got %q", headRoot.Body.String())
		}
	})

	t.Run("security headers and same-origin CSRF guard", func(t *testing.T) {
		for _, p := range []string{"/healthz", "/api/v1/info", "/"} {
			rec := doReq(srv, http.MethodGet, p)
			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Fatalf("%s X-Content-Type-Options = %q, want nosniff", p, got)
			}
			if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
				t.Fatalf("%s X-Frame-Options = %q, want DENY", p, got)
			}
			if got := rec.Header().Get("Referrer-Policy"); got != "same-origin" {
				t.Fatalf("%s Referrer-Policy = %q, want same-origin", p, got)
			}
		}

		// Register a dummy mutating route and an agent route to exercise CSRF middleware.
		srv.POST("/api/v1/csrf-probe", func(c *echo.Context) error {
			return c.NoContent(http.StatusNoContent)
		})
		srv.POST("/api/v1/agent/csrf-probe", func(c *echo.Context) error {
			return c.NoContent(http.StatusNoContent)
		})

		doPost := func(path string, headers map[string]string) *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodPost, "http://lane.local"+path, nil)
			for k, v := range headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)
			return rec
		}

		if rec := doPost("/api/v1/csrf-probe", map[string]string{"Sec-Fetch-Site": "cross-site"}); rec.Code != http.StatusForbidden {
			t.Fatalf("cross-site Sec-Fetch-Site = %d, want 403", rec.Code)
		}
		if rec := doPost("/api/v1/csrf-probe", map[string]string{"Origin": "https://evil.example"}); rec.Code != http.StatusForbidden {
			t.Fatalf("cross-origin Origin = %d, want 403", rec.Code)
		}
		if rec := doPost("/api/v1/csrf-probe", map[string]string{"Origin": "http://lane.local", "Sec-Fetch-Site": "same-origin"}); rec.Code != http.StatusNoContent {
			t.Fatalf("same-origin POST = %d, want 204", rec.Code)
		}
		if rec := doPost("/api/v1/csrf-probe", nil); rec.Code != http.StatusNoContent {
			t.Fatalf("non-browser POST without Origin/Sec-Fetch-Site = %d, want 204", rec.Code)
		}
		if rec := doPost("/api/v1/agent/csrf-probe", map[string]string{"Origin": "https://other.example", "Sec-Fetch-Site": "cross-site"}); rec.Code != http.StatusNoContent {
			t.Fatalf("agent endpoint must bypass browser CSRF guard, got %d", rec.Code)
		}
	})
}

func TestServerDevModeAndSQLitePersistence(t *testing.T) {
	ctx := context.Background()
	dbFile := filepath.Join(t.TempDir(), "nested", "lane.db")

	database, err := db.Open(ctx, dbFile)
	if err != nil {
		t.Fatalf("open sqlite file: %v", err)
	}
	defer func() { _ = database.Close() }()

	var fkEnabled int
	if err := database.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fkEnabled); err != nil || fkEnabled != 1 {
		t.Fatalf("expected foreign_keys=1, got %d (err=%v)", fkEnabled, err)
	}
	var journalMode string
	if err := database.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil || journalMode != "wal" {
		t.Fatalf("expected journal_mode=wal, got %q (err=%v)", journalMode, err)
	}
	info, err := os.Stat(filepath.Dir(dbFile))
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("expected 0700 dir perms, got %v (err=%v)", info, err)
	}
	fileInfo, err := os.Stat(dbFile)
	if err != nil || fileInfo.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 sqlite file perms, got %v (err=%v)", fileInfo, err)
	}

	migrations := fstest.MapFS{
		"99999_test.sql": &fstest.MapFile{
			Data: []byte("-- +goose Up\nCREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT NOT NULL);\n-- +goose Down\nDROP TABLE items;\n"),
		},
	}
	if err := db.Migrate(ctx, database.DB, "sqlite3", migrations); err != nil {
		t.Fatalf("goose migrate: %v", err)
	}
	errBoom := errors.New("rollback sentinel")
	err = database.RunInTx(ctx, &sql.TxOptions{}, func(ctx context.Context, tx bun.Tx) error {
		_, _ = tx.ExecContext(ctx, "INSERT INTO items (name) VALUES (?)", "rolled-back")
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("expected rollback sentinel, got %v", err)
	}
	if err := database.RunInTx(ctx, &sql.TxOptions{}, func(ctx context.Context, tx bun.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO items (name) VALUES (?)", "committed")
		return err
	}); err != nil {
		t.Fatalf("commit tx: %v", err)
	}
	var count int
	if err := database.QueryRowContext(ctx, "SELECT COUNT(*) FROM items").Scan(&count); err != nil || count != 1 {
		t.Fatalf("expected 1 row after rollback+commit, got %d (err=%v)", count, err)
	}

	srv := server.New(database, nil, "dev")
	rec := doReq(srv, http.MethodGet, "/")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "5173") {
		t.Fatalf("GET / in dev mode = %d %s", rec.Code, rec.Body.String())
	}
	headRec := doReq(srv, http.MethodHead, "/")
	if headRec.Code != http.StatusOK || headRec.Body.Len() != 0 {
		t.Fatalf("HEAD / in dev mode = %d %q", headRec.Code, headRec.Body.String())
	}
}

func doReq(h http.Handler, method, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
