// 抖音个人投稿与视频流解析单元测试（离线 httptest / fakeBrowser）。

package douyin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"mygo-host/platform"
)

func withUserVideoServers(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	oldLive, oldPost, oldDetail := liveBase, userPostAPI, videoDetailAPI
	liveBase = srv.URL
	userPostAPI = srv.URL + "/aweme/v1/web/aweme/post/"
	videoDetailAPI = srv.URL + "/aweme/v1/web/aweme/detail/"
	t.Cleanup(func() {
		liveBase, userPostAPI, videoDetailAPI = oldLive, oldPost, oldDetail
	})
}

func samplePostJSON() string {
	return `{
		"status_code": 0,
		"has_more": 1,
		"max_cursor": 1700000123000,
		"aweme_list": [
			{
				"aweme_id": "7345678901234567890",
				"desc": "第一行标题\n#测试",
				"create_time": 1700000000,
				"author": {
					"nickname": "创作者A",
					"sec_uid": "MS4wLjABAAAA_A",
					"avatar_thumb": {"url_list": ["https://p.douyinpic.com/a.jpg"]}
				},
				"statistics": {"digg_count": 12500, "comment_count": 340},
				"video": {
					"duration": 65000,
					"cover": {"url_list": ["https://p.douyinpic.com/c1.jpg"]},
					"bit_rate": [
						{"gear_name": "h265_1080", "bit_rate": 2500000, "is_h265": 1, "play_addr": {"width": 1080, "height": 1920, "url_list": ["https://v26-web.douyinvod.com/hevc1080.mp4"]}},
						{"gear_name": "avc_720", "bit_rate": 1200000, "is_h265": 0, "play_addr": {"width": 720, "height": 1280, "url_list": ["https://v26-web.douyinvod.com/avc720.mp4"]}},
						{"gear_name": "avc_1080_low", "bit_rate": 1800000, "is_h265": 0, "play_addr": {"width": 1080, "height": 1920, "url_list": ["https://v26-web.douyinvod.com/avc1080_low.mp4"]}},
						{"gear_name": "avc_1080_high", "bit_rate": 2200000, "is_h265": 0, "play_addr": {"width": 1080, "height": 1920, "url_list": ["https://v26-web.douyinvod.com/avc1080_high.mp4"]}}
					]
				}
			},
			{
				"aweme_id": "7345678901234567891",
				"desc": "纯图文无视频流",
				"create_time": 1700000001,
				"duration": 0,
				"video": {}
			}
		]
	}`
}

