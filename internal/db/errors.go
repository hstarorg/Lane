package db

import (
	"database/sql"
	"errors"

	"github.com/hstarorg/lane/internal/errs"
	"github.com/jackc/pgx/v5/pgconn"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

func WrapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return errs.NotFound("resource not found")
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return errs.Conflict("resource already exists")
		case "23503":
			return errs.BadRequest("referenced resource does not exist")
		}
	}

	var sqErr *sqlite.Error
	if errors.As(err, &sqErr) {
		switch sqErr.Code() {
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
			return errs.Conflict("resource already exists")
		case sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY:
			return errs.BadRequest("referenced resource does not exist")
		}
	}

	return err
}
