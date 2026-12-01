package storage_test

import (
	"context"
	"path/filepath"
	"testing"

	"mygo-host/components/service-cache"
	"mygo-host/components/service-profile"
	"mygo-host/components/service-storage"
	"mygo-host/components/service-subscriptions"
	"mygo-host/platform"
)

type nopOpener struct{}

func (nopOpener) OpenProfile(string, profile.ProfileTarget) error     { return nil }
func (nopOpener) ProfileTarget(string) (profile.ProfileTarget, bool) { return profile.ProfileTarget{}, false }

func TestUnifiedStorageSingleDBIsolationAndReopen(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "storage.db")
	db, comp, err := storage.NewService(dbPath, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	if comp.Manifest().ID != "storage" {
		t.Fatalf("manifest ID = %q, want storage", comp.Manifest().ID)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	// 1. 写入 theme/settings/credentials/subscriptions/cache 到同一个 storage.db
	if err := db.KVSet(ctx, "theme", "light"); err != nil {
		t.Fatal(err)
	}
	settingsStore := platform.NewSettings(db)
	if err := settingsStore.SetPlatformFetchMode("weibo", platform.FetchModeBrowser); err != nil {
		t.Fatal(err)
	}
	creds := platform.NewCredentials(db)
	if err := creds.Set("weibo", "SUB=test_cookie"); err != nil {
		t.Fatal(err)
	}
	subSvc, _, err := subscriptions.NewService(db, nopOpener{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := subSvc.SubscribeManual(ctx, subscriptions.ManualParams{Platform: "weibo", Input: "1001", Name: "微博测试"})
	if err != nil {
		t.Fatal(err)
	}
	cacheSvc, _, err := cache.NewService(db, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	if err := cacheSvc.Set(ctx, platform.CacheEntry{
		Key:       "sub:social:" + sub.Key,
		Scope:     platform.CacheScopeFeed,
		Platform:  "weibo",
		EntityKey: sub.Key,
		Payload:   []byte(`{"entries":[]}`),
		FetchedAt: 1000,
		ExpiresAt: 9_999_999_999_999,
	}); err != nil {
		t.Fatal(err)
	}

	// 2. 清空缓存绝不伤及 kv / credentials / subscriptions
	if _, err := cacheSvc.Clear(ctx); err != nil {
		t.Fatal(err)
	}
	stats, err := cacheSvc.Stats(ctx)
	if err != nil || stats.TotalEntries != 0 {
		t.Fatalf("cache stats after clear = %+v, err=%v", stats, err)
	}

	// 3. 关闭并重新打开 storage.db，验证用户资产全量持久化
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db2, _, err := storage.NewService(dbPath, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db2.Close() }()

	if theme, ok, _ := db2.KVGet(ctx, "theme"); !ok || theme != "light" {
		t.Fatalf("theme = (%q, %v), want light", theme, ok)
	}
	if mode := platform.NewSettings(db2).PlatformFetchMode("weibo", platform.FetchModeHTTP); mode != platform.FetchModeBrowser {
		t.Fatalf("weibo fetchMode = %q, want browser", mode)
	}
	if cookie, ok := platform.NewCredentials(db2).StoredLookup("weibo"); !ok || cookie != "SUB=test_cookie" {
		t.Fatalf("weibo cookie = (%q, %v)", cookie, ok)
	}
	subSvc2, _, err := subscriptions.NewService(db2, nopOpener{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	list, err := subSvc2.List(ctx)
	if err != nil || len(list) != 1 || list[0].Key != sub.Key {
		t.Fatalf("reloaded subscriptions = %+v, err=%v", list, err)
	}
}
