// 订阅实体的社交媒体聚合信息流、游标翻页、单条详情补全与统一持久化缓存集成。
// 持久化边界：所有写入 CacheStore 的 Payload 均保留原始远程 URL（不写 loopback 图片代理地址），
// 仅在读出返回给前端页面前统一经 imgProxy 包装。

package subscriptions

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"mygo-host/components/service-profile"
	"mygo-host/platform"
)

const (
	socialCacheTTL         = 3 * time.Minute
	socialFetchConcurrency = 3
	socialPerEntityTimeout = 25 * time.Second
)

// ImageProxy 抽象防盗链图片代理能力，便于跨服务复用与离线单测替换。
type ImageProxy interface {
	WrapURL(raw string) string
	WrapItem(it platform.Item) platform.Item
	WrapItems(items []platform.Item) []platform.Item
}

// AttachImageProxy 为订阅服务注入共享图片代理（不挂为 *Service 导出方法以免干扰 BindAs）。
func AttachImageProxy(s *Service, p ImageProxy) {
	if s != nil {
		s.imgProxy = p
	}
}

type cachedEntitySocial struct {
	Entries   []SocialEntry `json:"entries"`
	HasMore   bool          `json:"hasMore"`
	Cursor    string        `json:"cursor"`
	FetchedAt int64         `json:"fetchedAt"`
}

type socialCache struct {
	mu    sync.Mutex
	items map[string]cachedEntitySocial
}

func newSocialCache() *socialCache {
	return &socialCache{items: map[string]cachedEntitySocial{}}
}

func (c *socialCache) get(key string, nowMs int64) (cachedEntitySocial, bool) {
	if c == nil {
		return cachedEntitySocial{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.items[key]
	if !ok || nowMs-v.FetchedAt > socialCacheTTL.Milliseconds() {
		return cachedEntitySocial{}, false
	}
	return v, true
}

func (c *socialCache) set(key string, val cachedEntitySocial) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.items[key] = val
	c.mu.Unlock()
}

func (c *socialCache) delete(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.items, key)
	c.mu.Unlock()
}

func socialChannelOf(e Entity) (string, platform.SourceInfo, bool) {
	uid := strings.TrimSpace(e.UID)
	if uid == "" {
		return "", nil, false
	}
	switch e.Platform {
	case "bili":
		return "bili:dynamic", platform.SourceInfo{"uid": uid}, true
	case "douyin":
		return "douyin:user_social", platform.SourceInfo{"secUid": uid}, true
	case "weibo":
		return "weibo:user", platform.SourceInfo{"uid": uid}, true
	case "xhs":
		return "xhs:user_notes", platform.SourceInfo{"uid": uid}, true
	default:
		return "", nil, false
	}
}

// SocialFeed 聚合拉取已订阅支持社交平台（微博/小红书/B站）实体的最新动态或笔记。
func (s *Service) SocialFeed(ctx context.Context, p SocialFeedParams) (SocialFeedResult, error) {
	nowMs := s.now()
	targets := filterSocialTargets(s.store.list(), p.EntityKeys)
	if len(targets) == 0 {
		return SocialFeedResult{
			Items:     []SocialEntry{},
			Sources:   []SocialSource{},
			FetchedAt: nowMs,
		}, nil
	}
	perEntity, sources, errs := s.collectSocialEntities(ctx, targets, p.Force, nowMs)
	merged := mergeSocialEntries(targets, perEntity)
	return SocialFeedResult{
		Items:     merged,
		Sources:   sources,
		FetchedAt: nowMs,
		Errors:    errs,
	}, nil
}

// SocialMore 按单个实体与游标加载下一页社交动态并更新缓存。
func (s *Service) SocialMore(ctx context.Context, p SocialMoreParams) (SocialMoreResult, error) {
	key := strings.TrimSpace(p.EntityKey)
	if key == "" {
		return SocialMoreResult{}, errors.New("缺少 entityKey 参数")
	}
	entity, ok := s.store.get(key)
	if !ok {
		return SocialMoreResult{}, errors.New("未找到该订阅实体")
	}
	page, err := s.fetchEntitySocialPage(ctx, entity, strings.TrimSpace(p.Cursor))
	if err != nil {
		return SocialMoreResult{}, err
	}
	rawEntries := rawSocialEntries(entity, page.Items)
	hasMore := derefBool(page.HasMore)
	nextCursor := derefStr(page.Cursor)
	s.appendEntityCache(ctx, entity, rawEntries, hasMore, nextCursor, s.now())
	return SocialMoreResult{
		EntityKey: key,
		Items:     s.wrapSocialEntries(rawEntries),
		HasMore:   hasMore,
		Cursor:    nextCursor,
	}, nil
}