func TestUserVideoChannelHTTPAndCache(t *testing.T) {
	resetState()
	t.Cleanup(resetState)

	var seenCursor []string
	var detailCalls int
	withUserVideoServers(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Add("Set-Cookie", "ttwid=warm; Path=/")
		case "/aweme/v1/web/aweme/post/":
			c := r.URL.Query().Get("max_cursor")
			seenCursor = append(seenCursor, c)
			if c == "1700000123000" {
				_, _ = w.Write([]byte(`{"status_code":0,"has_more":0,"max_cursor":0,"aweme_list":[]}`))
				return
			}
			_, _ = w.Write([]byte(samplePostJSON()))
		case "/aweme/v1/web/aweme/detail/":
			detailCalls++
			_, _ = w.Write([]byte(`{"status_code":0,"aweme_detail":{"aweme_id":"999","desc":"回源","video":{"play_addr":{"url_list":["https://v26-web.douyinvod.com/fallback.mp4"]}}}}`))
		default:
			http.NotFound(w, r)
		}
	})

	sc := testContext()
	ch := userVideoChannel(sc)
	src := ch.GetSource(platform.SourceInfo{"secUid": "MS4wLjABAAAA_A"})
	first, err := src.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 1 {
		t.Fatalf("应跳过纯图文, got %d items", len(first.Items))
	}
	item := first.Items[0]
	if item.ID != "douyin:video:7345678901234567890" || item.Title != "第一行标题 #测试" ||
		item.URL == nil || *item.URL != "https://www.douyin.com/video/7345678901234567890" {
		t.Errorf("item = %+v", item)
	}
	if item.DurationSec == nil || *item.DurationSec != 65 || item.Duration == nil || *item.Duration != 65 {
		t.Errorf("duration = %v/%v", item.DurationSec, item.Duration)
	}
	if item.Summary == nil || *item.Summary != "1.2万 赞 · 340 评论" {
		t.Errorf("summary = %q", derefStr(item.Summary))
	}
	if first.HasMore == nil || !*first.HasMore || first.Cursor == nil || *first.Cursor != "1700000123000" {
		t.Errorf("pagination = hasMore=%v cursor=%v", first.HasMore, first.Cursor)
	}

	// 游标翻页
	ps := src.(platform.PageableSource)
	second, err := ps.FetchMore(context.Background(), *first.Cursor, len(first.Items))
	if err != nil {
		t.Fatal(err)
	}
	if second.HasMore == nil || *second.HasMore {
		t.Errorf("第二页应无更多: %+v", second)
	}
	if len(seenCursor) != 2 || seenCursor[0] != "0" || seenCursor[1] != "1700000123000" {
		t.Errorf("cursors = %v", seenCursor)
	}

	// ResolveVideoPlay 命中列表流缓存：优先 AVC 且按码率降序、同档位去重、保留 referer。
	pb := newPlayback(sc)
	playRes, err := pb.ResolveVideoPlay(context.Background(), "7345678901234567890", nil)
	if err != nil {
		t.Fatal(err)
	}
	if detailCalls != 0 {
		t.Errorf("命中缓存不应再请求 detail API, detailCalls=%d", detailCalls)
	}
	streams := playRes.Streams
	if len(streams) != 2 || streams[0].URL != "https://v26-web.douyinvod.com/avc1080_high.mp4" ||
		streams[1].URL != "https://v26-web.douyinvod.com/avc720.mp4" {
		t.Fatalf("streams = %+v", streams)
	}
	if streams[0].Headers["referer"] != "https://www.douyin.com/" {
		t.Errorf("headers = %+v", streams[0].Headers)
	}

	// 未命中缓存走 detail API
	fallbackRes, err := pb.ResolveVideoPlay(context.Background(), "999", nil)
	if err != nil {
		t.Fatal(err)
	}
	fallback := fallbackRes.Streams
	if detailCalls != 1 || len(fallback) != 1 || fallback[0].URL != "https://v26-web.douyinvod.com/fallback.mp4" {
		t.Errorf("detail fallback = %+v (calls=%d)", fallback, detailCalls)
	}
}

func TestUserVideoHTTPModeDoesNotFallbackToBrowser(t *testing.T) {
	resetState()
	t.Cleanup(resetState)

	withUserVideoServers(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Add("Set-Cookie", "ttwid=warm; Path=/")
			return
		}
		w.WriteHeader(http.StatusOK) // 模拟 HTTP 空包风控
	})

	fb := &fakeBrowser{
		cookies: map[string]string{"sessionid": "ok"},
		captured: []platform.CapturedResponse{{
			URL:  "https://www.douyin.com/aweme/v1/web/aweme/post/?sec_user_id=MS4w",
			Body: samplePostJSON(),
		}},
	}
	sc := testContext()
	sc.Browser = fb
	// 默认 http 方案遇空包直接报错，不再回退浏览器载具
	if _, err := userVideoChannel(sc).GetSource(platform.SourceInfo{"secUid": "MS4w"}).Fetch(context.Background()); err == nil {
		t.Fatal("http 方案空包应直接报错")
	}
	if fb.captureCalls != 0 {
		t.Fatalf("http 方案不应回退调用浏览器, captureCalls=%d", fb.captureCalls)
	}
}

