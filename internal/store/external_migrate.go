package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"fmt"
	"github.com/go-sql-driver/mysql"
	"time"

	"github.com/pocketpress/pocketpress/migrations"
)

func migrateExternal(ctx context.Context, db *sql.DB, engine string) ([]string, error) {
	if engine == PostgreSQL {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1051442441, 1961918044)`); err != nil {
			return nil, err
		}
		applied, err := applyExternal(ctx, tx, engine)
		if err != nil {
			return nil, err
		}
		return applied, tx.Commit()
	}

	// MySQL commits DDL implicitly. Its baseline is retryable, and this
	// connection holds the migration lock across all statements.
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	const name = `CONCAT('pocketpress:', LEFT(SHA2(DATABASE(), 256), 48))`
	var locked sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK(`+name+`, 10)`).Scan(&locked); err != nil {
		return nil, err
	}
	if !locked.Valid || locked.Int64 != 1 {
		return nil, fmt.Errorf("could not acquire the MySQL migration lock")
	}
	defer func() {
		release, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(release, `SELECT RELEASE_LOCK(`+name+`)`)
	}()
	return applyExternal(ctx, conn, engine)
}

func applyExternal(ctx context.Context, db DBTX, engine string) ([]string, error) {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version VARCHAR(128) PRIMARY KEY, applied_at VARCHAR(40) NOT NULL
	)`); err != nil {
		return nil, err
	}
	applied, err := appliedVersions(ctx, db)
	if err != nil {
		return nil, err
	}
	all, err := migrations.External(engine)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("no migrations for database driver")
	}
	var newlyApplied []string
	for _, migration := range all {
		if applied[migration.Version] {
			continue
		}
		if err := execExternalMigration(ctx, db, engine, migration); err != nil {
			return nil, fmt.Errorf("apply %s migration %s: %w", engine, migration.Version, err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			migration.Version, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return nil, err
		}
		newlyApplied = append(newlyApplied, migration.Version)
	}
	return newlyApplied, nil
}

func execExternalMigration(ctx context.Context, db DBTX, engine string, migration migrations.Migration) error {
	if engine != MySQL || migration.Version != "0002_editorial_features" {
		_, err := db.ExecContext(ctx, migration.Up)
		return err
	}
	// This migration contains only individual DDL and backfill statements.
	// MySQL commits DDL implicitly, so a retry can encounter existing columns and indexes.
	for stmt := range strings.SplitSeq(migration.Up, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			var sqlErr *mysql.MySQLError
			if errors.As(err, &sqlErr) && (sqlErr.Number == 1060 || sqlErr.Number == 1061) {
				continue
			}
			return err
		}
	}
	return nil
}
