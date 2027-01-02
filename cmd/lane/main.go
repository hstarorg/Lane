package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/hstarorg/lane/internal/feature/project"
	"github.com/hstarorg/lane/internal/feature/registry"
	"github.com/hstarorg/lane/internal/feature/release"
	"github.com/hstarorg/lane/internal/feature/target"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/hstarorg/lane/internal/server"
	"github.com/hstarorg/lane/web"
)

var version = "dev"

type Config struct {
	ShowVersion    bool
	Addr           string
	Env            string
	LogLevel       string
	DB             string
	TrustedProxies string
	Agent          bool
	AgentCheck     bool
	AgentToken     string
	AgentServer    string
	AgentWorkDir   string
	AgentHostname  string
	AgentCACert    string
	AgentInsecure  bool
}

func LoadConfig(args []string) (Config, error) {
	fs := flag.NewFlagSet("lane", flag.ContinueOnError)
	var cfg Config
	fs.BoolVar(&cfg.ShowVersion, "version", false, "Print version and exit")
	fs.StringVar(&cfg.Addr, "addr", envOr("LANE_ADDR", ":8080"), "HTTP listen address")
	fs.StringVar(&cfg.Env, "env", envOr("LANE_ENV", "dev"), "Environment (dev|prod)")
	fs.StringVar(&cfg.LogLevel, "log-level", envOr("LANE_LOG_LEVEL", "info"), "Log level (debug|info|warn|error)")
	fs.StringVar(&cfg.DB, "db", envOr("LANE_DB", "data/lane.db"), "PostgreSQL URL (postgres://...) or SQLite file path")
	fs.StringVar(&cfg.TrustedProxies, "trusted-proxies", os.Getenv("LANE_TRUSTED_PROXIES"), "Trusted reverse proxy CIDRs/IPs (comma-separated, or 'private') for X-Forwarded-For client IP extraction")
	fs.BoolVar(&cfg.Agent, "agent", envBool("LANE_AGENT"), "Run as outbound remote execution agent")
	fs.BoolVar(&cfg.AgentCheck, "check", false, "Run a one-shot connectivity and capability check in -agent mode and exit")
	fs.StringVar(&cfg.AgentToken, "token", os.Getenv("LANE_AGENT_TOKEN"), "Self-contained agent token")
	fs.StringVar(&cfg.AgentServer, "server", os.Getenv("LANE_AGENT_SERVER"), "Optional control plane URL override for -agent")
	fs.StringVar(&cfg.AgentWorkDir, "work-dir", os.Getenv("LANE_AGENT_WORK_DIR"), "Optional project workspace directory for -agent")
	fs.StringVar(&cfg.AgentHostname, "hostname", os.Getenv("LANE_AGENT_HOSTNAME"), "Optional host/node name reported by -agent")
	fs.StringVar(&cfg.AgentCACert, "ca-cert", os.Getenv("LANE_AGENT_CA_CERT"), "Optional PEM CA certificate path for -agent HTTPS verification")
	fs.BoolVar(&cfg.AgentInsecure, "insecure-skip-verify", envBool("LANE_AGENT_INSECURE"), "Skip TLS certificate verification for -agent (self-signed HTTPS)")
	return cfg, fs.Parse(args)
}

func main() {
	cfg, err := LoadConfig(os.Args[1:])
	if err != nil {
		os.Exit(2)
	}

	if cfg.ShowVersion {
		fmt.Printf("lane %s\n", buildVersion())
		return
	}

	opts := &slog.HandlerOptions{Level: parseLogLevel(cfg.LogLevel)}
	var handler slog.Handler = slog.NewTextHandler(os.Stdout, opts)
	if cfg.Env == "prod" {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}
	slog.SetDefault(slog.New(handler))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.Agent {
		agentCfg := provider.AgentConfig{
			Token:              cfg.AgentToken,
			ServerURL:          cfg.AgentServer,
			WorkDir:            cfg.AgentWorkDir,
			Hostname:           cfg.AgentHostname,
			Version:            buildVersion(),
			CACertPath:         cfg.AgentCACert,
			InsecureSkipVerify: cfg.AgentInsecure,
		}
		if cfg.AgentCheck {
			if err := provider.CheckAgent(ctx, agentCfg); err != nil {
				slog.Error("agent check failed", "err", err)
				os.Exit(1)
			}
			return
		}
		if err := provider.RunAgent(ctx, agentCfg); err != nil {
			slog.Error("agent exited", "err", err)
			os.Exit(1)
		}
		return
	}

	envSecretKey := os.Getenv("LANE_SECRET_KEY")
	if isPostgresDSN(cfg.DB) && strings.TrimSpace(envSecretKey) == "" {
		slog.Error("LANE_SECRET_KEY is required when using PostgreSQL (generate one with: openssl rand -hex 32)")
		os.Exit(1)
	}

	database, err := db.Open(ctx, cfg.DB)
	if err != nil {
		slog.Error("open database", "err", err)
		os.Exit(1)
	}
	// Flush SQLite WAL checkpoint after HTTP server finishes draining.
	defer func() { _ = database.Close() }()

	dataDir := dataDirFromDSN(cfg.DB)
	secretKey, err := crypto.LoadOrCreateSecretKey(envSecretKey, filepath.Join(dataDir, ".lane.key"))
	if err != nil {
		slog.Error("load secret key", "err", err)
		os.Exit(1)
	}

	srv := server.New(database, web.DistFS(), buildVersion())
	if err := server.ConfigureTrustedProxies(srv, cfg.TrustedProxies); err != nil {
		slog.Error("invalid trusted proxies configuration", "err", err)
		os.Exit(1)
	}
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	composeExec := provider.NewComposeExecutor(filepath.Join(dataDir, "projects"))
	k8sExec := provider.NewK8sExecutor()
	logStream := release.NewLiveLogStream()
	authSvc.SetSessionKickHook(logStream.KickSession)

	targetSvc := target.NewService(database, secretKey, hub)
	if err := targetSvc.EnsureLocalTargets(ctx); err != nil {
		slog.Warn("probe local targets failed", "err", err)
	}
	projectSvc := project.NewService(database, secretKey, locker, hub, composeExec, k8sExec)
	authSvc.SetSessionKickHook(projectSvc.KickSession)
	registrySvc := registry.NewService(database, secretKey)
	releaseSvc := release.NewService(database, secretKey, locker, hub, composeExec, k8sExec, logStream)
	if err := releaseSvc.RecoverOrphaned(ctx); err != nil {
		slog.Warn("recover orphaned releases failed", "err", err)
	}

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	registry.RegisterRoutes(api, registrySvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)
	release.RegisterRoutes(api, releaseSvc, authSvc)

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

func parseLogLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func isPostgresDSN(dsn string) bool {
	return strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://")
}

func dataDirFromDSN(dsn string) string {
	if isPostgresDSN(dsn) || dsn == ":memory:" {
		return "data"
	}
	clean := strings.TrimPrefix(strings.SplitN(dsn, "?", 2)[0], "file:")
	dir := filepath.Dir(clean)
	if dir == "" || dir == "." {
		return "data"
	}
	return dir
}