func TestUserVideoBrowserModeStrictAndSession(t *testing.T) {
	resetState()
	t.Cleanup(resetState)

	var postHTTPCalls, detailHTTPCalls int
	withUserVideoServers(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/aweme/v1/web/aweme/post/" {
			postHTTPCalls++
		}
		if r.URL.Path == "/aweme/v1/web/aweme/detail/" {
			detailHTTPCalls++
		}
		w.WriteHeader(http.StatusInternalServerError)
	})

	settings := platform.NewSettings(nil)
	if err := settings.SetPlatformFetchMode("douyin", platform.FetchModeBrowser); err != nil {
		t.Fatal(err)
	}

	// 1. 无 sessionKey 走一次性浏览器捕获
	fbOnce := &fakeBrowser{
		cookies: map[string]string{"sessionid": "ok"},
		captured: []platform.CapturedResponse{{
			URL:  "https://www.douyin.com/aweme/v1/web/aweme/post/?sec_user_id=MS4w",
			Body: samplePostJSON(),
		}},
	}
	scOnce := testContext()
	scOnce.Browser = fbOnce
	scOnce.Settings = settings
	onceRes, err := userVideoChannel(scOnce).GetSource(platform.SourceInfo{"secUid": "MS4w"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(onceRes.Items) != 1 || fbOnce.captureCalls != 1 || fbOnce.closeCalls != 1 || postHTTPCalls != 0 {
		t.Fatalf("browser 一次性捕获异常: items=%d capture=%d close=%d http=%d",
			len(onceRes.Items), fbOnce.captureCalls, fbOnce.closeCalls, postHTTPCalls)
	}

	// 2. 携带 sessionKey 走 BrowserSession 连续滚动翻页 + 见底关页 + 视频流详情严格走浏览器
	secondResp := `{
		"status_code": 0,
		"has_more": 0,
		"max_cursor": 0,
		"aweme_list": [{
			"aweme_id": "7345678901234567999",
			"desc": "第二页视频",
			"create_time": 1700000100,
			"video": {
				"duration": 20000,
				"cover": {"url_list": ["https://p.douyinpic.com/c2.jpg"]},
				"bit_rate": [{"gear_name": "avc_720", "bit_rate": 1000000, "is_h265": 0, "play_addr": {"width": 720, "height": 1280, "url_list": ["https://v26-web.douyinvod.com/p2.mp4"]}}]
			}
		}]
	}`

	fb := &fakeSessionBrowser{
		fakeBrowser: &fakeBrowser{
			cookies: map[string]string{"sessionid": "ok"},
			captured: []platform.CapturedResponse{{
				URL:  "https://www.douyin.com/aweme/v1/web/aweme/post/?sec_user_id=MS4w",
				Body: samplePostJSON(),
			}},
			scrollQueue: [][]platform.CapturedResponse{{
				{
					URL:  "https://www.douyin.com/aweme/v1/web/aweme/post/?sec_user_id=MS4w&max_cursor=1700000123000",
					Body: secondResp,
				},
			}},
		},
	}

	sc := testContext()
	sc.Browser = fb
	sc.Settings = settings
	src := userVideoChannel(sc).GetSource(platform.SourceInfo{
		"secUid":     "MS4w",
		"sessionKey": "profile:profile-dy-1",
	})
	first, err := src.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 1 || first.HasMore == nil || !*first.HasMore ||
		first.Cursor == nil || *first.Cursor != "browser:1" || postHTTPCalls != 0 {
		t.Fatalf("first = items:%d hasMore:%v cursor:%v http=%d", len(first.Items), first.HasMore, first.Cursor, postHTTPCalls)
	}
	if len(fb.sessionCalls) != 1 {
		t.Fatalf("sessionCalls = %d, want 1", len(fb.sessionCalls))
	}

	second, err := src.(platform.PageableSource).FetchMore(context.Background(), *first.Cursor, len(first.Items))
	if err != nil {
		t.Fatal(err)
	}
	if postHTTPCalls != 0 {
		t.Fatalf("browser 方案不应请求 HTTP post, postHTTPCalls=%d", postHTTPCalls)
	}
	if len(second.Items) != 1 || second.Items[0].ID != "douyin:video:7345678901234567999" ||
		second.HasMore == nil || *second.HasMore || second.Cursor != nil {
		t.Fatalf("second = %+v", second)
	}
	if len(fb.closedSessions) != 1 || fb.closedSessions[0] != "profile:profile-dy-1" {
		t.Fatalf("见底应关闭会话, closedSessions=%v", fb.closedSessions)
	}

	// 未命中缓存的视频详情也严格走浏览器，不打 HTTP detail API
	fb.captured = []platform.CapturedResponse{{
		URL:  "https://www.douyin.com/aweme/v1/web/aweme/detail/?aweme_id=888",
		Body: `{"status_code":0,"aweme_detail":{"aweme_id":"888","desc":"浏览器详情","video":{"play_addr":{"url_list":["https://v26-web.douyinvod.com/bdetail.mp4"]}}}}`,
	}}
	playRes, err := newPlayback(sc).ResolveVideoPlay(context.Background(), "888", nil)
	if err != nil || detailHTTPCalls != 0 || len(playRes.Streams) != 1 ||
		playRes.Streams[0].URL != "https://v26-web.douyinvod.com/bdetail.mp4" {
		t.Fatalf("detail = %+v, err=%v, detailHTTPCalls=%d", playRes, err, detailHTTPCalls)
	}

	// 验证会话页被淘汰后重导航恢复
	resetState()
	fb2 := &fakeSessionBrowser{
		fakeBrowser: &fakeBrowser{
			cookies: map[string]string{"sessionid": "ok"},
			navQueue: [][]platform.CapturedResponse{
				{{URL: "https://www.douyin.com/aweme/v1/web/aweme/post/?sec_user_id=MS4w", Body: samplePostJSON()}},
				{{URL: "https://www.douyin.com/aweme/v1/web/aweme/post/?sec_user_id=MS4w", Body: samplePostJSON()}},
			},
			scrollQueue: [][]platform.CapturedResponse{{
				{URL: "https://www.douyin.com/aweme/v1/web/aweme/post/?sec_user_id=MS4w&max_cursor=2", Body: secondResp},
			}},
		},
	}
	checks := 0
	fb2.onLocation = func() any {
		checks++
		if checks == 1 {
			return `{"origin":"null","pathname":"blank","scrollHeight":0}`
		}
		return `{"origin":"https://www.douyin.com","pathname":"/user/MS4w","scrollHeight":1200}`
	}
	sc2 := testContext()
	sc2.Browser = fb2
	sc2.Settings = settings
	src2 := userVideoChannel(sc2).GetSource(platform.SourceInfo{"secUid": "MS4w", "sessionKey": "profile:profile-dy-2"})
	f2, err := src2.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	s2, err := src2.(platform.PageableSource).FetchMore(context.Background(), *f2.Cursor, len(f2.Items))
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.Items) != 1 || len(fb2.closedSessions) != 1 {
		t.Fatalf("重导航恢复后结果异常: items=%d closed=%v", len(s2.Items), fb2.closedSessions)
	}
}

