package tabs

import (
	"testing"

	"github.com/egoist/mygo"

	"mygo-host/components/service-player"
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
	if got := autoplayPolicy("player-h5"); got != mygo.AutoplayAllow {
		t.Fatalf("player autoplay = %v, want AutoplayAllow", got)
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

func TestDebugMenuTarget(t *testing.T) {
	m := NewManager(nil, nil)
	if got := m.debugTarget(); got != "" {
		t.Fatalf("debugTarget() = %q without pages, want empty", got)
	}
	m.entries["page-1"] = &entry{instanceID: "page-1"}
	m.active = "page-1"
	if got := m.debugTarget(); got != "page-1" {
		t.Fatalf("debugTarget() = %q, want page-1", got)
	}
	m.active = "missing"
	if got := m.debugTarget(); got != "" {
		t.Fatalf("debugTarget() = %q for missing active tab, want empty", got)
	}
}
