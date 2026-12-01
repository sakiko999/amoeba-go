// 身份解析(搜索条目 → 主页目标)与视频列表的渠道路由(网关假实现捕获 op/params)。

package profile

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"mygo-host/platform"
)

type stubOpener struct {
	opened []ProfileTarget
	target map[string]ProfileTarget
}

func (o *stubOpener) OpenProfile(_ string, target ProfileTarget) error {
	o.opened = append(o.opened, target)
	return nil
}

func (o *stubOpener) ProfileTarget(instanceID string) (ProfileTarget, bool) {
	t, ok := o.target[instanceID]
	return t, ok
}

func newSvc(t *testing.T, opener Opener) (*Service, platform.Service) {
	t.Helper()
	svc, comp, err := NewService(opener)
	if err != nil {
		t.Fatal(err)
	}
	return svc, comp
}

// fakeGateway 同时实现 Registrar 与 OpCaller(与 *gateway.Gateway 同面)。
type fakeGateway struct {
	result any
	fn     func(op string, params json.RawMessage) (any, error)
	op     string
	params json.RawMessage
}

func (g *fakeGateway) Register(platform.Spec) error { return nil }

func (g *fakeGateway) Call(_ context.Context, op string, params json.RawMessage) (any, error) {
	g.op = op
	g.params = params
	if g.fn != nil {
		return g.fn(op, params)
	}
	return g.result, nil
}

func liveItem(ns string) platform.Item {
	return platform.Item{
		ID: "x", SourceID: "test", Kind: platform.KindLive, Title: "房间标题", FetchedAt: 1,
		URL:        platform.Str("https://example.com/room/1"),
		Thumbnail:  platform.Str("https://cdn/cover.jpg"),
		Author:     &platform.Author{Name: "主播甲", Avatar: platform.Str("https://cdn/face.jpg"), Handle: platform.Str("42")},
		Platform:   ns,
		RoomID:     platform.Str("1"),
		LiveStatus: statusPtr(platform.LiveStatusLive),
		Online:     platform.Int(123),
	}
}

func statusPtr(s platform.LiveStatus) *platform.LiveStatus { return &s }

