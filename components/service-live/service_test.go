// Fetch 参数契约与分区列表渠道路由测试（页面 → 宿主 → 网关）。

package live

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"mygo-host/platform"
)

type stubOpener struct {
	title  string
	kind   string
	target Target
}

func (o *stubOpener) OpenLive(title, kind string, target Target) error {
	o.title, o.kind, o.target = title, kind, target
	return nil
}

func (o *stubOpener) LiveTarget(string) (Target, bool) { return o.target, true }

type fakeGateway struct {
	op     string
	params json.RawMessage
	calls  int
	items  []platform.Item
}

func (g *fakeGateway) Register(platform.Spec) error { return nil }

func (g *fakeGateway) Call(_ context.Context, op string, params json.RawMessage) (any, error) {
	g.op, g.params = op, params
	g.calls++
	return platform.FetchPage{Items: g.items}, nil
}

type stubCacheStore struct {
	mu      sync.Mutex
	entries map[string]platform.CacheEntry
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
	if s.entries == nil {
		s.entries = map[string]platform.CacheEntry{}
	}
	s.entries[entry.Key] = entry
	return nil
}

func (s *stubCacheStore) Delete(context.Context, string) error              { return nil }
func (s *stubCacheStore) DeleteByEntity(context.Context, string) (int, error) { return 0, nil }
func (s *stubCacheStore) DeleteByScope(context.Context, string) (int, error)  { return 0, nil }
func (s *stubCacheStore) PruneExpired(context.Context) (int, error)           { return 0, nil }
func (s *stubCacheStore) Clear(context.Context) (int, error)                  { return 0, nil }
func (s *stubCacheStore) Stats(context.Context) (platform.CacheStats, error) {
	return platform.CacheStats{}, nil
}

func newActivatedSvc(t *testing.T, opener Opener, gw *fakeGateway) *Service {
	t.Helper()
	svc, comp, err := NewService(opener)
	if err != nil {
		t.Fatal(err)
	}
	if err := comp.Activate(gw); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestFetchRoutesParams(t *testing.T) {
	gw := &fakeGateway{}
	svc := newActivatedSvc(t, &stubOpener{}, gw)
	if _, err := svc.Fetch(context.Background(), FetchParams{
		Namespace: " bili ",
		Channel:   "bili:live:hot",
		Info:      platform.SourceInfo{"x": "1"},
		Cursor:    "3",
		Existing:  20,
	}); err != nil {
		t.Fatal(err)
	}
	if gw.op != "bili.fetch" {
		t.Fatalf("op = %q, want bili.fetch", gw.op)
	}
	var payload struct {
		Channel  string            `json:"channel"`
		Info     map[string]string `json:"info"`
		Cursor   *string           `json:"cursor"`
		Existing *int              `json:"existing"`
	}
	if err := json.Unmarshal(gw.params, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Channel != "bili:live:hot" || payload.Info["x"] != "1" {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Cursor == nil || *payload.Cursor != "3" || payload.Existing == nil || *payload.Existing != 20 {
		t.Fatalf("cursor/existing = %v/%v", payload.Cursor, payload.Existing)
	}
}

func TestOpenCategoryRoutesPlatformPage(t *testing.T) {
	opener := &stubOpener{}
	svc := newActivatedSvc(t, opener, &fakeGateway{})
	svc.OpenCategory(context.Background(), OpenCategoryParams{
		Namespace: "twitch",
		Channel:   "twitch:category",
		Info:      platform.SourceInfo{"category": "gaming"},
		Title:     "Gaming",
	})
	if opener.kind != "twitch-category" || opener.target.Channel != "twitch:category" {
		t.Fatalf("opener = %+v", opener)
	}
	if err := svc.OpenCategory(context.Background(), OpenCategoryParams{Namespace: "x"}); err == nil ||
		!strings.Contains(err.Error(), "channel") {
		t.Fatalf("err = %v, want channel validation", err)
	}
}

func TestFetchCategoriesCached(t *testing.T) {
	gw := &fakeGateway{items: []platform.Item{{ID: "cat-1", Kind: platform.KindCategory, Title: "英雄联盟"}}}
	svc := newActivatedSvc(t, &stubOpener{}, gw)
	cache := &stubCacheStore{}
	AttachCache(svc, cache)

	res1, err := svc.Fetch(context.Background(), FetchParams{Namespace: "bili", Channel: "bili:categories"})
	if err != nil || gw.calls != 1 {
		t.Fatalf("first fetch err=%v calls=%d", err, gw.calls)
	}
	res2, err := svc.Fetch(context.Background(), FetchParams{Namespace: "bili", Channel: "bili:categories"})
	if err != nil || gw.calls != 1 {
		t.Fatalf("second category fetch should hit cache, err=%v calls=%d", err, gw.calls)
	}
	p1, ok1 := res1.(platform.FetchPage)
	p2, ok2 := res2.(platform.FetchPage)
	if !ok1 || !ok2 || len(p1.Items) != 1 || len(p2.Items) != 1 || p2.Items[0].ID != "cat-1" {
		t.Fatalf("unexpected category results: %#v / %#v", res1, res2)
	}
}
