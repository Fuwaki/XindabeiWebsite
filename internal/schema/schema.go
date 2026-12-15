// Package schema applies immutable, ordered PostgreSQL migrations.
package schema

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var scripts embed.FS

func Apply(ctx context.Context, db *pgxpool.Pool, defaults map[string]bool) error {
	return run(ctx, db, scripts, defaults, false)
}

// Check rehearses the same migration inside a rolled-back transaction.
func Check(ctx context.Context, db *pgxpool.Pool, defaults map[string]bool) error {
	return run(ctx, db, scripts, defaults, true)
}

func run(ctx context.Context, db *pgxpool.Pool, source fs.FS, defaults map[string]bool, check bool) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, `SET LOCAL lock_timeout='5s';
 SELECT pg_advisory_xact_lock(128517103);
 CREATE TABLE IF NOT EXISTS smartcar_migrations(
 version integer PRIMARY KEY, filename text NOT NULL, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now()
 )`); err != nil {
		return err
	}
	names, err := fs.Glob(source, "migrations/*.sql")
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return fmt.Errorf("没有可用的数据库迁移")
	}
	var latest int
	if err = tx.QueryRow(ctx, "SELECT coalesce(max(version),0) FROM smartcar_migrations").Scan(&latest); err != nil {
		return err
	}
	// During a binary rollback a newer DB can have extra, additive migrations.
	for i, name := range names {
		v := i + 1
		if !strings.HasPrefix(name, fmt.Sprintf("migrations/%04d_", v)) {
			return fmt.Errorf("迁移编号不连续 %s", name)
		}
		b, e := fs.ReadFile(source, name)
		if e != nil {
			return e
		}
		sql := strings.ReplaceAll(string(b), "\r\n", "\n")
		sum := fmt.Sprintf("%x", sha256.Sum256([]byte(sql)))
		if v <= latest {
			var matches bool
			e = tx.QueryRow(ctx, "SELECT filename=$2 AND checksum=$3 FROM smartcar_migrations WHERE version=$1", v, name, sum).Scan(&matches)
			if e != nil || !matches {
				return fmt.Errorf("迁移历史缺失或校验失败 %s", name)
			}
			continue
		}
		if _, e = tx.Exec(ctx, sql); e != nil {
			return fmt.Errorf("%s: %w", name, e)
		}
		if _, e = tx.Exec(ctx, "INSERT INTO smartcar_migrations(version,filename,checksum) VALUES($1,$2,$3)", v, name, sum); e != nil {
			return e
		}
	}
	for key, allowed := range defaults {
		if _, err = tx.Exec(ctx, "INSERT INTO permission_defaults(permission,allowed) VALUES ($1,$2) ON CONFLICT DO NOTHING", key, allowed); err != nil {
			return err
		}
	}
	if check {
		return tx.Rollback(ctx)
	}
	return tx.Commit(ctx)
}
