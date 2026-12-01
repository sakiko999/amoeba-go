package settings

import (
	"context"
	"testing"
	"time"

	"mygo-host/platform"
)

type stubTheme struct{ cur string }

func (t *stubTheme) Theme() string         { return t.cur }
func (t *stubTheme) SetTheme(theme string) { t.cur = theme }

type stubBrowser struct {
	maxInst     int
	warmTTL     time.Duration
	sessionTTL  time.Duration
	maxSessions int
	status      BrowserRuntimeStatus
	stopped     int
}

func (b *stubBrowser) Configure(maxInstances int, warmTTL, sessionTTL time.Duration, maxSessions int) {
	b.maxInst, b.warmTTL, b.sessionTTL, b.maxSessions = maxInstances, warmTTL, sessionTTL, maxSessions
}

func (b *stubBrowser) Status() BrowserRuntimeStatus { return b.status }
func (b *stubBrowser) StopAll()                   { b.stopped++; b.status = BrowserRuntimeStatus{} }

type stubCache struct {
	stats   platform.CacheStats
	cleared int
}

func (c *stubCache) Stats(_ context.Context) (platform.CacheStats, error) { return c.stats, nil }
func (c *stubCache) Clear(_ context.Context) (int, error) {
	c.cleared++
	n := c.stats.TotalEntries
	c.stats = platform.CacheStats{}
	return n, nil
}

func TestSettingsServiceLifecycle(t *testing.T) {
	store := platform.NewSettings(nil)
	creds := platform.NewCredentials(nil)
	creds.SetAnonymous(true)
	theme := &stubTheme{cur: "dark"}
	br := &stubBrowser{status: BrowserRuntimeStatus{Running: 2, Warm: 1}}
	cacheCtrl := &stubCache{stats: platform.CacheStats{TotalEntries: 5, FeedEntries: 2, DetailEntries: 3, SizeBytes: 4096}}

	svc, _, err := NewService(store, creds, theme, br, true)
	if err != nil {
		t.Fatal(err)
	}
	AttachCache(svc, cacheCtrl)
	ctx := context.Background()

	snap, err := svc.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Theme != "dark" || !snap.Anonymous || snap.BrowserStatus.Running != 2 || snap.CacheStatus.TotalEntries != 5 || len(snap.Platforms) != 3 {
		t.Fatalf("Get = %+v", snap)
	}

	nextTheme := "light"
	nextAnon := false
	nextBrowser := platform.BrowserSettings{MaxInstances: 2, WarmTTLSec: 60, SessionIdleTTLSec: 120, MaxSessions: 1}
	nextCache := platform.CacheSettings{FeedTTLMin: 0, DetailTTLDays: 30}
	updated, err := svc.Update(ctx, UpdateParams{
		Theme:     &nextTheme,
		Anonymous: &nextAnon,
		Browser:   &nextBrowser,
		Cache:     &nextCache,
		PlatformModes: map[string]string{
			"douyin": "browser",
			"weibo":  "browser",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Theme != "light" || updated.Anonymous || br.maxInst != 2 || br.warmTTL != 60*time.Second ||
		br.sessionTTL != 120*time.Second || br.maxSessions != 1 || updated.Cache.FeedTTLMin != 0 || updated.Cache.DetailTTLDays != 30 {
		t.Fatalf("Update 未同步运行时: snap=%+v br=%+v", updated, br)
	}
	if updated.Platforms[0].FetchMode != "browser" || updated.Platforms[1].FetchMode != "browser" {
		t.Fatalf("平台方案未更新: %+v", updated.Platforms)
	}

	// ClearCache
	clearedSnap, err := svc.ClearCache(ctx)
	if err != nil || cacheCtrl.cleared != 1 || clearedSnap.CacheStatus.TotalEntries != 0 {
		t.Fatalf("ClearCache = %+v cleared=%d err=%v", clearedSnap.CacheStatus, cacheCtrl.cleared, err)
	}

	// 非法参数拒绝
	badTheme := "blue"
	if _, err := svc.Update(ctx, UpdateParams{Theme: &badTheme}); err == nil {
		t.Fatal("非法主题应报错")
	}
	if _, err := svc.Update(ctx, UpdateParams{PlatformModes: map[string]string{"xhs": "http"}}); err == nil {
		t.Fatal("不支持切换的平台应报错")
	}
	if _, err := svc.Update(ctx, UpdateParams{PlatformModes: map[string]string{"douyin": "ws"}}); err == nil {
		t.Fatal("非法抓取方案应报错")
	}

	// StopBrowsers
	stoppedSnap, err := svc.StopBrowsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if br.stopped != 1 || stoppedSnap.BrowserStatus.Running != 0 {
		t.Fatalf("StopBrowsers = %+v stopped=%d", stoppedSnap.BrowserStatus, br.stopped)
	}

	// Reset
	resetSnap, err := svc.Reset(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !resetSnap.Anonymous || resetSnap.Browser.MaxInstances != 4 || resetSnap.Platforms[0].FetchMode != "http" {
		t.Fatalf("Reset = %+v", resetSnap)
	}
}