func TestTargetOf(t *testing.T) {
	cases := []struct {
		name    string
		ns      string
		item    platform.Item
		wantErr string
		check   func(t *testing.T, got ProfileTarget)
	}{
		{
			name: "bili 直播条目", ns: "bili", item: liveItem("bilibili"),
			check: func(t *testing.T, got ProfileTarget) {
				if got.UID != "42" || got.RoomID != "1" || got.Name != "主播甲" {
					t.Errorf("target = %+v", got)
				}
				if got.LiveStatus != "live" || got.LiveOnline != 123 || got.LiveCover == "" {
					t.Errorf("live 快照 = %+v", got)
				}
			},
		},
		{
			name: "twitch 频道搜索命中(无 roomId,从 URL 取 login)", ns: "twitch",
			item: platform.Item{ID: "tw-a", Title: "SomeStreamer", FetchedAt: 1,
				URL: platform.Str("https://www.twitch.tv/some_streamer")},
			check: func(t *testing.T, got ProfileTarget) {
				if got.RoomID != "some_streamer" || got.Name != "SomeStreamer" {
					t.Errorf("target = %+v", got)
				}
			},
		},
		{
			name: "youtube 频道条目(channelId 从 URL 取)", ns: "youtube",
			item: platform.Item{ID: "ch-UC1", Title: "频道", FetchedAt: 1,
				URL: platform.Str("https://www.youtube.com/channel/UC123abc")},
			check: func(t *testing.T, got ProfileTarget) {
				if got.UID != "UC123abc" {
					t.Errorf("uid = %q, want UC123abc", got.UID)
				}
			},
		},
		{
			name: "douyu 直播条目", ns: "douyu", item: liveItem("douyu"),
			check: func(t *testing.T, got ProfileTarget) {
				if got.RoomID != "1" || got.Avatar == "" {
					t.Errorf("target = %+v", got)
				}
			},
		},
		{
			name: "weibo 用户条目(author.handle)", ns: "weibo",
			item: platform.Item{ID: "wbu-1", Title: "博主", FetchedAt: 1,
				URL:       platform.Str("https://weibo.com/u/123"),
				Thumbnail: platform.Str("https://tvax1.sinaimg.cn/a.jpg"),
				Author:    &platform.Author{Name: "博主", Handle: platform.Str("123")}},
			check: func(t *testing.T, got ProfileTarget) {
				if got.UID != "123" || got.Name != "博主" || got.LiveTitle != "" || got.LiveCover != "" ||
					len(got.Sections) != 1 || got.Sections[0] != "social" {
					t.Errorf("target = %+v", got)
				}
			},
		},
		{
			name: "xhs 用户条目(URL 解析)", ns: "xhs",
			item: platform.Item{ID: "xu-1", Title: "小红书用户", FetchedAt: 1,
				URL: platform.Str("https://www.xiaohongshu.com/user/profile/0123456789abcdef01234567")},
			check: func(t *testing.T, got ProfileTarget) {
				if got.UID != "0123456789abcdef01234567" || got.LiveTitle != "" ||
					len(got.Sections) != 1 || got.Sections[0] != "social" {
					t.Errorf("target = %+v", got)
				}
			},
		},
		{
			name: "douyin 用户条目(URL 解析)", ns: "douyin",
			item: platform.Item{ID: "dyu-1", Title: "抖音用户", FetchedAt: 1,
				URL: platform.Str("https://www.douyin.com/user/MS4wLjABAAAAx")},
			check: func(t *testing.T, got ProfileTarget) {
				if got.UID != "MS4wLjABAAAAx" {
					t.Errorf("uid = %q", got.UID)
				}
			},
		},
		{
			name: "douyin 直播条目(仅 roomId 无 sec_uid)", ns: "douyin",
			item: platform.Item{ID: "douyin:675323", Title: "抖音主播", FetchedAt: 1,
				URL:    platform.Str("https://live.douyin.com/675323"),
				RoomID: platform.Str("675323")},
			check: func(t *testing.T, got ProfileTarget) {
				if got.RoomID != "675323" || got.URL != "https://live.douyin.com/675323" {
					t.Errorf("target = %+v", got)
				}
			},
		},
		{
			name: "weibo 缺用户身份", ns: "weibo",
			item:    platform.Item{Title: "x", URL: platform.Str("https://weibo.com/")},
			wantErr: "缺少",
		},
		{name: "缺少标识", ns: "bili", item: platform.Item{Title: "x"}, wantErr: "缺少"},
		{
			name: "twitch 无 URL 身份", ns: "twitch",
			item:    platform.Item{Title: "x", URL: platform.Str("https://www.twitch.tv/directory/game/x")},
			wantErr: "频道名",
		},
		{name: "不支持的平台", ns: "tmdb", item: liveItem("x"), wantErr: "不支持"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := targetOf(tc.ns, tc.item)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want 含 %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Platform != tc.ns {
				t.Errorf("platform = %q", got.Platform)
			}
			tc.check(t, got)
		})
	}
}

func TestOpenRecordsTarget(t *testing.T) {
	opener := &stubOpener{}
	svc, _ := newSvc(t, opener)
	if err := svc.Open(context.Background(), OpenParams{Namespace: "douyu", Item: liveItem("douyu")}); err != nil {
		t.Fatal(err)
	}
	if len(opener.opened) != 1 || opener.opened[0].Platform != "douyu" || opener.opened[0].RoomID != "1" {
		t.Errorf("opened = %+v", opener.opened)
	}
	if err := svc.Open(context.Background(), OpenParams{}); err == nil {
		t.Error("空 namespace 应报错")
	}
}

