// 微博用户动态与详情渠道单元测试：Session 预热 XSRF-TOKEN/WBPSESS、ok=-100 重热重试、weibo:detail 长文展开、浏览器兜底与登录指引。

package weibo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mygo-host/platform"
)

func withWeiboFeedServer(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	resetWebSessionCache()
	t.Cleanup(resetWebSessionCache)
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	oldAPI, oldShow, oldLong, oldOrigin := weiboUserFeedAPI, weiboShowAPI, weiboLongTextAPI, weiboWebOrigin
	weiboUserFeedAPI = srv.URL + "/ajax/statuses/mymblog"
	weiboShowAPI = srv.URL + "/ajax/statuses/show"
	weiboLongTextAPI = srv.URL + "/ajax/statuses/longtext"
	weiboWebOrigin = srv.URL
	t.Cleanup(func() {
		weiboUserFeedAPI, weiboShowAPI, weiboLongTextAPI, weiboWebOrigin = oldAPI, oldShow, oldLong, oldOrigin
	})
}

func TestWeiboUserFeedWarmupPaginationAndDetail(t *testing.T) {
	var pages []string
	var seenReferer, seenCookie, seenXSRF string
	var mymblogCalls int
	withWeiboFeedServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/u/12345", "/":
			w.Header().Add("Set-Cookie", "XSRF-TOKEN=xsrf_1; Path=/")
			w.Header().Add("Set-Cookie", "WBPSESS=wbp_1; Path=/")
			_, _ = w.Write([]byte("<html>ok</html>"))
		case "/ajax/statuses/mymblog":
			mymblogCalls++
			seenReferer = r.Header.Get("Referer")
			seenCookie = r.Header.Get("Cookie")
			seenXSRF = r.Header.Get("X-XSRF-TOKEN")
			if mymblogCalls == 1 {
				// 首次返回 ok=-100，验证自动失效缓存并重新预热重试
				_, _ = w.Write([]byte(`{"ok":-100}`))
				return
			}
			p := r.URL.Query().Get("page")
			pages = append(pages, p)
			if p == "2" {
				_, _ = w.Write([]byte(`{"ok":1,"data":{"since_id":0,"list":[]}}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"ok": 1,
				"data": {
					"since_id": "998877",
					"list": [{
						"idstr": "5001",
						"mblogid": "Pabc123",
						"created_at": "Mon Nov 30 10:00:00 +0800 2026",
						"text_raw": "测试微博正文内容",
						"attitudes_count": 12,
						"reposts_count": 3,
						"comments_count": 4,
						"pic_ids": ["p1"],
						"pic_infos": {
							"p1": {
								"large": {"url": "http://wx1.sinaimg.cn/large/p1.jpg", "width": "800", "height": 600},
								"video": "//livephoto.sinaimg.cn/p1.mp4"
							}
						},
						"user": {"id": 12345, "screen_name": "博主A", "avatar_hd": "//tvax1.sinaimg.cn/a.jpg"},
						"retweeted_status": {
							"text": "转发的<a href=\"#\">富文本</a>",
							"pic_infos": [],
							"user": {"screen_name": "原作者"},
							"page_info": {
								"type": 11,
								"object_type": 0,
								"page_pic": "http://wx1.sinaimg.cn/thumb.jpg",
								"media_info": []
							}
						}
					}, {
						"idstr": "5002",
						"isLongText": true,
						"created_at": "Mon Nov 30 09:00:00 +0800 2026",
						"text_raw": "外链视频动态",
						"attitudes_count": "7",
						"pic_infos": [],
						"page_info": {
							"type": "video",
							"page_pic": "http://wx1.sinaimg.cn/vthumb.jpg",
							"media_info": []
						},
						"user": {"id": 12345, "screen_name": "博主A"}
					}, {
						"idstr": "5003",
						"created_at": "Mon Nov 30 08:00:00 +0800 2026",
						"text_raw": "空数组 page_info 动态",
						"pic_infos": [],
						"page_info": [],
						"user": {"id": 12345, "screen_name": "博主A"}
					}]
				}
			}`))
		case "/ajax/statuses/show":
			_, _ = w.Write([]byte(`{
				"ok": 1,
				"idstr": "5001",
				"mblogid": "Pabc123",
				"isLongText": true,
				"text_raw": "短截断文本",
				"user": {"id": 12345, "screen_name": "博主A"}
			}`))
		case "/ajax/statuses/longtext":
			_, _ = w.Write([]byte(`{"ok":1,"data":{"longTextContent":"完整展开后的超长微博正文"}}`))
		default:
			http.NotFound(w, r)
		}
	})

	creds := platform.NewCredentials(nil)
	if err := creds.Set("weibo", "SUB=ok; SSOLoginState=1"); err != nil {
		t.Fatal(err)
	}
	sc := &platform.ServiceContext{
		HTTP:  platform.NewHostClient(),
		Creds: creds,
		Now:   func() int64 { return testNow },
	}
	src := channels(sc)[0].GetSource(platform.SourceInfo{"uid": "12345"})
	first, err := src.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 3 || mymblogCalls != 2 {
		t.Fatalf("items=%d mymblogCalls=%d", len(first.Items), mymblogCalls)
	}
	it := first.Items[0]
	if it.Kind != platform.KindSocial || it.ID != "weibo-5001" ||
		it.URL == nil || !strings.HasSuffix(*it.URL, "/12345/Pabc123") {
		t.Errorf("item = %+v", it)
	}
	if it.Content == nil || !strings.Contains(*it.Content, "测试微博正文内容") ||
		!strings.Contains(*it.Content, "转发 @原作者: 转发的富文本") {
		t.Errorf("content = %v", it.Content)
	}
	if len(it.Images) != 1 || it.Images[0].URL != "https://wx1.sinaimg.cn/large/p1.jpg" ||
		it.Images[0].Width == nil || *it.Images[0].Width != 800 ||
		it.Images[0].LiveVideo == nil || *it.Images[0].LiveVideo != "https://livephoto.sinaimg.cn/p1.mp4" {
		t.Errorf("images = %+v", it.Images)
	}
	vpost := first.Items[1]
	if vpost.Thumbnail == nil || *vpost.Thumbnail != "https://wx1.sinaimg.cn/vthumb.jpg" ||
		vpost.Likes == nil || *vpost.Likes != 7 ||
		vpost.IsLongText == nil || !*vpost.IsLongText {
		t.Errorf("vpost = %+v", vpost)
	}
	if seenXSRF != "xsrf_1" || !strings.Contains(seenCookie, "WBPSESS=wbp_1") || !strings.HasSuffix(seenReferer, "/u/12345") {
		t.Errorf("headers xsrf=%q cookie=%q referer=%q", seenXSRF, seenCookie, seenReferer)
	}

	second, err := src.(platform.PageableSource).FetchMore(context.Background(), *first.Cursor, 1)
	if err != nil {
		t.Fatal(err)
	}
	if second.HasMore == nil || *second.HasMore || len(pages) != 2 || pages[1] != "2" {
		t.Errorf("second page = %+v pages=%v", second, pages)
	}

	// weibo:detail 长文展开
	detailRes, err := channels(sc)[1].GetSource(platform.SourceInfo{"id": "Pabc123"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(detailRes.Items) != 1 || detailRes.Items[0].Content == nil ||
		*detailRes.Items[0].Content != "完整展开后的超长微博正文" {
		t.Errorf("detail = %+v", detailRes.Items)
	}
}

func TestWeiboUserFeedStrictModeAndBrowserSession(t *testing.T) {
	resetWebSessionCache()
	weiboFeedSessions.resetAll()
	t.Cleanup(func() {
		resetWebSessionCache()
		weiboFeedSessions.resetAll()
	})

	// 1. 默认 http 方案无凭证时不回退浏览器，直接报错
	fbStrict := &fakeBrowser{
		responses: []platform.CapturedResponse{{
			URL:  "https://weibo.com/ajax/statuses/mymblog?uid=42",
			Body: `{"ok":1,"data":{"list":[{"idstr":"10","text_raw":"不应回退","user":{"id":42,"screen_name":"U"}}]}}`,
		}},
	}
	scStrict := &platform.ServiceContext{
		HTTP:    platform.NewHostClient(),
		Browser: fbStrict,
		Now:     func() int64 { return testNow },
		Logf:    func(string, ...any) {},
	}
	if _, err := channels(scStrict)[0].GetSource(platform.SourceInfo{"uid": "42"}).Fetch(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "登录态与密钥") {
		t.Fatalf("http 方案缺登录态应直接报错, err=%v", err)
	}
	if len(fbStrict.calls) != 0 {
		t.Fatalf("http 方案不应回退浏览器, calls=%v", fbStrict.calls)
	}

	// 2. browser 方案不请求 HTTP，支持一次性捕获与 BrowserSession 连续滚动翻页
	settings := platform.NewSettings(nil)
	if err := settings.SetPlatformFetchMode("weibo", platform.FetchModeBrowser); err != nil {
		t.Fatal(err)
	}

	fbOnce := &fakeBrowser{
		responses: []platform.CapturedResponse{{
			URL:  "https://weibo.com/ajax/statuses/mymblog?uid=42",
			Body: `{"ok":1,"data":{"list":[{"idstr":"10","text_raw":"浏览器动态","user":{"id":42,"screen_name":"U"}}]}}`,
		}},
	}
	scOnce := &platform.ServiceContext{
		Browser:  fbOnce,
		Settings: settings,
		Now:      func() int64 { return testNow },
		Logf:     func(string, ...any) {},
	}
	res, err := channels(scOnce)[0].GetSource(platform.SourceInfo{"uid": "42"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || res.Items[0].Title != "浏览器动态" || fbOnce.closed != 1 {
		t.Errorf("browser mode = %+v closed=%d", res, fbOnce.closed)
	}

	fbSess := &fakeSessionBrowser{
		fakeBrowser: &fakeBrowser{
			responses: []platform.CapturedResponse{{
				URL:  "https://weibo.com/ajax/statuses/mymblog?uid=42",
				Body: `{"ok":1,"data":{"since_id":"s1","list":[{"idstr":"101","text_raw":"第一页动态","user":{"id":42,"screen_name":"U"}}]}}`,
			}},
			scrollQueue: [][]platform.CapturedResponse{{
				{
					URL:  "https://weibo.com/ajax/statuses/mymblog?uid=42&page=2&since_id=s1",
					Body: `{"ok":1,"data":{"since_id":0,"list":[{"idstr":"102","text_raw":"第二页动态","user":{"id":42,"screen_name":"U"}}]}}`,
				},
			}},
		},
	}
	scSess := &platform.ServiceContext{
		Browser:  fbSess,
		Settings: settings,
		Now:      func() int64 { return testNow },
		Logf:     func(string, ...any) {},
	}
	src := channels(scSess)[0].GetSource(platform.SourceInfo{"uid": "42", "sessionKey": "profile:wb-1"})
	first, err := src.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 1 || first.HasMore == nil || !*first.HasMore ||
		first.Cursor == nil || *first.Cursor != "browser:1" {
		t.Fatalf("first = %+v", first)
	}
	second, err := src.(platform.PageableSource).FetchMore(context.Background(), *first.Cursor, len(first.Items))
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Items) != 1 || second.Items[0].ID != "weibo-102" ||
		second.HasMore == nil || *second.HasMore || second.Cursor != nil {
		t.Fatalf("second = %+v", second)
	}
	if len(fbSess.closedSessions) != 1 || fbSess.closedSessions[0] != "profile:wb-1" {
		t.Fatalf("见底应关闭会话, closedSessions=%v", fbSess.closedSessions)
	}
}

func TestWeiboVideoPlaybackListAndRetweetVideo(t *testing.T) {
	p1 := mapWeiboPost("42", weiboPost{
		IDStr: "7001",
		TextRaw: "主贴视频",
		PageInfo: []byte(`{
			"type": "video",
			"page_pic": {"url": "http://wx1.sinaimg.cn/vthumb.jpg"},
			"media_info": {
				"playback_list": [
					{"play_info": {"url": "http://f.video.weibocdn.com/hevc.mp4", "video_decoder": "hevc"}},
					{"play_info": {"url": "http://f.video.weibocdn.com/avc720.mp4", "video_decoder": "h264"}}
				]
			}
		}`),
	}, testNow)
	if p1.HasVideo == nil || !*p1.HasVideo || p1.Video == nil || *p1.Video != "https://f.video.weibocdn.com/avc720.mp4" {
		t.Fatalf("p1 video = %v", p1.Video)
	}

	p2 := mapWeiboPost("42", weiboPost{
		IDStr:   "7002",
		TextRaw: "转发一条视频微博",
		RetweetedStatus: &weiboPost{
			TextRaw: "原视频文案",
			PageInfo: []byte(`{
				"object_type": "video",
				"page_pic": "http://wx2.sinaimg.cn/rtthumb.jpg",
				"media_info": {"mp4_720p_mp4": "http://f.video.weibocdn.com/rt720.mp4"}
			}`),
		},
	}, testNow)
	if p2.HasVideo == nil || !*p2.HasVideo ||
		p2.Video == nil || *p2.Video != "https://f.video.weibocdn.com/rt720.mp4" ||
		p2.Thumbnail == nil || *p2.Thumbnail != "https://wx2.sinaimg.cn/rtthumb.jpg" {
		t.Fatalf("p2 retweet video = %+v", p2)
	}
}
