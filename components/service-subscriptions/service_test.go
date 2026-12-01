package subscriptions

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"mygo-host/components/service-profile"
	"mygo-host/platform"
)

type fakeOpener struct {
	opened []profile.ProfileTarget
}

func (o *fakeOpener) OpenProfile(_ string, target profile.ProfileTarget) error {
	o.opened = append(o.opened, target)
	return nil
}

func (o *fakeOpener) ProfileTarget(string) (profile.ProfileTarget, bool) {
	return profile.ProfileTarget{}, false
}

type fakeGateway struct {
	mu      sync.Mutex
	calls   []string
	handler func(op string, channel string, info platform.SourceInfo) (any, error)
}

func (g *fakeGateway) Register(platform.Spec) error { return nil }

func (g *fakeGateway) Call(_ context.Context, op string, params json.RawMessage) (any, error) {
	var p struct {
		Channel string              `json:"channel"`
		Info    platform.SourceInfo `json:"info"`
	}
	_ = json.Unmarshal(params, &p)
	g.mu.Lock()
	g.calls = append(g.calls, op+":"+p.Channel)
	g.mu.Unlock()
	return g.handler(op, p.Channel, p.Info)
}

func statusPtr(s platform.LiveStatus) *platform.LiveStatus { return &s }

func TestParseManualAndIdentity(t *testing.T) {
	cases := []struct {
		ns     string
		input  string
		wantID string
		wantK  string
	}{
		{"bili", "https://live.bilibili.com/21452505?from=search", "21452505", "bili:room:21452505"},
		{"bili", "https://space.bilibili.com/123456", "123456", "bili:uid:123456"},
		{"douyu", "https://www.douyu.com/99999", "99999", "douyu:99999"},
		{"huya", "https://www.huya.com/kpl", "kpl", "huya:kpl"},
		{"twitch", "https://www.twitch.tv/Shroud", "shroud", "twitch:shroud"},
		{"youtube", "https://www.youtube.com/channel/UC12345678901234567890ab", "UC12345678901234567890ab", "youtube:UC12345678901234567890ab"},
		{"douyin", "https://live.douyin.com/6753235366", "6753235366", "douyin:room:6753235366"},
		{"douyin", "https://www.douyin.com/user/MS4wLjABAAAA_TEST", "MS4wLjABAAAA_TEST", "douyin:MS4wLjABAAAA_TEST"},
		{"weibo", "https://weibo.com/u/1234567890", "1234567890", "weibo:1234567890"},
		{"xhs", "https://www.xiaohongshu.com/user/profile/0123456789abcdef01234567", "0123456789abcdef01234567", "xhs:0123456789abcdef01234567"},
	}
	for _, tc := range cases {
		e, err := parseManual(tc.ns, tc.input, "")
		if err != nil {
			t.Fatalf("parseManual(%s, %q) err = %v", tc.ns, tc.input, err)
		}
		if e.Key != tc.wantK || (e.RoomID != tc.wantID && e.UID != tc.wantID) {
			t.Errorf("parseManual(%s) = %+v, want key=%s id=%s", tc.ns, e, tc.wantK, tc.wantID)
		}
	}
	if _, err := parseManual("bili", "not-a-room-id", ""); err == nil {
		t.Error("invalid bili input should fail")
	}
}

type memSubDB struct {
	mu   sync.Mutex
	rows map[string][]any
}

func newMemSubDB() *memSubDB { return &memSubDB{rows: map[string][]any{}} }

func (m *memSubDB) Query(_ context.Context, sql string, _ ...any) (platform.SQLRows, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if strings.Contains(sql, "FROM subscriptions") {
		out := make([][]any, 0, len(m.rows))
		for _, r := range m.rows {
			out = append(out, r)
		}
		return platform.SQLRows{Values: out}, nil
	}
	return platform.SQLRows{}, nil
}