func TestVideosRoutesPerPlatform(t *testing.T) {
	cases := []struct {
		ns        string
		target    ProfileTarget
		wantOp    string
		wantKey   string
		wantValue string
	}{
		{"bili", ProfileTarget{Platform: "bili", UID: "42"}, "bili.fetch", "uid", "42"},
		{"douyin", ProfileTarget{Platform: "douyin", UID: "MS4wLjAB"}, "douyin.fetch", "secUid", "MS4wLjAB"},
		{"douyu", ProfileTarget{Platform: "douyu", RoomID: "1"}, "douyu.fetch", "roomId", "1"},
		{"twitch", ProfileTarget{Platform: "twitch", RoomID: "streamer"}, "twitch.fetch", "login", "streamer"},
		{"youtube", ProfileTarget{Platform: "youtube", UID: "UC1"}, "youtube.fetch", "channelId", "UC1"},
	}
	for _, tc := range cases {
		t.Run(tc.ns, func(t *testing.T) {
			opener := &stubOpener{target: map[string]ProfileTarget{"profile-1": tc.target}}
			svc, comp := newSvc(t, opener)
			gw := &fakeGateway{result: platform.FetchPage{Items: []platform.Item{liveItem(tc.ns)}}}
			if err := comp.Activate(gw); err != nil {
				t.Fatal(err)
			}
			res, err := svc.Videos(context.Background(), VideosParams{InstanceID: "profile-1"})
			if err != nil {
				t.Fatal(err)
			}
			if gw.op != tc.wantOp {
				t.Errorf("op = %q, want %q", gw.op, tc.wantOp)
			}
			var payload struct {
				Channel string            `json:"channel"`
				Info    map[string]string `json:"info"`
			}
			if err := json.Unmarshal(gw.params, &payload); err != nil {
				t.Fatal(err)
			}
			if payload.Channel == "" || payload.Info[tc.wantKey] != tc.wantValue {
				t.Errorf("payload = %+v, want info[%s]=%s", payload, tc.wantKey, tc.wantValue)
			}
			wantSession := ""
			if tc.ns == "douyin" {
				wantSession = SessionKey("profile-1")
			}
			if payload.Info["sessionKey"] != wantSession {
				t.Errorf("sessionKey = %q, want %q", payload.Info["sessionKey"], wantSession)
			}
			if len(res.Items) != 1 {
				t.Errorf("items = %d, want 1", len(res.Items))
			}
		})
	}
}