func TestUserSocialChannelVideosImagesAndMusic(t *testing.T) {
	resetState()
	t.Cleanup(resetState)

	socialResp := `{
		"status_code": 0,
		"has_more": 0,
		"max_cursor": 0,
		"aweme_list": [
			{
				"aweme_id": "7400001",
				"aweme_type": 0,
				"desc": "测试视频作品\n第二行简介",
				"create_time": 1700000010,
				"author": {
					"nickname": "创作者A",
					"sec_uid": "MS4w_DY",
					"avatar_thumb": {"url_list": ["https://p3-pc.douyinpic.com/avatar.jpg"]}
				},
				"statistics": {"digg_count": 321, "comment_count": 12, "share_count": 5},
				"video": {
					"duration": 15000,
					"width": 720,
					"height": 1280,
					"cover": {"url_list": ["http://p3-pc.douyinpic.com/vcover.jpg"]},
					"bit_rate": [
						{"gear_name": "avc_720", "bit_rate": 1000000, "is_h265": 0, "play_addr": {"width": 720, "height": 1280, "url_list": ["https://v26-web.douyinvod.com/sv1.mp4"]}}
					]
				}
			},
			{
				"aweme_id": "7400002",
				"aweme_type": 68,
				"desc": "图文笔记带配乐和实况",
				"create_time": 1700000020,
				"author": {
					"nickname": "创作者A",
					"sec_uid": "MS4w_DY"
				},
				"statistics": {"digg_count": 88, "comment_count": 9, "share_count": 4},
				"images": [
					{
						"url_list": ["http://p3-pc.douyinpic.com/img1.jpg"],
						"width": 1080,
						"height": 1440,
						"video": {
							"bit_rate": [
								{"gear_name": "avc_720", "bit_rate": 800000, "is_h265": 0, "play_addr": {"url_list": ["https://v26-web.douyinvod.com/live_slide.mp4"]}}
							]
						}
					},
					{
						"url_list": ["https://p3-pc.douyinpic.com/img2.jpg"],
						"width": 1080,
						"height": 1080
					}
				],
				"music": {
					"title": "晴天",
					"author": "背景音",
					"play_url": {"url_list": ["http://sf3-cdn-tos.douyinvod.com/bgm.mp3"]}
				}
			}
		]
	}`

	withUserVideoServers(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Add("Set-Cookie", "ttwid=warm; Path=/")
		case "/aweme/v1/web/aweme/post/":
			_, _ = w.Write([]byte(socialResp))
		default:
			http.NotFound(w, r)
		}
	})

	sc := testContext()
	ch := userSocialChannel(sc)
	res, err := ch.GetSource(platform.SourceInfo{"secUid": "MS4w_DY"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(res.Items))
	}

	v := res.Items[0]
	if v.Kind != platform.KindSocial || v.ID != "douyin:video:7400001" ||
		v.Video == nil || *v.Video != "https://v26-web.douyinvod.com/sv1.mp4" ||
		v.HasVideo == nil || !*v.HasVideo {
		t.Errorf("video item = %+v", v)
	}
	if len(v.Images) != 1 || v.Images[0].URL != "https://p3-pc.douyinpic.com/vcover.jpg" ||
		v.Images[0].Width == nil || *v.Images[0].Width != 720 || v.Images[0].Height == nil || *v.Images[0].Height != 1280 {
		t.Errorf("video cover images = %+v", v.Images)
	}

	note := res.Items[1]
	if note.Kind != platform.KindSocial || note.ID != "douyin:note:7400002" ||
		note.URL == nil || *note.URL != "https://www.douyin.com/note/7400002" {
		t.Errorf("note item = %+v", note)
	}
	if len(note.Images) != 2 || note.Images[0].URL != "https://p3-pc.douyinpic.com/img1.jpg" ||
		note.Images[0].LiveVideo == nil || *note.Images[0].LiveVideo != "https://v26-web.douyinvod.com/live_slide.mp4" {
		t.Errorf("note images = %+v", note.Images)
	}
	if note.Audio == nil || *note.Audio != "https://sf3-cdn-tos.douyinvod.com/bgm.mp3" ||
		note.AudioTitle == nil || *note.AudioTitle != "晴天 - 背景音" {
		t.Errorf("note music = audio:%v title:%v", note.Audio, note.AudioTitle)
	}
	if note.Likes == nil || *note.Likes != 88 || note.Replies == nil || *note.Replies != 9 || note.Reposts == nil || *note.Reposts != 4 {
		t.Errorf("note stats = %v/%v/%v", note.Likes, note.Replies, note.Reposts)
	}
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
