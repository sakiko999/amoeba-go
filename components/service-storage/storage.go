// 宿主唯一 SQLite 存储底座：管理 <userData>/storage.db 连接生命周期并实现 platform.SQLStore。

package storage

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"mygo-host/platform"
)

//go:embed component.json
var manifestRaw []byte

// DB 封装单一 storage.db 连接并向各业务子组件暴露 platform.SQLStore。
type DB struct {
	db     *sqlite.DB
	dbPath string
	logf   func(string, ...any)
}

// NewService 打开或创建 storage.db、执行集中迁移并返回 DB 与组件包装。
func NewService(dbPath string, logf func(string, ...any)) (*DB, platform.Service, error) {
	m, err := platform.ParseServiceManifest(manifestRaw)
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(dbPath) == "" {
		return nil, nil, errors.New("storage: 缺少 dbPath")
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, nil, err
	}
	if err := sqlite.Load(); err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := sqlite.Open(ctx, dbPath, sqlite.OpenOptions{BusyTimeout: 5 * time.Second})
	if err != nil {
		return nil, nil, err
	}
	if err := runMigrations(ctx, db); err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	return &DB{db: db, dbPath: dbPath, logf: logf}, &component{m: m}, nil
}

type component struct {
	m platform.ServiceManifest
}

func (c *component) Manifest() platform.ServiceManifest { return c.m }
func (c *component) Activate(platform.Registrar) error { return nil }

func (d *DB) Query(ctx context.Context, sql string, args ...any) (platform.SQLRows, error) {
	if d == nil || d.db == nil {
		return platform.SQLRows{}, nil
	}
	rows, err := d.db.Query(ctx, sql, args...)
	if err != nil {
		return platform.SQLRows{}, err
	}
	return platform.SQLRows{Columns: rows.Columns, Values: rows.Values}, nil
}

func (d *DB) Execute(ctx context.Context, sql string, args ...any) (int64, error) {
	if d == nil || d.db == nil {
		return 0, nil
	}
	res, err := d.db.Execute(ctx, sql, args...)
	return res.Changes, err
}

func (d *DB) Transaction(ctx context.Context, statements []platform.SQLStatement) error {
	if d == nil || d.db == nil || len(statements) == 0 {
		return nil
	}
	stmts := make([]sqlite.Statement, len(statements))
	for i, s := range statements {
		stmts[i] = sqlite.Statement{SQL: s.SQL, Args: s.Args}
	}
	_, err := d.db.Transaction(ctx, stmts)
	return err
}

func (d *DB) KVGet(ctx context.Context, key string) (string, bool, error) {
	if d == nil || d.db == nil {
		return "", false, nil
	}
	rows, err := d.db.Query(ctx, "SELECT value FROM kv WHERE key = ? LIMIT 1", key)
	if err != nil {
		return "", false, err
	}
	if len(rows.Values) == 0 || len(rows.Values[0]) == 0 {
		return "", false, nil
	}
	return platform.SQLString(rows.Values[0][0]), true, nil
}

func (d *DB) KVSet(ctx context.Context, key, value string) error {
	if d == nil || d.db == nil {
		return nil
	}
	_, err := d.db.Execute(
		ctx,
		"INSERT OR REPLACE INTO kv(key, value, updated_at) VALUES(?, ?, ?)",
		key, value, time.Now().UnixMilli(),
	)
	return err
}

func (d *DB) KVDelete(ctx context.Context, key string) error {
	if d == nil || d.db == nil {
		return nil
	}
	_, err := d.db.Execute(ctx, "DELETE FROM kv WHERE key = ?", key)
	return err
}

func (d *DB) SizeBytes() int64 {
	if d == nil {
		return 0
	}
	return fileSize(d.dbPath) + fileSize(d.dbPath+"-wal")
}

func (d *DB) Vacuum(ctx context.Context) error {
	if d == nil || d.db == nil {
		return nil
	}
	if _, err := d.db.Execute(ctx, "PRAGMA incremental_vacuum"); err != nil {
		return err
	}
	_, err := d.db.Execute(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

func (d *DB) Close() error {
	if d == nil || d.db == nil {
		return nil
	}
	return d.db.Close()
}

func fileSize(path string) int64 {
	if path == "" {
		return 0
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}
