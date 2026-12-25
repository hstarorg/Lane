package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/hstarorg/lane/internal/feature/target"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/hstarorg/lane/internal/server"
	"github.com/hstarorg/lane/web"
)

var version = "dev"

type Config struct {
	Addr string
	Env  string
	DB   string
}

func LoadConfig(args []string) (Config, error) {
	fs := flag.NewFlagSet("lane", flag.ContinueOnError)
	var cfg Config
	fs.StringVar(&cfg.Addr, "addr", envOr("LANE_ADDR", ":8080"), "HTTP listen address")
	fs.StringVar(&cfg.Env, "env", envOr("LANE_ENV", "dev"), "Environment (dev|prod)")
	fs.StringVar(&cfg.DB, "db", envOr("LANE_DB", "data/lane.db"), "PostgreSQL URL (postgres://...) or SQLite file path")
	return cfg, fs.Parse(args)
}

func main() {
	cfg, err := LoadConfig(os.Args[1:])
	if err != nil {
		os.Exit(2)
	}

	var handler slog.Handler = slog.NewTextHandler(os.Stdout, nil)
	if cfg.Env == "prod" {
		handler = slog.NewJSONHandler(os.Stdout, nil)
	}
	slog.SetDefault(slog.New(handler))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	database, err := db.Open(ctx, cfg.DB)
	if err != nil {
		slog.Error("open database", "err", err)
		os.Exit(1)
	}
	// Flush SQLite WAL checkpoint after HTTP server finishes draining.
	defer func() { _ = database.Close() }()

	srv := server.New(database, web.DistFS(), buildVersion())
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	hub := provider.NewAgentHub()
	targetSvc := target.NewService(database, hub)
	if err := targetSvc.EnsureLocalTargets(ctx); err != nil {
		slog.Warn("probe local targets failed", "err", err)
	}

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)

	if err := server.Start(ctx, srv, cfg.Addr); err != nil {
		slog.Error("server exited", "err", err)
		os.Exit(1)
	}
}

func buildVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return "dev-" + s.Value[:7]
			}
		}
	}
	return version
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
