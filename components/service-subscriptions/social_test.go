package subscriptions

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"mygo-host/components/service-profile"
	"mygo-host/platform"
)

type fakeImgProxy struct{}

func (fakeImgProxy) WrapURL(raw string) string {
	if raw == "" {
		return ""
	}
	return "http://127.0.0.1:9999/i/" + strings.TrimPrefix(raw, "https://")
}

func (f fakeImgProxy) WrapItem(it platform.Item) platform.Item {
	if it.Thumbnail != nil {
		it.Thumbnail = platform.Str(f.WrapURL(*it.Thumbnail))
	}
	for i := range it.Images {
		it.Images[i].URL = f.WrapURL(it.Images[i].URL)
	}
	return it
}

func (f fakeImgProxy) WrapItems(items []platform.Item) []platform.Item {
	out := make([]platform.Item, len(items))
	for i, it := range items {
		out[i] = f.WrapItem(it)
	}
	return out
}

func TestSocialFeedAggregateMergeCacheAndErrorIsolation(t *testing.T) {
	svc, comp, err := NewService(nil, &fakeOpener{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	AttachImageProxy(svc, fakeImgProxy{})
	nowMs := int64(5_000_000)
	svc.now = func() int64 { return nowMs }

	calls := map[string]int{}
	gw := &fakeGateway{handler: func(op, channel string, info platform.SourceInfo) (any, error) {
		calls[op+":"+channel]++
		switch channel {
		case "weibo:user":
			return platform.FetchPage{
				Items: []platform.Item{
					{ID: "wb-1", Kind: platform.KindSocial, Title: "微博旧", PublishedAt: platform.Int64(1000), Thumbnail: platform.Str("https://wx1.sinaimg.cn/1.jpg")},
					{ID: "wb-2", Kind: platform.KindSocial, Title: "微博新", PublishedAt: platform.Int64(3000)},
				},
				HasMore: platform.Bool(true),
				Cursor:  platform.Str("p2"),
			}, nil
		case "xhs:user_notes":
			return platform.FetchPage{
				Items: []platform.Item{
					{ID: "xhs-1", Kind: platform.KindSocial, Title: "小红书笔记1"},
				},
				HasMore: platform.Bool(false),
			}, nil
		case "bili:dynamic":
			return nil, errors.New("bili wind error")
		default:
			return platform.FetchPage{}, nil
		}
	}}
	if err := comp.Activate(gw); err != nil {
		t.Fatal(err)
	}

	_, _ = svc.SubscribeManual(context.Background(), ManualParams{Platform: "weibo", Input: "1001", Name: "微博博主"})
	_, _ = svc.SubscribeManual(context.Background(), ManualParams{Platform: "xhs", Input: "0123456789abcdef01234567", Name: "小红书作者"})
	_, _ = svc.SubscribeManual(context.Background(), ManualParams{Platform: "bili", Input: "https://space.bilibili.com/999", Name: "B站UP"})
	// 不支持社交的直播平台应被自动跳过
	_, _ = svc.SubscribeManual(context.Background(), ManualParams{Platform: "douyu", Input: "12345", Name: "斗鱼主播"})

	// 重置初始化 SubscribeManual 可能触发的计数
	calls = map[string]int{}

	res, err := svc.SocialFeed(context.Background(), SocialFeedParams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sources) != 3 {
		t.Fatalf("sources = %d, want 3", len(res.Sources))
	}
	if len(res.Errors) != 1 || res.Errors[0].Platform != "bili" {
		t.Fatalf("errors = %+v, want 1 bili error", res.Errors)
	}
	if len(res.Items) != 3 {
		t.Fatalf("items = %d, want 3", len(res.Items))
	}
	// wb-2(3000), wb-1(1000) 后按每 2 条插 1 条无时间戳规则应紧跟 xhs-1
	if res.Items[0].Item.ID != "wb-2" || res.Items[1].Item.ID != "wb-1" || res.Items[2].Item.ID != "xhs-1" {
		t.Fatalf("unexpected order: %s, %s, %s", res.Items[0].Item.ID, res.Items[1].Item.ID, res.Items[2].Item.ID)
	}
	if res.Items[1].Item.Thumbnail == nil || !strings.HasPrefix(*res.Items[1].Item.Thumbnail, "http://127.0.0.1:9999/i/") {
		t.Fatalf("expected proxied thumbnail, got %v", res.Items[1].Item.Thumbnail)
	}

	// 缓存命中：weibo 与 xhs 不应再次请求网关，仅失败未缓存的 bili 会重试
	prevWB := calls["weibo.fetch:weibo:user"]
	_, err = svc.SocialFeed(context.Background(), SocialFeedParams{})
	if err != nil {
		t.Fatal(err)
	}
	if calls["weibo.fetch:weibo:user"] != prevWB {
		t.Fatalf("expected cache hit for weibo")
	}

	// Force: true 应跳过缓存强制刷新
	_, err = svc.SocialFeed(context.Background(), SocialFeedParams{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if calls["weibo.fetch:weibo:user"] != prevWB+1 {
		t.Fatalf("expected force refresh for weibo")
	}
}

func TestSocialMoreAndDetail(t *testing.T) {
	svc, comp, err := NewService(nil, &fakeOpener{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	AttachImageProxy(svc, fakeImgProxy{})

	gw := &fakeGateway{handler: func(op, channel string, info platform.SourceInfo) (any, error) {
		switch channel {
		case "weibo:user":
			return platform.FetchPage{
				Items:   []platform.Item{{ID: "wb-next", Kind: platform.KindSocial, Title: "下一页动态"}},
				HasMore: platform.Bool(false),
				Cursor:  platform.Str("p3"),
			}, nil
		case "weibo:detail":
			return platform.FetchPage{
				Items: []platform.Item{{
					ID:      "wb-next",
					Kind:    platform.KindSocial,
					Title:   "完整微博",
					Content: platform.Str("展开后的完整正文"),
					Images:  []platform.SocialImage{{URL: "https://wx2.sinaimg.cn/large.jpg"}},
				}},
			}, nil
		default:
			return platform.FetchPage{}, nil
		}
	}}
	if err := comp.Activate(gw); err != nil {
		t.Fatal(err)
	}
	sub, err := svc.SubscribeManual(context.Background(), ManualParams{Platform: "weibo", Input: "1001", Name: "微博博主"})
	if err != nil {
		t.Fatal(err)
	}

	more, err := svc.SocialMore(context.Background(), SocialMoreParams{EntityKey: sub.Key, Cursor: "p2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(more.Items) != 1 || more.Items[0].Item.ID != "wb-next" || more.HasMore || more.Cursor != "p3" {
		t.Fatalf("unexpected more result: %+v", more)
	}

	detail, err := svc.SocialDetail(context.Background(), SocialDetailParams{
		Platform: "weibo",
		Item:     platform.Item{ID: "weibo-12345", Kind: platform.KindSocial, Title: "摘要"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Content == nil || *detail.Content != "展开后的完整正文" {
		t.Fatalf("detail content = %v", detail.Content)
	}
	if len(detail.Images) != 1 || !strings.HasPrefix(detail.Images[0].URL, "http://127.0.0.1:9999/i/") {
		t.Fatalf("detail images = %+v", detail.Images)
	}
}

type stubCacheStore struct {
	mu      sync.Mutex
	entries map[string]platform.CacheEntry
}

func newStubCacheStore() *stubCacheStore {
	return &stubCacheStore{entries: map[string]platform.CacheEntry{}}
}

func (s *stubCacheStore) Get(_ context.Context, key string) (platform.CacheEntry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[key]
	return e, ok, nil
}

func (s *stubCacheStore) Set(_ context.Context, entry platform.CacheEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[entry.Key] = entry
	return nil
}

func (s *stubCacheStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, key)
	return nil
}

func (s *stubCacheStore) DeleteByEntity(_ context.Context, entityKey string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for k, e := range s.entries {
		if e.EntityKey == entityKey {
			delete(s.entries, k)
			n++
		}
	}
	return n, nil
}

func (s *stubCacheStore) DeleteByScope(_ context.Context, scope string) (int, error) {
	return 0, nil
}

func (s *stubCacheStore) PruneExpired(_ context.Context) (int, error) {
	return 0, nil
}

func (s *stubCacheStore) Clear(_ context.Context) (int, error) {
	return 0, nil
}

func (s *stubCacheStore) Stats(_ context.Context) (platform.CacheStats, error) {
	return platform.CacheStats{}, nil
}

func TestPersistentCacheStoresRawURLsAndClearsOnUnsubscribe(t *testing.T) {
	svc, comp, err := NewService(nil, &fakeOpener{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cacheStore := newStubCacheStore()
	AttachImageProxy(svc, fakeImgProxy{})
	AttachCache(svc, cacheStore, platform.NewSettings(nil))

	calls := 0
	gw := &fakeGateway{handler: func(op, channel string, info platform.SourceInfo) (any, error) {
		calls++
		if channel == "weibo:detail" {
			return platform.FetchPage{
				Items: []platform.Item{{
					ID:     "weibo-555",
					Kind:   platform.KindSocial,
					Title:  "完整微博",
					Images: []platform.SocialImage{{URL: "https://wx1.sinaimg.cn/detail.jpg"}},
				}},
			}, nil
		}
		return platform.FetchPage{
			Items: []platform.Item{{
				ID:        "weibo-555",
				Kind:      platform.KindSocial,
				Title:     "列表动态",
				Thumbnail: platform.Str("https://wx1.sinaimg.cn/thumb.jpg"),
			}},
		}, nil
	}}
	if err := comp.Activate(gw); err != nil {
		t.Fatal(err)
	}

	sub, err := svc.SubscribeManual(context.Background(), ManualParams{Platform: "weibo", Input: "1001", Name: "微博博主"})
	if err != nil {
		t.Fatal(err)
	}
	calls = 0

	// 首次 SocialFeed 应打一次网关并写原始 URL 到持久化缓存
	res1, err := svc.SocialFeed(context.Background(), SocialFeedParams{})
	if err != nil || calls != 1 {
		t.Fatalf("first SocialFeed err=%v calls=%d", err, calls)
	}
	if !strings.HasPrefix(*res1.Items[0].Item.Thumbnail, "http://127.0.0.1:9999/i/") {
		t.Fatalf("expected wrapped thumbnail on output, got %v", *res1.Items[0].Item.Thumbnail)
	}
	rawKey, _ := socialFeedCacheKey(sub)
	rawEntry, ok, _ := cacheStore.Get(context.Background(), rawKey)
	if !ok || strings.Contains(string(rawEntry.Payload), "127.0.0.1:9999") {
		t.Fatalf("cache payload must store raw URL without proxy, got %s", string(rawEntry.Payload))
	}

	// 第二次 SocialFeed 命中缓存，不触发网关
	if _, err := svc.SocialFeed(context.Background(), SocialFeedParams{}); err != nil || calls != 1 {
		t.Fatalf("second SocialFeed should hit cache, calls=%d err=%v", calls, err)
	}

	// 个人主页写入的相同 L1 缓存键，订阅页可直接复用零请求命中（支持抖音等社交平台）
	dySub, err := svc.SubscribeManual(context.Background(), ManualParams{Platform: "douyin", Input: "MS4wLjAB_dy", Name: "抖音创作者"})
	if err != nil {
		t.Fatal(err)
	}
	calls = 0
	profile.WriteFeedCache(
		context.Background(),
		cacheStore,
		profile.FeedCacheKey("douyin:user_social", "MS4wLjAB_dy"),
		"douyin",
		"douyin:MS4wLjAB_dy",
		profile.CachedFeedPage{
			Items:     []platform.Item{{ID: "douyin:note:700", Kind: platform.KindSocial, Title: "主页写入的抖音图文", Audio: platform.Str("https://v26.douyinvod.com/bgm.mp3")}},
			HasMore:   platform.Bool(false),
			FetchedAt: 9_000_000,
		},
		10*time.Minute,
	)
	sharedRes, err := svc.SocialFeed(context.Background(), SocialFeedParams{EntityKeys: []string{dySub.Key}})
	if err != nil || calls != 0 || len(sharedRes.Items) != 1 || sharedRes.Items[0].Item.ID != "douyin:note:700" {
		t.Fatalf("expected subscriptions to hit profile-written cache for douyin, err=%v calls=%d res=%+v", err, calls, sharedRes)
	}

	// 详情缓存：首次调用走网关，第二次命中 L2 缓存
	item := platform.Item{ID: "weibo-555", Kind: platform.KindSocial, Title: "列表动态", Author: &platform.Author{Handle: platform.Str("1001")}}
	if _, err := svc.SocialDetail(context.Background(), SocialDetailParams{Platform: "weibo", Item: item}); err != nil || calls != 1 {
		t.Fatalf("first detail calls=%d err=%v", calls, err)
	}
	d2, err := svc.SocialDetail(context.Background(), SocialDetailParams{Platform: "weibo", Item: item})
	if err != nil || calls != 1 || !strings.HasPrefix(d2.Images[0].URL, "http://127.0.0.1:9999/i/") {
		t.Fatalf("second detail should hit cache and wrap proxy, calls=%d err=%v", calls, err)
	}

	// 退订应按 entity_key 与关联 altKey/feedKey 一并清理相关缓存
	if _, err := svc.Unsubscribe(context.Background(), sub.Key); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := cacheStore.Get(context.Background(), rawKey); ok {
		t.Fatal("expected feed cache deleted on unsubscribe")
	}

	// 验证订阅即时广播带代理包装，且跨 key（bili:room:1001 vs bili:42）退订也能清理孤儿缓存
	var notified []Entity
	svc2, _, err := NewService(nil, &fakeOpener{}, func(list []Entity) { notified = list })
	if err != nil {
		t.Fatal(err)
	}
	cs2 := newStubCacheStore()
	AttachImageProxy(svc2, fakeImgProxy{})
	AttachCache(svc2, cs2, platform.NewSettings(nil))
	subBili, err := svc2.SubscribeItem(context.Background(), SubscribeItemParams{
		Namespace: "bili",
		Item: platform.Item{
			ID:     "bili-room-1001",
			Kind:   platform.KindLive,
			Title:  "B站直播",
			RoomID: platform.Str("1001"),
			Author: &platform.Author{Name: "UP主", Handle: platform.Str("42"), Avatar: platform.Str("https://i0.hdslb.com/a.jpg")},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(subBili.Avatar, "http://127.0.0.1:9999/i/") || len(notified) == 0 || !strings.HasPrefix(notified[0].Avatar, "http://127.0.0.1:9999/i/") {
		t.Fatalf("SubscribeItem return/notify must wrap avatar, saved=%q notified=%+v", subBili.Avatar, notified)
	}
	_ = cs2.Set(context.Background(), platform.CacheEntry{
		Key: "social:detail:bili:x", Scope: platform.CacheScopeDetail, Platform: "bili", EntityKey: "bili:42", Payload: []byte(`{}`),
	})
	if _, err := svc2.Unsubscribe(context.Background(), subBili.Key); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := cs2.Get(context.Background(), "social:detail:bili:x"); ok {
		t.Fatal("expected unsubscribe to clean profile-written cache under bili:42")
	}
}
