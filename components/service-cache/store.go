// SQLite 持久化缓存业务层：基于共享 platform.SQLStore 操作 storage.db 中的 cache_entries 表。

package cache

import (
	"context"
	_ "embed"
	"errors"
	"strings"
	"time"

	"mygo-host/platform"
)

//go:embed component.json
var manifestRaw []byte

// Store 操作 storage.db 中的 cache_entries 表，同时实现 platform.CacheStore 与设置页 CacheController。
type Store struct {
	db   platform.SQLStore
	logf func(string, ...any)
	now  func() int64
}

// NewService 基于统一 SQLStore 创建缓存服务及组件包装。
func NewService(db platform.SQLStore, logf func(string, ...any)) (*Store, platform.Service, error) {
	m, err := platform.ParseServiceManifest(manifestRaw)
	if err != nil {
		return nil, nil, err
	}
	if db == nil {
		return nil, nil, errors.New("cache: 缺少 platform.SQLStore")
	}
	st := &Store{
		db:   db,
		logf: logf,
		now:  func() int64 { return time.Now().UnixMilli() },
	}
	return st, &component{m: m}, nil
}

type component struct {
	m platform.ServiceManifest
}

func (c *component) Manifest() platform.ServiceManifest { return c.m }
func (c *component) Activate(platform.Registrar) error { return nil }

// Get 读取有效缓存条目（过期条目自动视为未命中）。
func (s *Store) Get(ctx context.Context, key string) (platform.CacheEntry, bool, error) {
	if s == nil || s.db == nil {
		return platform.CacheEntry{}, false, nil
	}
	nowMs := s.now()
	rows, err := s.db.Query(
		ctx,
		`SELECT key, scope, platform, entity_key, payload, fetched_at, expires_at
		 FROM cache_entries
		 WHERE key = ? AND (expires_at <= 0 OR expires_at > ?)
		 LIMIT 1`,
		key, nowMs,
	)
	if err != nil {
		return platform.CacheEntry{}, false, err
	}
	if len(rows.Values) == 0 || len(rows.Values[0]) < 7 {
		return platform.CacheEntry{}, false, nil
	}
	row := rows.Values[0]
	return platform.CacheEntry{
		Key:       platform.SQLString(row[0]),
		Scope:     platform.SQLString(row[1]),
		Platform:  platform.SQLString(row[2]),
		EntityKey: platform.SQLString(row[3]),
		Payload:   []byte(platform.SQLString(row[4])),
		FetchedAt: platform.SQLInt64(row[5]),
		ExpiresAt: platform.SQLInt64(row[6]),
	}, true, nil
}

// Set 写入或覆盖单条缓存记录。
func (s *Store) Set(ctx context.Context, entry platform.CacheEntry) error {
	if s == nil || s.db == nil {
		return nil
	}
	fetchedAt := entry.FetchedAt
	if fetchedAt <= 0 {
		fetchedAt = s.now()
	}
	_, err := s.db.Execute(
		ctx,
		`INSERT OR REPLACE INTO cache_entries(key, scope, platform, entity_key, payload, fetched_at, expires_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?)`,
		entry.Key, entry.Scope, entry.Platform, entry.EntityKey, string(entry.Payload), fetchedAt, entry.ExpiresAt,
	)
	return err
}

// Delete 删除指定 Key 的缓存。
func (s *Store) Delete(ctx context.Context, key string) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.Execute(ctx, "DELETE FROM cache_entries WHERE key = ?", key)
	return err
}

// DeleteByEntity 按订阅实体 Key 删除关联的全部列表与详情缓存。
func (s *Store) DeleteByEntity(ctx context.Context, entityKey string) (int, error) {
	if s == nil || s.db == nil || strings.TrimSpace(entityKey) == "" {
		return 0, nil
	}
	n, err := s.db.Execute(ctx, "DELETE FROM cache_entries WHERE entity_key = ?", entityKey)
	return int(n), err
}

// DeleteByScope 按缓存层（feed / detail / kv）清空缓存。
func (s *Store) DeleteByScope(ctx context.Context, scope string) (int, error) {
	if s == nil || s.db == nil || strings.TrimSpace(scope) == "" {
		return 0, nil
	}
	n, err := s.db.Execute(ctx, "DELETE FROM cache_entries WHERE scope = ?", scope)
	return int(n), err
}

// PruneExpired 删除所有已过期的缓存行并触发增量页回收。
func (s *Store) PruneExpired(ctx context.Context) (int, error) {
	if s == nil || s.db == nil {
		return 0, nil
	}
	n, err := s.db.Execute(ctx, "DELETE FROM cache_entries WHERE expires_at > 0 AND expires_at <= ?", s.now())
	if err != nil {
		return 0, err
	}
	if n > 0 {
		_, _ = s.db.Execute(ctx, "PRAGMA incremental_vacuum(64)")
	}
	return int(n), nil
}

// Clear 仅清空 cache_entries 表并回收空闲页，不影响同一 storage.db 的订阅、凭据与配置。
func (s *Store) Clear(ctx context.Context) (int, error) {
	if s == nil || s.db == nil {
		return 0, nil
	}
	n, err := s.db.Execute(ctx, "DELETE FROM cache_entries")
	if err != nil {
		return 0, err
	}
	_ = s.db.Vacuum(ctx)
	return int(n), nil
}

// Stats 统计各层级有效缓存条数及缓存表净负载字节数。
func (s *Store) Stats(ctx context.Context) (platform.CacheStats, error) {
	var stats platform.CacheStats
	if s == nil || s.db == nil {
		return stats, nil
	}
	nowMs := s.now()
	rows, err := s.db.Query(
		ctx,
		`SELECT scope, COUNT(*), COALESCE(SUM(LENGTH(CAST(payload AS BLOB))), 0)
		 FROM cache_entries
		 WHERE expires_at <= 0 OR expires_at > ?
		 GROUP BY scope`,
		nowMs,
	)
	if err != nil {
		return stats, err
	}
	for _, row := range rows.Values {
		if len(row) < 3 {
			continue
		}
		cnt := int(platform.SQLInt64(row[1]))
		stats.TotalEntries += cnt
		stats.SizeBytes += platform.SQLInt64(row[2])
		switch platform.SQLString(row[0]) {
		case platform.CacheScopeFeed:
			stats.FeedEntries += cnt
		case platform.CacheScopeDetail:
			stats.DetailEntries += cnt
		case platform.CacheScopeKV:
			stats.KVEntries += cnt
		}
	}
	return stats, nil
}
