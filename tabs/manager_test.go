package tabs

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"mygo-host/components/service-player"
	"mygo-host/components/service-profile"
)

func TestCanReusePlayerTab(t *testing.T) {
	live := func(url string) *player.H5Target {
		return &player.H5Target{Kind: "live", URL: url}
	}
	video := func(url string) *player.H5Target {
		return &player.H5Target{Kind: "video", URL: url}
	}
	cases := []struct {
		name     string
		existing *player.H5Target
		incoming player.H5Target
		want     bool
	}{
		{"empty tab accepts live", nil, player.H5Target{Kind: "live", URL: "room-a"}, true},
		{"empty tab accepts video", nil, player.H5Target{Kind: "video", URL: "video-a"}, true},
		{"same live room", live("room-a"), player.H5Target{Kind: "live", URL: "room-a"}, true},
		{"different live room", live("room-a"), player.H5Target{Kind: "live", URL: "room-b"}, false},
		{"live does not reuse video", video("video-a"), player.H5Target{Kind: "live", URL: "video-a"}, false},
		{"video does not reuse live", live("video-a"), player.H5Target{Kind: "video", URL: "video-a"}, false},
		{"video reuses video", video("video-a"), player.H5Target{Kind: "video", URL: "video-b"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := canReusePlayerTab(tc.existing, tc.incoming); got != tc.want {
				t.Fatalf("canReusePlayerTab() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAutoplayPolicy(t *testing.T) {
	for _, kind := range []string{"player-h5", "subscriptions", "profile"} {
		if got := autoplayPolicy(kind); got != mygo.AutoplayAllow {
			t.Fatalf("%s autoplay = %v, want AutoplayAllow", kind, got)
		}
	}
	if got := autoplayPolicy("search"); got != mygo.AutoplayUserGesture {
		t.Fatalf("other page autoplay = %v, want AutoplayUserGesture", got)
	}
	if got := backgroundThrottlingPolicy("player-h5"); got != mygo.ThrottlingOff {
		t.Fatalf("player background throttling = %v, want ThrottlingOff", got)
	}
	if got := backgroundThrottlingPolicy("search"); got != mygo.ThrottlingOn {
		t.Fatalf("other page background throttling = %v, want ThrottlingOn", got)
	}
}

func TestServiceSummaries(t *testing.T) {
	m := NewManager(nil, nil)
	m.entries["t-1"] = &entry{instanceID: "t-1", kind: "home", title: "首页"}
	m.entries["t-2"] = &entry{instanceID: "t-2", kind: "player-h5", title: "播放"}
	m.order = []string{"t-1", "t-2"}
	m.active = "t-2"

	got, err := NewService(m).Summaries(context.Background())
	if err != nil {
		t.Fatalf("Summaries() error = %v", err)
	}
	if len(got) != 2 || got[0].Active || !got[1].Active || got[1].InstanceID != "t-2" {
		t.Fatalf("Summaries() = %+v, want t-2 active", got)
	}
}

func TestCreateActivatesExistingKind(t *testing.T) {
	m := NewManager(nil, nil)
	m.entries["home-1"] = &entry{instanceID: "home-1", kind: "home", title: "首页"}
	m.entries["search-2"] = &entry{instanceID: "search-2", kind: "search", title: "聚合搜索"}
	m.order = []string{"home-1", "search-2"}
	m.active = "home-1"

	if err := m.Create("search"); err != nil {
		t.Fatalf("Create(search) error = %v", err)
	}
	if len(m.order) != 2 {
		t.Fatalf("len(order) = %d, want 2 (should reuse existing tab)", len(m.order))
	}
	if m.active != "search-2" {
		t.Fatalf("active = %q, want search-2", m.active)
	}
}

func TestCanReuseProfileTab(t *testing.T) {
	biliA := &profile.ProfileTarget{Platform: "bili", UID: "100", RoomID: "1"}
	douyinA := &profile.ProfileTarget{Platform: "douyin", UID: "secA", RoomID: "1"}
	douyuA := &profile.ProfileTarget{Platform: "douyu", RoomID: "888"}
	urlOnly := &profile.ProfileTarget{Platform: "twitch", URL: "https://www.twitch.tv/foo"}

	cases := []struct {
		name     string
		existing *profile.ProfileTarget
		incoming profile.ProfileTarget
		want     bool
	}{
		{"empty tab accepts profile", nil, *biliA, true},
		{"same platform same uid", biliA, profile.ProfileTarget{Platform: "bili", UID: "100"}, true},
		{"same platform different uid", biliA, profile.ProfileTarget{Platform: "bili", UID: "200", RoomID: "1"}, false},
		{"different platform same room", douyinA, profile.ProfileTarget{Platform: "bili", RoomID: "1"}, false},
		{"same uid across platforms", douyinA, profile.ProfileTarget{Platform: "bili", UID: "secA"}, false},
		{"same roomId when incoming missing uid", biliA, profile.ProfileTarget{Platform: "bili", RoomID: "1"}, true},
		{"same platform different roomId", douyuA, profile.ProfileTarget{Platform: "douyu", RoomID: "999"}, false},
		{"same url fallback", urlOnly, profile.ProfileTarget{Platform: "twitch", URL: "https://www.twitch.tv/foo"}, true},
		{"different url fallback", urlOnly, profile.ProfileTarget{Platform: "twitch", URL: "https://www.twitch.tv/bar"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := canReuseProfileTab(tc.existing, tc.incoming); got != tc.want {
				t.Fatalf("canReuseProfileTab() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCloseNotifiesProfileCloseOnlyForProfileTab(t *testing.T) {
	m := NewManager(nil, nil)
	var closed []string
	m.OnProfileClose = func(id string) { closed = append(closed, id) }
	m.entries["search-1"] = &entry{instanceID: "search-1", kind: "search"}
	m.entries["profile-2"] = &entry{instanceID: "profile-2", kind: "profile"}
	m.order = []string{"search-1", "profile-2"}
	m.active = "profile-2"

	m.Close("search-1")
	if len(closed) != 0 {
		t.Fatalf("关闭非 profile tab 不应触发 OnProfileClose, got=%v", closed)
	}
	m.Close("profile-2")
	if len(closed) != 1 || closed[0] != "profile-2" {
		t.Fatalf("关闭 profile tab 应触发 OnProfileClose(profile-2), got=%v", closed)
	}
}

func TestTabNavigationAndCloseActive(t *testing.T) {
	m := NewManager(nil, nil)
	m.entries["t-1"] = newTestEntry("t-1", "home", "首页", "#7aa2f7", false)
	m.entries["t-2"] = newTestEntry("t-2", "search", "搜索", "#9ece6a", false)
	m.entries["t-3"] = newTestEntry("t-3", "settings", "设置", "#6366f1", false)
	m.order = []string{"t-1", "t-2", "t-3"}
	m.active = "t-1"

	m.ActivateNext(1)
	if m.active != "t-2" {
		t.Fatalf("ActivateNext(1) = %q, want t-2", m.active)
	}
	m.ActivateNext(-1)
	if m.active != "t-1" {
		t.Fatalf("ActivateNext(-1) = %q, want t-1", m.active)
	}
	m.ActivateNext(-1)
	if m.active != "t-3" {
		t.Fatalf("ActivateNext(-1) wrap = %q, want t-3", m.active)
	}

	m.ActivateIndex(0)
	if m.active != "t-1" {
		t.Fatalf("ActivateIndex(0) = %q, want t-1", m.active)
	}
	m.ActivateIndex(8)
	if m.active != "t-3" {
		t.Fatalf("ActivateIndex(8) = %q, want last tab t-3", m.active)
	}

	m.CloseActive()
	if m.active != "t-2" || len(m.order) != 2 {
		t.Fatalf("CloseActive() active=%q order=%v, want t-2 and len 2", m.active, m.order)
	}
}

func TestMarkReadyIdempotent(t *testing.T) {
	m := NewManager(nil, nil)
	e := newTestEntry("home-1", "home", "首页", "#7aa2f7", true)
	fired := false
	e.readyTimer = time.AfterFunc(time.Hour, func() { fired = true })
	m.entries["home-1"] = e
	m.order = []string{"home-1"}

	m.MarkReady("home-1")
	if e.loading || e.loadingSig.Peek() {
		t.Fatal("MarkReady 后 loading 状态应变为 false")
	}
	if e.readyTimer != nil || fired {
		t.Fatal("MarkReady 应停止并清空 readyTimer")
	}
	// 重复调用应幂等且不 panic，不存在的 id 也应安全忽略
	m.MarkReady("home-1")
	m.MarkReady("missing")
}
