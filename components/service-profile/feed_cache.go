// 个人主页与订阅页共享的 L1 Feed 分页缓存助手：统一缓存键为 feed:<channel>:<identity>，
// 仅保存原始远程 URL 与纯数据结构（不写 loopback 代理地址），读出后再按需做前端封装。

package profile

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"mygo-host/platform"
)

// CachedFeedPage 为个人主页与订阅页共用的 L1 分页缓存载荷（始终存原始远程 URL）。
type CachedFeedPage struct {
	Items     []platform.Item `json:"items"`
	HasMore   *bool           `json:"hasMore,omitempty"`
	Cursor    *string         `json:"cursor,omitempty"`
	Total     *int            `json:"total,omitempty"`
	FetchedAt int64           `json:"fetchedAt,omitempty"`
}

var sharedFeedSF platform.Singleflight[CachedFeedPage]

// DoFeedFetch 对相同共享缓存键合并个人主页与订阅页的并发上游抓取。
func DoFeedFetch(key string, fn func() (CachedFeedPage, error)) (CachedFeedPage, error) {
	return sharedFeedSF.Do(key, fn)
}

// FeedCacheKey 生成跨服务共享的 L1 Feed 缓存键：feed:<channel>:<identity>。
func FeedCacheKey(channel, identity string) string {
	ch := strings.TrimSpace(channel)
	id := strings.TrimSpace(identity)
	if ch == "" || id == "" {
		return ""
	}
	return "feed:" + ch + ":" + id
}

// ReadFeedCache 从统一持久化缓存读取指定键的 Feed 首页数据。
func ReadFeedCache(ctx context.Context, store platform.CacheStore, key string) (CachedFeedPage, bool) {
	if store == nil || key == "" {
		return CachedFeedPage{}, false
	}
	entry, ok, err := store.Get(ctx, key)
	if err != nil || !ok {
		return CachedFeedPage{}, false
	}
	var page CachedFeedPage
	if json.Unmarshal(entry.Payload, &page) != nil {
		return CachedFeedPage{}, false
	}
	page.Items = nonNilItems(page.Items)
	if page.FetchedAt == 0 {
		page.FetchedAt = entry.FetchedAt
	}
	return page, true
}

// WriteFeedCache 将原始 Feed 分页数据写入统一持久化缓存。
func WriteFeedCache(
	ctx context.Context,
	store platform.CacheStore,
	key, ns, entityKey string,
	page CachedFeedPage,
	ttl time.Duration,
) {
	if store == nil || key == "" || ttl <= 0 {
		return
	}
	page.Items = nonNilItems(page.Items)
	if page.FetchedAt <= 0 {
		page.FetchedAt = time.Now().UnixMilli()
	}
	raw, err := json.Marshal(page)
	if err != nil {
		return
	}
	_ = store.Set(ctx, platform.CacheEntry{
		Key:       key,
		Scope:     platform.CacheScopeFeed,
		Platform:  ns,
		EntityKey: entityKey,
		Payload:   raw,
		FetchedAt: page.FetchedAt,
		ExpiresAt: page.FetchedAt + ttl.Milliseconds(),
	})
}
