// 宿主统一持久化缓存契约与并发穿透合并（Singleflight），由 service-cache 实现、各服务按需注入。

package platform

import (
	"context"
	"sync"
)

const (
	CacheScopeFeed   = "feed"
	CacheScopeDetail = "detail"
	CacheScopeKV     = "kv"
)

// CacheEntry 表示缓存中存储的一条记录（Payload 必须存未包装 loopback 代理的原始 JSON）。
type CacheEntry struct {
	Key       string `json:"key"`
	Scope     string `json:"scope"`
	Platform  string `json:"platform,omitempty"`
	EntityKey string `json:"entityKey,omitempty"`
	Payload   []byte `json:"payload"`
	FetchedAt int64  `json:"fetchedAt"`
	ExpiresAt int64  `json:"expiresAt"` // <= 0 表示永不过期
}

// CacheStats 记录当前有效缓存条数分布与磁盘占用估算。
type CacheStats struct {
	TotalEntries  int   `json:"totalEntries"`
	FeedEntries   int   `json:"feedEntries"`
	DetailEntries int   `json:"detailEntries"`
	KVEntries     int   `json:"kvEntries"`
	SizeBytes     int64 `json:"sizeBytes"`
}

// CacheStore 是宿主统一的持久化缓存读写边界。
type CacheStore interface {
	Get(ctx context.Context, key string) (CacheEntry, bool, error)
	Set(ctx context.Context, entry CacheEntry) error
	Delete(ctx context.Context, key string) error
	DeleteByEntity(ctx context.Context, entityKey string) (int, error)
	DeleteByScope(ctx context.Context, scope string) (int, error)
	PruneExpired(ctx context.Context) (int, error)
	Clear(ctx context.Context) (int, error)
	Stats(ctx context.Context) (CacheStats, error)
}

type sfCall[T any] struct {
	done chan struct{}
	val  T
	err  error
}

// Singleflight 将同一 key 的并发请求合并为一次执行，避免缓存失效瞬间击穿上游。
type Singleflight[T any] struct {
	mu    sync.Mutex
	calls map[string]*sfCall[T]
}

// Do 并发安全地合并相同 key 的执行。
func (g *Singleflight[T]) Do(key string, fn func() (T, error)) (T, error) {
	if g == nil {
		return fn()
	}
	g.mu.Lock()
	if g.calls == nil {
		g.calls = map[string]*sfCall[T]{}
	}
	if c, ok := g.calls[key]; ok {
		g.mu.Unlock()
		<-c.done
		return c.val, c.err
	}
	c := &sfCall[T]{done: make(chan struct{})}
	g.calls[key] = c
	g.mu.Unlock()

	defer func() {
		close(c.done)
		g.mu.Lock()
		delete(g.calls, key)
		g.mu.Unlock()
	}()

	c.val, c.err = fn()
	return c.val, c.err
}