func TestVideosErrors(t *testing.T) {
	opener := &stubOpener{target: map[string]ProfileTarget{
		"huya-1":  {Platform: "huya", RoomID: "1"},
		"weibo-1": {Platform: "weibo", UID: "1"},
	}}
	svc, comp := newSvc(t, opener)
	if err := comp.Activate(&fakeGateway{result: platform.FetchResult{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Videos(context.Background(), VideosParams{InstanceID: "huya-1"}); err == nil ||
		!strings.Contains(err.Error(), "虎牙") {
		t.Errorf("huya 应报不支持,得到 %v", err)
	}
	if _, err := svc.Videos(context.Background(), VideosParams{InstanceID: "weibo-1"}); err == nil ||
		!strings.Contains(err.Error(), "暂不支持") {
		t.Errorf("weibo 应报无视频源,得到 %v", err)
	}
	if _, err := svc.Videos(context.Background(), VideosParams{InstanceID: "missing"}); err == nil {
		t.Error("没有目标应报错")
	}
}

// FetchResult(非翻页渠道)也要归一成 VideosResult。
func TestVideosFetchResultNormalized(t *testing.T) {
	opener := &stubOpener{target: map[string]ProfileTarget{
		"p": {Platform: "douyu", RoomID: "1"},
	}}
	svc, comp := newSvc(t, opener)
	if err := comp.Activate(&fakeGateway{result: platform.FetchResult{
		Items: []platform.Item{liveItem("douyu")}, Total: platform.Int(7),
		Cursor: platform.Str("next"), HasMore: platform.Bool(true),
	}}); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Videos(context.Background(), VideosParams{InstanceID: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || res.Total == nil || *res.Total != 7 ||
		res.Cursor == nil || *res.Cursor != "next" || res.HasMore == nil || !*res.HasMore {
		t.Errorf("result = %+v", res)
	}
}

// 未激活(网关调用面缺失)时 Videos 应报错而不是空指针。
func TestVideosRequiresActivation(t *testing.T) {
	opener := &stubOpener{target: map[string]ProfileTarget{"p": {Platform: "bili", UID: "42"}}}
	svc, _ := newSvc(t, opener)
	if _, err := svc.Videos(context.Background(), VideosParams{InstanceID: "p"}); err == nil {
		t.Error("未激活时 Videos 应报错")
	}
}

// bili / douyin 仅带 roomId 进入主页时，应先反查直播房间补全 uid / sec_uid 再拉投稿列表。
func TestVideosBackfillsUIDFromRoom(t *testing.T) {
	for _, tc := range []struct {
		ns          string
		liveChannel string
		postChannel string
		uidKey      string
		wantUID     string
	}{
		{"bili", "bili:live", "bili:user_video", "uid", "42"},
		{"douyin", "live:douyin", "douyin:user_social", "secUid", "MS4w_backfill"},
	} {
		t.Run(tc.ns, func(t *testing.T) {
			opener := &stubOpener{target: map[string]ProfileTarget{
				"p": {Platform: tc.ns, RoomID: "1001"},
			}}
			svc, comp := newSvc(t, opener)
			var ops []string
			gw := &fakeGateway{
				fn: func(op string, raw json.RawMessage) (any, error) {
					var req struct {
						Channel string            `json:"channel"`
						Info    map[string]string `json:"info"`
					}
					_ = json.Unmarshal(raw, &req)
					ops = append(ops, op+":"+req.Channel)
					if req.Channel == tc.liveChannel {
						return platform.FetchPage{Items: []platform.Item{{
							Author: &platform.Author{Name: "A", Handle: platform.Str(tc.wantUID)},
						}}}, nil
					}
					if req.Info[tc.uidKey] != tc.wantUID {
						t.Errorf("%s = %q, want %q", tc.uidKey, req.Info[tc.uidKey], tc.wantUID)
					}
					return platform.FetchPage{Items: []platform.Item{liveItem(tc.ns)}}, nil
				},
			}
			if err := comp.Activate(gw); err != nil {
				t.Fatal(err)
			}
			res, err := svc.Videos(context.Background(), VideosParams{InstanceID: "p"})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Items) != 1 || len(ops) != 2 ||
				ops[0] != tc.ns+".fetch:"+tc.liveChannel ||
				ops[1] != tc.ns+".fetch:"+tc.postChannel {
				t.Errorf("ops=%v res=%+v", ops, res)
			}
		})
	}
}

func TestSocialRoutesPerPlatform(t *testing.T) {
	cases := []struct {
		ns          string
		target      ProfileTarget
		wantChannel string
		wantUIDKey  string
		wantUID     string
	}{
		{"bili", ProfileTarget{Platform: "bili", UID: "42"}, "bili:dynamic", "uid", "42"},
		{"douyin", ProfileTarget{Platform: "douyin", UID: "MS4wLjAB"}, "douyin:user_social", "secUid", "MS4wLjAB"},
		{"weibo", ProfileTarget{Platform: "weibo", UID: "123"}, "weibo:user", "uid", "123"},
		{"xhs", ProfileTarget{Platform: "xhs", UID: "abc"}, "xhs:user_notes", "uid", "abc"},
	}
	for _, tc := range cases {
		t.Run(tc.ns, func(t *testing.T) {
			opener := &stubOpener{target: map[string]ProfileTarget{"p": tc.target}}
			svc, comp := newSvc(t, opener)
			gw := &fakeGateway{result: platform.FetchPage{Items: []platform.Item{liveItem(tc.ns)}}}
			if err := comp.Activate(gw); err != nil {
				t.Fatal(err)
			}
			res, err := svc.Social(context.Background(), VideosParams{InstanceID: "p"})
			if err != nil {
				t.Fatal(err)
			}
			var payload struct {
				Channel string            `json:"channel"`
				Info    map[string]string `json:"info"`
			}
			if err := json.Unmarshal(gw.params, &payload); err != nil {
				t.Fatal(err)
			}
			if gw.op != tc.ns+".fetch" || payload.Channel != tc.wantChannel || payload.Info[tc.wantUIDKey] != tc.wantUID || len(res.Items) != 1 {
				t.Errorf("op=%q payload=%+v res=%+v", gw.op, payload, res)
			}
			wantSession := ""
			if tc.ns == "xhs" || tc.ns == "weibo" || tc.ns == "douyin" {
				wantSession = SessionKey("p")
			}
			if payload.Info["sessionKey"] != wantSession {
				t.Errorf("sessionKey = %q, want %q", payload.Info["sessionKey"], wantSession)
			}
		})
	}

	opener := &stubOpener{target: map[string]ProfileTarget{"douyu": {Platform: "douyu", RoomID: "1"}}}
	svc, comp := newSvc(t, opener)
	_ = comp.Activate(&fakeGateway{result: platform.FetchPage{}})
	if _, err := svc.Social(context.Background(), VideosParams{InstanceID: "douyu"}); err == nil ||
		!strings.Contains(err.Error(), "暂不支持") {
		t.Errorf("无 social 平台应报错,得到 %v", err)
	}
}

func TestSocialDetailRoutes(t *testing.T) {
	cases := []struct {
		ns          string
		wantChannel string
		item        platform.Item
		checkInfo   func(*testing.T, map[string]string)
	}{
		{
			ns:          "xhs",
			wantChannel: "xhs:note_detail",
			item: platform.Item{
				ID:        "xhs-note-n100",
				Title:     "标题",
				URL:       platform.Str("https://www.xiaohongshu.com/explore/n100?xsec_token=t1"),
				XsecToken: platform.Str("t1"),
			},
			checkInfo: func(t *testing.T, info map[string]string) {
				if info["noteId"] != "n100" || info["xsecToken"] != "t1" {
					t.Errorf("xhs info = %+v", info)
				}
			},
		},
		{
			ns:          "weibo",
			wantChannel: "weibo:detail",
			item: platform.Item{
				ID:    "weibo-5001",
				Title: "微博",
				URL:   platform.Str("https://weibo.com/12345/Pabc123"),
			},
			checkInfo: func(t *testing.T, info map[string]string) {
				if info["id"] != "Pabc123" {
					t.Errorf("weibo info = %+v", info)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.ns, func(t *testing.T) {
			opener := &stubOpener{target: map[string]ProfileTarget{"p": {Platform: tc.ns, UID: "u1"}}}
			svc, comp := newSvc(t, opener)
			gw := &fakeGateway{
				result: platform.FetchResult{Items: []platform.Item{{
					ID:      tc.item.ID,
					Title:   tc.item.Title,
					Content: platform.Str("完整详情正文"),
				}}},
			}
			if err := comp.Activate(gw); err != nil {
				t.Fatal(err)
			}
			got, err := svc.SocialDetail(context.Background(), SocialDetailParams{InstanceID: "p", Item: tc.item})
			if err != nil {
				t.Fatal(err)
			}
			var payload struct {
				Channel string            `json:"channel"`
				Info    map[string]string `json:"info"`
			}
			_ = json.Unmarshal(gw.params, &payload)
			if gw.op != tc.ns+".fetch" || payload.Channel != tc.wantChannel {
				t.Errorf("op=%q channel=%q", gw.op, payload.Channel)
			}
			tc.checkInfo(t, payload.Info)
			if got.Content == nil || *got.Content != "完整详情正文" {
				t.Errorf("got = %+v", got)
			}
		})
	}

	// bili 直接透传不调网关
	opener := &stubOpener{target: map[string]ProfileTarget{"b": {Platform: "bili", UID: "42"}}}
	svc, _ := newSvc(t, opener)
	got, err := svc.SocialDetail(context.Background(), SocialDetailParams{
		InstanceID: "b",
		Item:       platform.Item{ID: "bili-dyn-1", Content: platform.Str("原文")},
	})
	if err != nil || got.Content == nil || *got.Content != "原文" {
		t.Errorf("bili detail = %+v, %v", got, err)
	}
}

func TestDouyinVideosFiltersNotesFromUnifiedCache(t *testing.T) {
	opener := &stubOpener{target: map[string]ProfileTarget{
		"p": {Platform: "douyin", UID: "MS4w_unified"},
	}}
	svc, comp := newSvc(t, opener)
	gw := &fakeGateway{result: platform.FetchPage{Items: []platform.Item{
		{ID: "douyin:video:1", Kind: platform.KindSocial, Title: "视频1", HasVideo: platform.Bool(true), Video: platform.Str("https://v/1.mp4")},
		{ID: "douyin:note:2", Kind: platform.KindSocial, Title: "图文2", Images: []platform.SocialImage{{URL: "https://img/2.jpg"}}},
	}}}
	if err := comp.Activate(gw); err != nil {
		t.Fatal(err)
	}
	vRes, err := svc.Videos(context.Background(), VideosParams{InstanceID: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vRes.Items) != 1 || vRes.Items[0].ID != "douyin:video:1" {
		t.Fatalf("Videos 应过滤纯图文作品, got %+v", vRes.Items)
	}
	sRes, err := svc.Social(context.Background(), VideosParams{InstanceID: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if len(sRes.Items) != 2 {
		t.Fatalf("Social 应保留全部视频与图文, got %d", len(sRes.Items))
	}
}
