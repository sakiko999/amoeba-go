// storage.db 唯一集中式 Schema 定义与版本化迁移：所有宿主表与索引均在此声明。

package storage

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

type schemaMigration struct {
	version int
	name    string
	sql     string
}

const migrationsTableSQL = `CREATE TABLE IF NOT EXISTS _migrations (
  version INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  applied_at INTEGER NOT NULL
)`

const schemaV1SQL = `CREATE TABLE IF NOT EXISTS kv (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS credentials (
  platform TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS subscriptions (
  key TEXT PRIMARY KEY,
  platform TEXT NOT NULL,
  name TEXT NOT NULL,
  avatar TEXT NOT NULL DEFAULT '',
  room_id TEXT NOT NULL DEFAULT '',
  uid TEXT NOT NULL DEFAULT '',
  url TEXT NOT NULL DEFAULT '',
  summary TEXT NOT NULL DEFAULT '',
  live_title TEXT NOT NULL DEFAULT '',
  live_status TEXT NOT NULL DEFAULT '',
  live_online INTEGER NOT NULL DEFAULT 0,
  live_cover TEXT NOT NULL DEFAULT '',
  is_record INTEGER NOT NULL DEFAULT 0,
  show_time TEXT NOT NULL DEFAULT '',
  added_at INTEGER NOT NULL,
  checked_at INTEGER NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_subscriptions_platform ON subscriptions(platform);
CREATE INDEX IF NOT EXISTS idx_subscriptions_added ON subscriptions(added_at DESC);
CREATE TABLE IF NOT EXISTS cache_entries (
  key TEXT PRIMARY KEY,
  scope TEXT NOT NULL,
  platform TEXT NOT NULL DEFAULT '',
  entity_key TEXT NOT NULL DEFAULT '',
  payload TEXT NOT NULL,
  fetched_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_cache_scope ON cache_entries(scope);
CREATE INDEX IF NOT EXISTS idx_cache_entity ON cache_entries(entity_key);
CREATE INDEX IF NOT EXISTS idx_cache_expires ON cache_entries(expires_at)`

var schemaMigrations = []schemaMigration{
	{version: 1, name: "storage_v1", sql: schemaV1SQL},
}

func runMigrations(ctx context.Context, db *sqlite.DB) error {
	for _, pragma := range []string{
		"PRAGMA journal_mode = WAL",
		"PRAGMA synchronous = NORMAL",
		"PRAGMA auto_vacuum = INCREMENTAL",
		"PRAGMA foreign_keys = ON",
	} {
		if _, err := db.Execute(ctx, pragma); err != nil {
			return err
		}
	}
	if _, err := db.Execute(ctx, migrationsTableSQL); err != nil {
		return err
	}
	for _, mig := range schemaMigrations {
		rows, err := db.Query(ctx, "SELECT 1 FROM _migrations WHERE version = ? LIMIT 1", mig.version)
		if err != nil {
			return err
		}
		if len(rows.Values) > 0 {
			continue
		}
		parts := strings.Split(mig.sql, ";")
		stmts := make([]sqlite.Statement, 0, len(parts)+1)
		for _, p := range parts {
			if q := strings.TrimSpace(p); q != "" {
				stmts = append(stmts, sqlite.Statement{SQL: q})
			}
		}
		stmts = append(stmts, sqlite.Statement{
			SQL:  "INSERT INTO _migrations(version, name, applied_at) VALUES(?, ?, ?)",
			Args: []any{mig.version, mig.name, time.Now().UnixMilli()},
		})
		if _, err := db.Transaction(ctx, stmts); err != nil {
			return err
		}
	}
	return nil
}