// SocialDetail 补全单条社交动态全文与全量图集（优先命中 L2 持久详情缓存）。
func (s *Service) SocialDetail(ctx context.Context, p SocialDetailParams) (platform.Item, error) {
	detailKey, cacheable := profile.SocialDetailKey(p.Platform, p.Item)
	detailTTL := s.settings.DetailCacheTTL()
	if cacheable && s.cacheStore != nil && detailTTL > 0 {
		if entry, hit, err := s.cacheStore.Get(ctx, detailKey); err == nil && hit {
			var cached platform.Item
			if json.Unmarshal(entry.Payload, &cached) == nil {
				return s.wrapItem(cached), nil
			}
		}
	}
	enriched, err := profile.FetchSocialDetail(ctx, s.gw, p.Platform, p.Item)
	if err == nil && cacheable && s.cacheStore != nil && detailTTL > 0 {
		if raw, mErr := json.Marshal(enriched); mErr == nil {
			nowMs := s.now()
			_ = s.cacheStore.Set(ctx, platform.CacheEntry{
				Key:       detailKey,
				Scope:     platform.CacheScopeDetail,
				Platform:  p.Platform,
				EntityKey: p.Platform + ":" + authorHandleOf(p.Item),
				Payload:   raw,
				FetchedAt: nowMs,
				ExpiresAt: nowMs + detailTTL.Milliseconds(),
			})
		}
	}
	return s.wrapItem(enriched), err
}

func authorHandleOf(it platform.Item) string {
	if it.Author != nil && it.Author.Handle != nil {
		return strings.TrimSpace(*it.Author.Handle)
	}
	return ""
}

func (s *Service) fetchEntitySocialCached(ctx context.Context, e Entity, nowMs int64) (cachedEntitySocial, error) {
	run := func() (profile.CachedFeedPage, error) {
		eCtx, cancel := context.WithTimeout(ctx, socialPerEntityTimeout)
		defer cancel()
		page, err := s.fetchEntitySocialPage(eCtx, e, "")
		if err != nil {
			return profile.CachedFeedPage{}, err
		}
		res := profile.CachedFeedPage{
			Items:     page.Items,
			HasMore:   page.HasMore,
			Cursor:    page.Cursor,
			Total:     page.Total,
			FetchedAt: nowMs,
		}
		if s.cacheStore != nil {
			if ttl := s.settings.FeedCacheTTL(); ttl > 0 {
				if key, ok := socialFeedCacheKey(e); ok && key != "" {
					profile.WriteFeedCache(ctx, s.cacheStore, key, e.Platform, e.Key, res, ttl)
				}
			}
		}
		return res, nil
	}
	if s.cacheStore != nil {
		if feedKey, ok := socialFeedCacheKey(e); ok && feedKey != "" {
			page, err := profile.DoFeedFetch(feedKey, run)
			if err != nil {
				return cachedEntitySocial{}, err
			}
			return cachedEntitySocial{
				Entries:   rawSocialEntries(e, page.Items),
				HasMore:   derefBool(page.HasMore),
				Cursor:    derefStr(page.Cursor),
				FetchedAt: page.FetchedAt,
			}, nil
		}
	}
	return s.socialSF.Do(e.Key, func() (cachedEntitySocial, error) {
		page, err := run()
		if err != nil {
			return cachedEntitySocial{}, err
		}
		val := cachedEntitySocial{
			Entries:   rawSocialEntries(e, page.Items),
			HasMore:   derefBool(page.HasMore),
			Cursor:    derefStr(page.Cursor),
			FetchedAt: page.FetchedAt,
		}
		s.socialCache.set(e.Key, val)
		return val, nil
	})
}

func (s *Service) collectSocialEntities(
	ctx context.Context,
	targets []Entity,
	force bool,
	nowMs int64,
) (map[string][]SocialEntry, []SocialSource, []RefreshError) {
	perEntity := make(map[string][]SocialEntry, len(targets))
	sources := make([]SocialSource, len(targets))
	var errs []RefreshError
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, socialFetchConcurrency)

	for i, entity := range targets {
		if !force {
			if cached, ok := s.readEntitySocialCache(ctx, entity, nowMs); ok {
				wrapped := s.wrapSocialEntries(cached.Entries)
				perEntity[entity.Key] = wrapped
				sources[i] = SocialSource{
					EntityKey: entity.Key,
					Platform:  entity.Platform,
					Name:      entity.Name,
					Avatar:    s.wrapURL(entity.Avatar),
					Count:     len(wrapped),
					HasMore:   cached.HasMore,
					Cursor:    cached.Cursor,
				}
				continue
			}
		}
		wg.Add(1)
		go func(idx int, e Entity) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			res, err := s.fetchEntitySocialCached(ctx, e, nowMs)
			src := SocialSource{
				EntityKey: e.Key,
				Platform:  e.Platform,
				Name:      e.Name,
				Avatar:    s.wrapURL(e.Avatar),
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				src.Error = err.Error()
				sources[idx] = src
				errs = append(errs, RefreshError{Platform: e.Platform, Message: e.Name + ": " + err.Error()})
				return
			}
			wrapped := s.wrapSocialEntries(res.Entries)
			perEntity[e.Key] = wrapped
			src.Count = len(wrapped)
			src.HasMore = res.HasMore
			src.Cursor = res.Cursor
			sources[idx] = src
		}(i, entity)
	}
	wg.Wait()
	return perEntity, sources, errs
}

