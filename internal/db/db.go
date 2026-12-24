package db

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	_ "modernc.org/sqlite"
)

func Open(ctx context.Context, dsn string) (*bun.DB, error) {
	// shortcut: passes nil migrationsFS while P0 has zero tables, embed migrations/{sqlite,postgres}/*.sql when 00001 lands
	return openDB(ctx, dsn, nil)
}

func openDB(ctx context.Context, dsn string, migrations fs.FS) (*bun.DB, error) {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		return openPostgres(ctx, dsn, migrations)
	}
	return openSQLite(ctx, dsn, migrations)
}

func openSQLite(ctx context.Context, rawDSN string, migrations fs.FS) (*bun.DB, error) {
	if rawDSN != ":memory:" && !strings.Contains(rawDSN, "mode=memory") {
		cleanPath := strings.TrimPrefix(strings.SplitN(rawDSN, "?", 2)[0], "file:")
		if dir := filepath.Dir(cleanPath); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o750); err != nil {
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
	if err := runMigrations(ctx, sqldb, "sqlite3", migrations); err != nil {
		_ = sqldb.Close()
		return nil, err
	}
	return bun.NewDB(sqldb, sqlitedialect.New()), nil
}

func openPostgres(ctx context.Context, dsn string, migrations fs.FS) (*bun.DB, error) {
	sqldb, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := sqldb.PingContext(ctx); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	if err := runMigrations(ctx, sqldb, "postgres", migrations); err != nil {
		_ = sqldb.Close()
		return nil, err
	}
	return bun.NewDB(sqldb, pgdialect.New()), nil
}

func runMigrations(ctx context.Context, sqldb *sql.DB, gooseDialect string, fsys fs.FS) error {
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
