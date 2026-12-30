package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	_ "modernc.org/sqlite"
)

//go:embed migrations/sqlite/*.sql
var sqliteMigrationsFS embed.FS

//go:embed migrations/postgres/*.sql
var postgresMigrationsFS embed.FS

func Open(ctx context.Context, dsn string) (*bun.DB, error) {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		sub, err := fs.Sub(postgresMigrationsFS, "migrations/postgres")
		if err != nil {
			return nil, fmt.Errorf("sub postgres migrations: %w", err)
		}
		return openPostgres(ctx, dsn, sub)
	}
	sub, err := fs.Sub(sqliteMigrationsFS, "migrations/sqlite")
	if err != nil {
		return nil, fmt.Errorf("sub sqlite migrations: %w", err)
	}
	return openSQLite(ctx, dsn, sub)
}

func openSQLite(ctx context.Context, rawDSN string, migrations fs.FS) (*bun.DB, error) {
	var cleanPath string
	if rawDSN != ":memory:" && !strings.Contains(rawDSN, "mode=memory") {
		cleanPath = strings.TrimPrefix(strings.SplitN(rawDSN, "?", 2)[0], "file:")
		if dir := filepath.Dir(cleanPath); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return nil, fmt.Errorf("create sqlite dir: %w", err)
			}
		}
	}

	sep := "?"
	if strings.Contains(rawDSN, "?") {
		sep = "&"
	}
	dsn := rawDSN + sep + "_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"

	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// shortcut: single SQLite conn serializes concurrent reads with writes, split read/write pools when read latency blocks under load
	sqldb.SetMaxOpenConns(1)

	if err := sqldb.PingContext(ctx); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if err := Migrate(ctx, sqldb, "sqlite3", migrations); err != nil {
		_ = sqldb.Close()
		return nil, err
	}
	if cleanPath != "" {
		_ = os.Chmod(cleanPath, 0o600)
		_ = os.Chmod(cleanPath+"-wal", 0o600)
		_ = os.Chmod(cleanPath+"-shm", 0o600)
	}
	return bun.NewDB(sqldb, sqlitedialect.New()), nil
}

func openPostgres(ctx context.Context, dsn string, migrations fs.FS) (*bun.DB, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse postgres config: %w", err)
	}
	if cfg.RuntimeParams == nil {
		cfg.RuntimeParams = make(map[string]string)
	}
	if _, ok := cfg.RuntimeParams["statement_timeout"]; !ok {
		cfg.RuntimeParams["statement_timeout"] = "15000" // 15s default slow-query guard
	}
	sqldb := stdlib.OpenDB(*cfg)
	sqldb.SetMaxOpenConns(20)
	sqldb.SetMaxIdleConns(5)
	sqldb.SetConnMaxLifetime(30 * time.Minute)
	if err := sqldb.PingContext(ctx); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	if err := Migrate(ctx, sqldb, "postgres", migrations); err != nil {
		_ = sqldb.Close()
		return nil, err
	}
	return bun.NewDB(sqldb, pgdialect.New()), nil
}

func Migrate(ctx context.Context, sqldb *sql.DB, gooseDialect string, fsys fs.FS) error {
	if fsys == nil {
		return nil
	}
	matches, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return fmt.Errorf("glob migrations (%s): %w", gooseDialect, err)
	}
	if len(matches) == 0 {
		return nil
	}
	provider, err := goose.NewProvider(goose.Dialect(gooseDialect), sqldb, fsys)
	if err != nil {
		return fmt.Errorf("init goose provider (%s): %w", gooseDialect, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("run %s migrations: %w", gooseDialect, err)
	}
	return nil
}
