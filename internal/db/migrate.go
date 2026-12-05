// Package db holds the Postgres pool and the migrator.
//
// The migrator is compatible with drizzle-orm's: it reads drizzle/meta/_journal.json,
// hashes each SQL file with sha256, and records it in drizzle.__drizzle_migrations
// (hash, created_at = the journal "when"). An entry runs only when its "when"
// is newer than the last recorded one, so a database migrated by the old app
// is picked up as is.
package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type journal struct {
	Entries []struct {
		When int64  `json:"when"`
		Tag  string `json:"tag"`
	} `json:"entries"`
}

// Migrate applies new migrations from dir (the drizzle folder) in one transaction.
func Migrate(ctx context.Context, pool *pgxpool.Pool, dir string, log func(string)) error {
	raw, err := os.ReadFile(filepath.Join(dir, "meta", "_journal.json"))
	if err != nil {
		return fmt.Errorf("read journal: %w", err)
	}
	var j journal
	if err := json.Unmarshal(raw, &j); err != nil {
		return fmt.Errorf("parse journal: %w", err)
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, q := range []string{
			`create schema if not exists drizzle`,
			`create table if not exists drizzle.__drizzle_migrations (id serial primary key, hash text not null, created_at bigint)`,
		} {
			if _, err := tx.Exec(ctx, q); err != nil {
				return err
			}
		}
		var last int64
		if err := tx.QueryRow(ctx, `select coalesce(max(created_at), 0) from drizzle.__drizzle_migrations`).Scan(&last); err != nil {
			return err
		}
		ran := 0
		for _, e := range j.Entries {
			if e.When <= last {
				continue
			}
			body, err := os.ReadFile(filepath.Join(dir, e.Tag+".sql"))
			if err != nil {
				return err
			}
			for _, stmt := range strings.Split(string(body), "--> statement-breakpoint") {
				if strings.TrimSpace(stmt) == "" {
					continue
				}
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return fmt.Errorf("%s: %w", e.Tag, err)
				}
			}
			sum := sha256.Sum256(body)
			if _, err := tx.Exec(ctx, `insert into drizzle.__drizzle_migrations (hash, created_at) values ($1, $2)`, hex.EncodeToString(sum[:]), e.When); err != nil {
				return err
			}
			log("applied " + e.Tag)
			ran++
		}
		if ran == 0 {
			log("database is up to date")
		}
		return nil
	})
}
