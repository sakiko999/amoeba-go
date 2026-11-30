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

func TestUserVideoBrowserFallback(t *testing.T) {
	resetState()
	t.Cleanup(resetState)

	withUserVideoServers(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Add("Set-Cookie", "ttwid=warm; Path=/")
			return
		}
		w.WriteHeader(http.StatusOK) // 模拟空包风控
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
	res, err := userVideoChannel(sc).GetSource(platform.SourceInfo{"secUid": "MS4w"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || fb.captureCalls != 1 || fb.closeCalls != 1 {
		t.Errorf("browser fallback failed: items=%d captureCalls=%d closeCalls=%d", len(res.Items), fb.captureCalls, fb.closeCalls)
	}
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
