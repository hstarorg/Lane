package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hstarorg/lane/internal/db"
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

	srv := New(database, uiFS, "test-v1")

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
}

func TestServerDevModeNilUIFS(t *testing.T) {
	database, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	srv := New(database, nil, "dev")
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
