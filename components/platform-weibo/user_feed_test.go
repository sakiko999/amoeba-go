// 微博用户动态与详情渠道单元测试：Session 预热 XSRF-TOKEN/WBPSESS、ok=-100 重热重试、weibo:detail 长文展开、浏览器兜底与登录指引。

package weibo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
								"type": "video",
								"page_pic": "http://wx1.sinaimg.cn/thumb.jpg",
								"media_info": []
							}
						}
					}, {
						"idstr": "5002",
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

	creds := platform.NewCredentials(filepath.Join(t.TempDir(), "creds.json"))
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
	if len(first.Items) != 2 || mymblogCalls != 2 {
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
		vpost.Likes == nil || *vpost.Likes != 7 {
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

func TestWeiboUserFeedBrowserFallbackAndAuthHint(t *testing.T) {
	resetWebSessionCache()
	fb := &fakeBrowser{
		responses: []platform.CapturedResponse{{
			URL:  "https://weibo.com/ajax/statuses/mymblog?uid=42",
			Body: `{"ok":1,"data":{"list":[{"idstr":"10","text_raw":"浏览器动态","user":{"id":42,"screen_name":"U"}}]}}`,
		}},
	}
	sc := &platform.ServiceContext{
		Browser: fb,
		Now:     func() int64 { return testNow },
		Logf:    func(string, ...any) {},
	}
	res, err := channels(sc)[0].GetSource(platform.SourceInfo{"uid": "42"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || res.Items[0].Title != "浏览器动态" || fb.closed != 1 {
		t.Errorf("browser fallback = %+v closed=%d", res, fb.closed)
	}

	// 无凭证且无浏览器 → 登录提示
	noAuth := &platform.ServiceContext{HTTP: platform.NewHostClient(), Now: func() int64 { return testNow }}
	if _, err := channels(noAuth)[0].GetSource(platform.SourceInfo{"uid": "42"}).Fetch(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "登录态与密钥") {
		t.Errorf("err = %v, want 登录提示", err)
	}
}