func socialFeedCacheKey(e Entity) (string, bool) {
	channel, _, ok := socialChannelOf(e)
	if !ok {
		return "", false
	}
	return profile.FeedCacheKey(channel, strings.TrimSpace(e.UID)), true
}

func (s *Service) readEntitySocialCache(ctx context.Context, e Entity, nowMs int64) (cachedEntitySocial, bool) {
	if s.cacheStore != nil {
		if s.settings.FeedCacheTTL() <= 0 {
			return cachedEntitySocial{}, false
		}
		key, ok := socialFeedCacheKey(e)
		if !ok || key == "" {
			return cachedEntitySocial{}, false
		}
		page, hit := profile.ReadFeedCache(ctx, s.cacheStore, key)
		if !hit {
			return cachedEntitySocial{}, false
		}
		return cachedEntitySocial{
			Entries:   rawSocialEntries(e, page.Items),
			HasMore:   derefBool(page.HasMore),
			Cursor:    derefStr(page.Cursor),
			FetchedAt: page.FetchedAt,
		}, true
	}
	return s.socialCache.get(e.Key, nowMs)
}

func (s *Service) writeEntitySocialCache(ctx context.Context, e Entity, val cachedEntitySocial) {
	if s.cacheStore != nil {
		ttl := s.settings.FeedCacheTTL()
		key, ok := socialFeedCacheKey(e)
		if !ok || key == "" || ttl <= 0 {
			return
		}
		items := make([]platform.Item, 0, len(val.Entries))
		for _, entry := range val.Entries {
			items = append(items, entry.Item)
		}
		hasMore := val.HasMore
		var cursor *string
		if val.Cursor != "" {
			c := val.Cursor
			cursor = &c
		}
		profile.WriteFeedCache(ctx, s.cacheStore, key, e.Platform, e.Key, profile.CachedFeedPage{
			Items:     items,
			HasMore:   &hasMore,
			Cursor:    cursor,
			FetchedAt: val.FetchedAt,
		}, ttl)
		return
	}
	s.socialCache.set(e.Key, val)
}

func (s *Service) fetchEntitySocialPage(ctx context.Context, e Entity, cursor string) (platform.FetchPage, error) {
	channel, info, ok := socialChannelOf(e)
	if !ok {
		return platform.FetchPage{}, errors.New("该实体不支持社交媒体动态拉取")
	}
	if s.gw == nil {
		return platform.FetchPage{}, errors.New("subscriptions 未激活(缺网关调用面)")
	}
	reqInfo := platform.SourceInfo{}
	for k, v := range info {
		reqInfo[k] = v
	}
	if e.Platform == "xhs" || e.Platform == "douyin" || e.Platform == "weibo" {
		reqInfo["sessionKey"] = "sub:social:" + e.Key
	}
	payloadMap := map[string]any{"channel": channel, "info": reqInfo}
	if cursor != "" {
		payloadMap["cursor"] = cursor
	}
	payload, err := json.Marshal(payloadMap)
	if err != nil {
		return platform.FetchPage{}, err
	}
	raw, err := s.gw.Call(ctx, e.Platform+".fetch", payload)
	if err != nil {
		return platform.FetchPage{}, err
	}
	switch v := raw.(type) {
	case platform.FetchPage:
		return v, nil
	case platform.FetchResult:
		return platform.FetchPage{Items: v.Items, HasMore: v.HasMore, Cursor: v.Cursor, Total: v.Total}, nil
	default:
		return platform.FetchPage{}, errors.New("返回类型异常")
	}
}

