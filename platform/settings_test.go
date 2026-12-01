package platform

import "testing"

func TestSettingsDefaultsClampPersistAndReset(t *testing.T) {
	var nilSettings *Settings
	if got := nilSettings.PlatformFetchMode("douyin", FetchModeHTTP); got != FetchModeHTTP {
		t.Fatalf("nil Settings 返回 = %q, want http", got)
	}
	if got := nilSettings.PlatformFetchMode("xhs", FetchModeBrowser); got != FetchModeBrowser {
		t.Fatalf("nil Settings 返回 = %q, want browser", got)
	}

	store := newFakeSQLStore()
	s := NewSettings(store)
	snap := s.Snapshot()
	if snap.Browser.MaxInstances != 4 || snap.Browser.WarmTTLSec != 180 ||
		snap.Browser.SessionIdleTTLSec != 90 || snap.Browser.MaxSessions != 2 {
		t.Fatalf("默认载具参数异常: %+v", snap.Browser)
	}
	if snap.Global.Anonymous != nil {
		t.Fatalf("初始 Anonymous 应为 nil, got %v", *snap.Global.Anonymous)
	}

	if err := s.SetPlatformFetchMode("douyin", FetchModeBrowser); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPlatformFetchMode("weibo", "invalid"); err == nil {
		t.Fatal("非法抓取方案应报错")
	}

	updated, err := s.Update(func(d *SettingsData) {
		anon := true
		d.Global.Anonymous = &anon
		d.Browser.MaxInstances = 99
		d.Browser.WarmTTLSec = 0
		d.Browser.SessionIdleTTLSec = 3
		d.Browser.MaxSessions = 10
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Browser.MaxInstances != 4 || updated.Browser.WarmTTLSec != 0 ||
		updated.Browser.SessionIdleTTLSec != 15 || updated.Browser.MaxSessions != 4 {
		t.Fatalf("边界钳制异常: %+v", updated.Browser)
	}

	reloaded := NewSettings(store)
	if reloaded.PlatformFetchMode("douyin", FetchModeHTTP) != FetchModeBrowser {
		t.Fatal("持久化后的平台抓取方案未恢复")
	}
	rs := reloaded.Snapshot()
	if rs.Global.Anonymous == nil || !*rs.Global.Anonymous || rs.Browser.WarmTTLSec != 0 {
		t.Fatalf("重载配置异常: %+v", rs)
	}

	resetSnap, err := reloaded.Reset()
	if err != nil {
		t.Fatal(err)
	}
	if resetSnap.Global.Anonymous != nil || resetSnap.Browser.WarmTTLSec != 180 ||
		reloaded.PlatformFetchMode("douyin", FetchModeHTTP) != FetchModeHTTP {
		t.Fatalf("Reset 后异常: %+v", resetSnap)
	}
}
