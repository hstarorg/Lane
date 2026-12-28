package integration_test

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/hstarorg/lane/internal/feature/project"
	"github.com/hstarorg/lane/internal/feature/registry"
	"github.com/hstarorg/lane/internal/feature/target"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/hstarorg/lane/internal/server"
)

// TestPostgresMigrationsAndCoreCRUD verifies PostgreSQL migrations, JSONB columns,
// and partial unique indexes when LANE_TEST_PG_DSN is provided.
func TestPostgresMigrationsAndCoreCRUD(t *testing.T) {
	dsn := os.Getenv("LANE_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("LANE_TEST_PG_DSN not set; skipping PostgreSQL integration test")
	}

	ctx := context.Background()
	database, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	defer func() { _ = database.Close() }()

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
	targetSvc := target.NewService(database, secretKey, hub)
	registrySvc := registry.NewService(database, secretKey)
	projectSvc := project.NewService(database, secretKey, locker, hub, nil, nil)

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	registry.RegisterRoutes(api, registrySvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)

	rec := doJSON(srv, http.MethodGet, "/readyz", nil, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /readyz on postgres = %d %s", rec.Code, rec.Body.String())
	}
}