func (s *Service) appendEntityCache(ctx context.Context, e Entity, more []SocialEntry, hasMore bool, cursor string, nowMs int64) {
	cur, ok := s.readEntitySocialCache(ctx, e, nowMs)
	if !ok {
		s.writeEntitySocialCache(ctx, e, cachedEntitySocial{
			Entries:   more,
			HasMore:   hasMore,
			Cursor:    cursor,
			FetchedAt: nowMs,
		})
		return
	}
	seen := make(map[string]bool, len(cur.Entries))
	for _, entry := range cur.Entries {
		seen[entry.Item.ID] = true
	}
	combined := append([]SocialEntry{}, cur.Entries...)
	for _, entry := range more {
		if !seen[entry.Item.ID] {
			seen[entry.Item.ID] = true
			combined = append(combined, entry)
		}
	}
	s.writeEntitySocialCache(ctx, e, cachedEntitySocial{
		Entries:   combined,
		HasMore:   hasMore,
		Cursor:    cursor,
		FetchedAt: nowMs,
	})
}

func rawSocialEntries(e Entity, items []platform.Item) []SocialEntry {
	out := make([]SocialEntry, 0, len(items))
	for _, it := range items {
		out = append(out, SocialEntry{
			EntityKey:    e.Key,
			EntityName:   e.Name,
			EntityAvatar: e.Avatar,
			Platform:     e.Platform,
			Item:         it,
		})
	}
	return out
}

func (s *Service) wrapSocialEntries(entries []SocialEntry) []SocialEntry {
	if s.imgProxy == nil {
		return entries
	}
	out := make([]SocialEntry, len(entries))
	for i, entry := range entries {
		entry.EntityAvatar = s.wrapURL(entry.EntityAvatar)
		entry.Item = s.wrapItem(entry.Item)
		out[i] = entry
	}
	return out
}

func (s *Service) wrapURL(raw string) string {
	if s.imgProxy == nil {
		return raw
	}
	return s.imgProxy.WrapURL(raw)
}

func (s *Service) wrapItem(it platform.Item) platform.Item {
	if s.imgProxy == nil {
		return it
	}
	return s.imgProxy.WrapItem(it)
}

func (s *Service) wrapEntity(e Entity) Entity {
	if s.imgProxy == nil {
		return e
	}
	e.Avatar = s.imgProxy.WrapURL(e.Avatar)
	e.LiveCover = s.imgProxy.WrapURL(e.LiveCover)
	return e
}

func (s *Service) wrapEntities(list []Entity) []Entity {
	if s.imgProxy == nil || len(list) == 0 {
		return list
	}
	out := make([]Entity, len(list))
	for i, e := range list {
		out[i] = s.wrapEntity(e)
	}
	return out
}

func filterSocialTargets(all []Entity, keys []string) []Entity {
	want := make(map[string]bool, len(keys))
	for _, k := range keys {
		if k = strings.TrimSpace(k); k != "" {
			want[k] = true
		}
	}
	var out []Entity
	for _, e := range all {
		if len(want) > 0 && !want[e.Key] {
			continue
		}
		if _, _, ok := socialChannelOf(e); ok {
			out = append(out, e)
		}
	}
	return out
}

// mergeSocialEntries 按发布时间倒序整合动态，并将无时间戳的条目按作者轮询穿插混排。
func mergeSocialEntries(targets []Entity, perEntity map[string][]SocialEntry) []SocialEntry {
	var dated []SocialEntry
	undatedQueues := make([][]SocialEntry, 0, len(targets))
	for _, t := range targets {
		list := perEntity[t.Key]
		var queue []SocialEntry
		for _, entry := range list {
			if entry.Item.PublishedAt != nil && *entry.Item.PublishedAt > 0 {
				dated = append(dated, entry)
			} else {
				queue = append(queue, entry)
			}
		}
		if len(queue) > 0 {
			undatedQueues = append(undatedQueues, queue)
		}
	}
	sort.SliceStable(dated, func(i, j int) bool {
		return *dated[i].Item.PublishedAt > *dated[j].Item.PublishedAt
	})
	var undated []SocialEntry
	for round := 0; ; round++ {
		progressed := false
		for _, q := range undatedQueues {
			if round < len(q) {
				undated = append(undated, q[round])
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	if len(undated) == 0 {
		return nonNilEntries(dated)
	}
	if len(dated) == 0 {
		return undated
	}
	out := make([]SocialEntry, 0, len(dated)+len(undated))
	ui := 0
	for i, d := range dated {
		out = append(out, d)
		if (i+1)%2 == 0 && ui < len(undated) {
			out = append(out, undated[ui])
			ui++
		}
	}
	out = append(out, undated[ui:]...)
	return out
}

func nonNilEntries(in []SocialEntry) []SocialEntry {
	if in == nil {
		return []SocialEntry{}
	}
	return in
}

func derefBool(b *bool) bool {
	return b != nil && *b
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}
