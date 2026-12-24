package db

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/uptrace/bun"
)

func TestOpenSQLitePragmasMigrationsAndTx(t *testing.T) {
	ctx := context.Background()
	migrations := fstest.MapFS{
		"00001_test.sql": &fstest.MapFile{
			Data: []byte(`-- +goose Up
CREATE TABLE items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE
);
-- +goose Down
DROP TABLE items;
`),
		},
	}

	database, err := openDB(ctx, ":memory:", migrations)
	if err != nil {
		t.Fatalf("openDB: %v", err)
	}
	defer func() { _ = database.Close() }()

	var fkEnabled int
	if err := database.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fkEnabled); err != nil {
		t.Fatalf("query foreign_keys pragma: %v", err)
	}
	if fkEnabled != 1 {
		t.Fatalf("expected foreign_keys=1, got %d", fkEnabled)
	}

	errBoom := errors.New("rollback sentinel")
	err = database.RunInTx(ctx, &sql.TxOptions{}, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.ExecContext(ctx, "INSERT INTO items (name) VALUES (?)", "rolled-back"); err != nil {
			return err
		}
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
	if err := database.QueryRowContext(ctx, "SELECT COUNT(*) FROM items").Scan(&count); err != nil {
		t.Fatalf("count items: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 committed row, got %d", count)
	}
}

func TestOpenSQLiteCreatesParentDirWithRestrictedPerms(t *testing.T) {
	ctx := context.Background()
	dbFile := filepath.Join(t.TempDir(), "nested", "lane.db")

	database, err := Open(ctx, dbFile)
	if err != nil {
		t.Fatalf("Open file sqlite: %v", err)
	}
	defer func() { _ = database.Close() }()

	var journalMode string
	if err := database.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("expected journal_mode=wal, got %q", journalMode)
	}

	info, err := os.Stat(filepath.Dir(dbFile))
	if err != nil {
		t.Fatalf("stat parent dir: %v", err)
	}
	if perm := info.Mode().Perm(); perm&0o007 != 0 {
		t.Fatalf("expected non-world-accessible dir perm, got %o", perm)
	}
}
