// 捕获解析测试:搜索接口判定、两种响应形状、secUid 去重与字段归一
// (user_info 回落、头像 ?? 语义、nickname 末 8 位回退)。

package douyin

import (
	"context"
	"net/url"
	"testing"

	"mygo-host/platform"
)

// TestSearchClosesTabWhenContextCanceled 搜索超时(父 ctx 已取消)也必须关闭搜索页,
// 否则 target 与 renderer 会常驻到载具重启。
func TestSearchClosesTabWhenContextCanceled(t *testing.T) {
	browser := &fakeBrowser{
		cookies:  map[string]string{"sessionid": "s"},
		captured: []platform.CapturedResponse{{Body: string(fixture(t, "search_users_top.json"))}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := searchByKeyword(ctx, &platform.ServiceContext{
		Browser: browser,
		Now:     func() int64 { return testNow },
	}, "kw"); err != nil {
		t.Fatal(err)
	}
	if browser.closeCalls != 1 || browser.closeCtxErr != nil {
		t.Fatalf("closeCalls/closeCtxErr = %d/%v, want 1/nil", browser.closeCalls, browser.closeCtxErr)
	}
}

func TestIsSearchAPI(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"general", "https://www.douyin.com/aweme/v1/web/general/search/single/?keyword=x", true},
		{"discover", "https://www.douyin.com/aweme/v1/web/discover/search/single/", true},
		{"user", "https://www.douyin.com/aweme/v1/web/search/user/?keyword=x", true},
		{"apex", "https://douyin.com/aweme/v1/web/search/user/", true},
		{"profile", "https://www.douyin.com/aweme/v1/web/user/profile/other/", false},
		{"伪域名", "https://evil-douyin.com/aweme/v1/web/search/user/", false},
		{"后缀伪装", "https://douyin.com.evil.com/aweme/v1/web/search/user/", false},
		{"搜索页本身", "https://www.douyin.com/search/abc?type=user", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := url.Parse(tc.raw)
			if err != nil {
				t.Fatal(err)
			}
			if got := isSearchAPI(parsed); got != tc.want {
				t.Errorf("isSearchAPI(%q) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestParseCapturedUsersShapes(t *testing.T) {
	responses := []platform.CapturedResponse{
		{Body: string(fixture(t, "search_users_top.json"))},
		{Body: string(fixture(t, "search_users_wrapped.json"))},
	}
	hits := parseCapturedUsers(responses)
	want := []userHit{
		{secUID: "MS4wLjABAAAA1234567890abcdef", nickname: "测试用户", avatar: "https://p3.douyinpic.com/thumb.jpg", uniqueID: "test123", followers: 12345, hasFollowers: true},
		{secUID: "MS4wLjABAAAA0987654321fedcba", nickname: "21fedcba"},
		{secUID: "MS4wLjABAAAAwrapped01", nickname: "包裹用户", avatar: "https://p3.douyinpic.com/wrap.jpg", uniqueID: "wrap"},
		{secUID: "MS4wLjABAAAAnullinfo", nickname: "空信息回落"},
	}
	if len(hits) != len(want) {
		t.Fatalf("hits = %d, want %d: %+v", len(hits), len(want), hits)
	}
	for i := range want {
		if hits[i] != want[i] {
			t.Errorf("hits[%d] = %+v, want %+v", i, hits[i], want[i])
		}
	}
}

func TestParseCapturedUsersSkipsBadJSON(t *testing.T) {
	responses := []platform.CapturedResponse{
		{Body: "not json"},
		{Body: string(fixture(t, "search_users_top.json"))},
	}
	if hits := parseCapturedUsers(responses); len(hits) != 2 {
		t.Fatalf("hits = %+v", hits)
	}
}

// 接口 200 但 user_list 为空且 search_nil_info 指向 verify_check:
// 必须报「被人机验证拦截」,不能误导成「页面没触发请求」。
func TestSearchByKeywordReportsVerifyCheck(t *testing.T) {
	body := `{"status_code":0,"user_list":[],"search_nil_info":{"search_nil_type":"verify_check","search_nil_item":"verify_check","text_type":9}}`
	browser := &fakeBrowser{
		cookies:  map[string]string{"sessionid": "s"},
		captured: []platform.CapturedResponse{{URL: "https://www.douyin.com/aweme/v1/web/discover/search/", Body: body}},
	}
	_, err := searchByKeyword(context.Background(), &platform.ServiceContext{
		Browser: browser,
		Now:     func() int64 { return testNow },
	}, "周杰伦")
	if err == nil || err.Error() != verifyCheckMessage {
		t.Fatalf("err = %v, want verify_check 提示", err)
	}
	if browser.closeCalls != 1 {
		t.Errorf("closeCalls = %d, want 1", browser.closeCalls)
	}
}

// 捕获到搜索响应但确实没有用户(非 verify_check)时才报通用无结果。
func TestSearchByKeywordEmptyWithoutVerify(t *testing.T) {
	body := `{"status_code":0,"user_list":[],"search_nil_info":{"search_nil_type":"","search_nil_item":""}}`
	browser := &fakeBrowser{
		cookies:  map[string]string{"sessionid": "s"},
		captured: []platform.CapturedResponse{{Body: body}},
	}
	_, err := searchByKeyword(context.Background(), &platform.ServiceContext{
		Browser: browser, Now: func() int64 { return testNow },
	}, "不存在的人")
	if err == nil || err.Error() != noResultsMessage {
		t.Fatalf("err = %v, want noResultsMessage", err)
	}
}

func TestUserHitFromRequiresSecUID(t *testing.T) {
	if _, ok := userHitFrom(map[string]any{"nickname": "x"}); ok {
		t.Fatal("缺 sec_uid 应跳过")
	}
}

// 搜索响应若自带 live_status,直接带进 item,不额外请求。
func TestUserHitFromReadsLiveFields(t *testing.T) {
	hit, ok := userHitFrom(map[string]any{
		"sec_uid": "MS4wLjABAAAAlive", "nickname": "主播",
		"unique_id": "liveid", "live_status": float64(1),
	})
	if !ok || hit.live == nil || hit.live.status == nil || *hit.live.status != platform.LiveStatusLive {
		t.Fatalf("hit = %+v", hit)
	}
	if hit.live.webRID != "liveid" {
		t.Errorf("webRID = %q", hit.live.webRID)
	}
	if item := userItem(hit, testNow); item.RoomID == nil || *item.RoomID != "liveid" {
		t.Errorf("item roomId = %v", item.RoomID)
	}
}