func (m *memSubDB) Execute(_ context.Context, sql string, args ...any) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if strings.Contains(sql, "INSERT OR REPLACE INTO subscriptions") && len(args) >= 17 {
		cp := make([]any, 17)
		copy(cp, args[:17])
		m.rows[platform.SQLString(args[0])] = cp
		return 1, nil
	}
	if strings.Contains(sql, "DELETE FROM subscriptions") && len(args) >= 1 {
		delete(m.rows, platform.SQLString(args[0]))
		return 1, nil
	}
	return 0, nil
}

func (m *memSubDB) Transaction(ctx context.Context, stmts []platform.SQLStatement) error {
	for _, s := range stmts {
		if _, err := m.Execute(ctx, s.SQL, s.Args...); err != nil {
			return err
		}
	}
	return nil
}

func (m *memSubDB) KVGet(context.Context, string) (string, bool, error) { return "", false, nil }
func (m *memSubDB) KVSet(context.Context, string, string) error        { return nil }
func (m *memSubDB) KVDelete(context.Context, string) error             { return nil }
func (m *memSubDB) SizeBytes() int64                                   { return 0 }
func (m *memSubDB) Vacuum(context.Context) error                       { return nil }
func (m *memSubDB) Close() error                                       { return nil }

func TestStoreDedupMergeAndReload(t *testing.T) {
	db := newMemSubDB()
	var emitted int
	svc, _, err := NewService(db, &fakeOpener{}, func([]Entity) { emitted++ })
	if err != nil {
		t.Fatal(err)
	}
	svc.now = func() int64 { return 1000 }

	first, err := svc.SubscribeManual(context.Background(), ManualParams{Platform: "douyin", Input: "6753235366"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Key != "douyin:room:6753235366" {
		t.Fatalf("first key = %q", first.Key)
	}

	// 同房号但附带 secUid 的搜索条目应合并到既有记录，保留原有 key 并补全 uid/头像
	merged, err := svc.SubscribeItem(context.Background(), SubscribeItemParams{
		Namespace: "douyin",
		Item: platform.Item{
			ID:        "dyu-1",
			Title:     "抖音用户",
			FetchedAt: 2000,
			URL:       platform.Str("https://www.douyin.com/user/MS4wLjABAAAA_MERGED"),
			RoomID:    platform.Str("6753235366"),
			Author:    &platform.Author{Name: "主播真名", Avatar: platform.Str("https://img.test/a.jpg"), Handle: platform.Str("MS4wLjABAAAA_MERGED")},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if merged.Key != first.Key || merged.UID != "MS4wLjABAAAA_MERGED" || merged.Name != "主播真名" {
		t.Fatalf("merged = %+v", merged)
	}
	if emitted < 2 {
		t.Errorf("emitted = %d, want >= 2", emitted)
	}

	// 从同一持久化库重新加载
	svc2, _, err := NewService(db, &fakeOpener{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	list, err := svc2.List(context.Background())
	if err != nil || len(list) != 1 || list[0].UID != "MS4wLjABAAAA_MERGED" {
		t.Fatalf("reloaded list = %+v, err = %v", list, err)
	}
	ok, err := svc2.Unsubscribe(context.Background(), first.Key)
	if err != nil || !ok {
		t.Fatalf("Unsubscribe = %v, %v", ok, err)
	}
	if list2, _ := svc2.List(context.Background()); len(list2) != 0 {
		t.Fatalf("list2 = %+v, want empty", list2)
	}
}

func TestRefreshMultiPlatformAndIsolation(t *testing.T) {
	opener := &fakeOpener{}
	svc, comp, err := NewService(nil, opener, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.now = func() int64 { return 5000 }

	gw := &fakeGateway{
		handler: func(op, channel string, info platform.SourceInfo) (any, error) {
			switch op {
			case "bili.fetch":
				return platform.FetchPage{Items: []platform.Item{{
					ID: "bilibili:6", Title: "B站开播标题", RoomID: platform.Str("6"),
					URL: platform.Str("https://live.bilibili.com/6"), Thumbnail: platform.Str("https://img.test/bili.jpg"),
					LiveStatus: statusPtr(platform.LiveStatusLive), Online: platform.Int(900),
					Author: &platform.Author{Name: "B站主播", Avatar: platform.Str("https://img.test/bface.jpg")},
				}}}, nil
			case "douyu.fetch":
				return nil, errors.New("douyu upstream 502")
			case "douyin.fetch":
				if info["secUid"] != "MS4wLjAB_SEC" && info["roomIds"] != "888" {
					t.Fatalf("douyin info = %+v", info)
				}
				return platform.FetchPage{Items: []platform.Item{{
					ID: "douyin:888", Title: "抖音直播间", RoomID: platform.Str("888"),
					URL: platform.Str("https://live.douyin.com/888"), LiveStatus: statusPtr(platform.LiveStatusLive),
					Online: platform.Int(450), Author: &platform.Author{Name: "抖音主播", Handle: platform.Str("MS4wLjAB_SEC")},
				}}}, nil
			case "youtube.fetch":
				return platform.FetchPage{Items: []platform.Item{{
					ID: "ylc-UC12345678901234567890ab", Title: "YT 离线", RoomID: platform.Str("UC12345678901234567890ab"),
					URL: platform.Str("https://www.youtube.com/channel/UC12345678901234567890ab"),
					LiveStatus: statusPtr(platform.LiveStatusOffline),
					Author: &platform.Author{Name: "YT频道"},
				}}}, nil
			default:
				return platform.FetchPage{}, nil
			}
		},
	}
	if err := comp.Activate(gw); err != nil {
		t.Fatal(err)
	}

	_, _ = svc.SubscribeManual(context.Background(), ManualParams{Platform: "bili", Input: "6"})
	_, _ = svc.SubscribeManual(context.Background(), ManualParams{Platform: "douyu", Input: "100"})
	_, _ = svc.SubscribeManual(context.Background(), ManualParams{Platform: "douyin", Input: "MS4wLjAB_SEC"})
	_, _ = svc.SubscribeTarget(context.Background(), EntityInput{
		Platform: "youtube", Name: "YT频道", UID: "UC12345678901234567890ab",
		RoomID: "oldVid", URL: "https://www.youtube.com/watch?v=oldVid", LiveStatus: "live",
	})
	_, _ = svc.SubscribeManual(context.Background(), ManualParams{Platform: "weibo", Input: "123456", Name: "微博大V"})

	res, err := svc.Refresh(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.LiveCount != 2 {
		t.Errorf("LiveCount = %d, want 2 (bili + douyin); items=%+v", res.LiveCount, res.Items)
	}
	if len(res.Errors) != 1 || res.Errors[0].Platform != "douyu" || !strings.Contains(res.Errors[0].Message, "502") {
		t.Errorf("Errors = %+v", res.Errors)
	}

	byKey := map[string]Entity{}
	for _, it := range res.Items {
		byKey[it.Key] = it
	}
	if dy := byKey["douyin:MS4wLjAB_SEC"]; dy.RoomID != "888" || dy.LiveStatus != "live" || dy.Name != "抖音主播" {
		t.Errorf("douyin entity = %+v", dy)
	}
	if yt := byKey["youtube:UC12345678901234567890ab"]; yt.RoomID != "" || !strings.Contains(yt.URL, "/channel/UC") || yt.LiveStatus != "offline" {
		t.Errorf("youtube offline entity = %+v", yt)
	}
	if wb := byKey["weibo:123456"]; wb.LiveStatus != "unsupported" {
		t.Errorf("weibo entity = %+v", wb)
	}
	if du := byKey["douyu:100"]; !strings.Contains(du.LastError, "502") {
		t.Errorf("douyu entity lastError = %+v", du)
	}

	if err := svc.OpenProfile(context.Background(), "bili:room:6"); err != nil {
		t.Fatal(err)
	}
	if len(opener.opened) != 1 || opener.opened[0].Platform != "bili" || opener.opened[0].RoomID != "6" {
		t.Errorf("opened = %+v", opener.opened)
	}
}
