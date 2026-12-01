// MediaProxy 单元测试：统一覆盖防盗链图片/音视频映射、Token 复用、Range 透传及重定向保头。

package platform

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestMediaProxyDomainMatchAndWrapItem(t *testing.T) {
	if _, ok := imageRefererFor("https://tvax1.sinaimg.cn/a.jpg"); !ok {
		t.Error("应识别 sinaimg.cn 域名")
	}
	if _, ok := imageRefererFor("https://p3-pc.douyinpic.com/a.jpg"); !ok {
		t.Error("应识别 douyinpic.com 域名")
	}
	if _, ok := imageRefererFor("https://i0.hdslb.com/a.jpg"); ok {
		t.Error("i0.hdslb.com 不应命中图片代理")
	}
	if _, ok := imageRefererFor("https://sns-webpic.xhscdn.com/c.jpg"); ok {
		t.Error("xhscdn.com 静态图片保持直出")
	}
	if ref, ok := mediaRefererFor("https://sns-video-bd.xhscdn.com/stream.mp4"); !ok || ref != "https://www.xiaohongshu.com/" {
		t.Errorf("xhs media referer = %q, ok=%v", ref, ok)
	}
	if ref, ok := mediaRefererFor("https://v26-web.douyinvod.com/v.mp4"); !ok || ref != "https://www.douyin.com/" {
		t.Errorf("douyin media referer = %q, ok=%v", ref, ok)
	}
	if ref, ok := mediaRefererFor("https://f.video.weibocdn.com/v.mp4"); !ok || ref != "https://weibo.com/" {
		t.Errorf("weibo media referer = %q, ok=%v", ref, ok)
	}

	proxy := NewMediaProxy()
	t.Cleanup(proxy.Close)

	item := Item{
		ID:        "w1",
		Thumbnail: Str("https://tvax1.sinaimg.cn/avatar.jpg"),
		Video:     Str("https://f.video.weibocdn.com/video.mp4"),
		Audio:     Str("https://sf3-cdn-tos.douyinvod.com/bgm.mp3"),
		Author:    &Author{Name: "博主", Avatar: Str("https://tvax1.sinaimg.cn/avatar.jpg")},
		Images: []SocialImage{
			{URL: "http://wx1.sinaimg.cn/1.jpg", LiveVideo: Str("https://livephoto.us.sinaimg.cn/1.mov")},
			{URL: "https://i0.hdslb.com/2.jpg", LiveVideo: Str("https://sns-video-bd.xhscdn.com/live.mp4")},
		},
	}
	wrapped := proxy.WrapItem(item)
	if !strings.HasPrefix(*wrapped.Thumbnail, "http://127.0.0.1:") || *wrapped.Thumbnail != *wrapped.Author.Avatar {
		t.Fatalf("同 sinaimg URL 应复用代理 token: thumb=%s avatar=%s", *wrapped.Thumbnail, *wrapped.Author.Avatar)
	}
	if wrapped.Video == nil || !strings.HasPrefix(*wrapped.Video, "http://127.0.0.1:") {
		t.Fatalf("video 应走媒体代理: %v", wrapped.Video)
	}
	if wrapped.Audio == nil || !strings.HasPrefix(*wrapped.Audio, "http://127.0.0.1:") {
		t.Fatalf("audio 应走媒体代理: %v", wrapped.Audio)
	}
	if !strings.HasPrefix(wrapped.Images[0].URL, "http://127.0.0.1:") || wrapped.Images[1].URL != "https://i0.hdslb.com/2.jpg" {
		t.Errorf("images = %+v", wrapped.Images)
	}
	if wrapped.Images[0].LiveVideo == nil || !strings.HasPrefix(*wrapped.Images[0].LiveVideo, "http://127.0.0.1:") {
		t.Errorf("weibo liveVideo 应走媒体代理: %v", wrapped.Images[0].LiveVideo)
	}
	if wrapped.Images[1].LiveVideo == nil || !strings.HasPrefix(*wrapped.Images[1].LiveVideo, "http://127.0.0.1:") {
		t.Errorf("xhs liveVideo 应走媒体代理: %v", wrapped.Images[1].LiveVideo)
	}
	if *item.Thumbnail != "https://tvax1.sinaimg.cn/avatar.jpg" || *item.Video != "https://f.video.weibocdn.com/video.mp4" {
		t.Errorf("原 item 被意外改写")
	}
}

func TestMediaProxyRangeAndFiltering(t *testing.T) {
	const bodyData = "0123456789"
	var seenReferer, seenUA, seenRange string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenReferer = r.Header.Get("Referer")
		seenUA = r.Header.Get("User-Agent")
		seenRange = r.Header.Get("Range")
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		if seenRange == "bytes=0-3" {
			w.Header().Set("Content-Range", "bytes 0-3/10")
			w.Header().Set("Content-Length", "4")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte(bodyData[:4]))
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(bodyData)))
		_, _ = w.Write([]byte(bodyData))
	}))
	t.Cleanup(upstream.Close)

	proxy := NewMediaProxy()
	t.Cleanup(proxy.Close)

	origHeaders := map[string]string{
		"referer":    "https://www.douyin.com/",
		"user-agent": "TestUA/1.0",
	}
	in := []Stream{
		{URL: upstream.URL + "/video.mp4", Format: Str("mp4"), Headers: origHeaders},
		{URL: upstream.URL + "/live.m3u8", Format: Str("hls"), Headers: origHeaders},
		{URL: "", Format: Str("dash"), DashManifest: Str("<MPD/>"), Headers: origHeaders},
	}
	out := proxy.WrapStreams(in)

	if in[0].URL != upstream.URL+"/video.mp4" || len(in[0].Headers) != 2 {
		t.Fatalf("原 streams 被意外修改: %+v", in[0])
	}
	if out[1].URL != upstream.URL+"/live.m3u8" || out[2].DashManifest == nil || *out[2].DashManifest != "<MPD/>" {
		t.Fatalf("HLS/DASH 不应被代理改写: %+v", out[1:])
	}
	if !strings.HasPrefix(out[0].URL, "http://127.0.0.1:") || !strings.Contains(out[0].URL, "/s/") || len(out[0].Headers) != 0 {
		t.Fatalf("MP4 未正确改写: %+v", out[0])
	}

	req, err := http.NewRequest(http.MethodGet, out[0].URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=0-3")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	chunk, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusPartialContent || string(chunk) != "0123" {
		t.Fatalf("status=%d chunk=%q", resp.StatusCode, string(chunk))
	}
	if seenReferer != "https://www.douyin.com/" || seenUA != "TestUA/1.0" || seenRange != "bytes=0-3" {
		t.Errorf("upstream headers referer=%q ua=%q range=%q", seenReferer, seenUA, seenRange)
	}

	for _, p := range []string{"/s/nonexistent", "/i/nonexistent"} {
		badResp, err := http.Get(proxy.baseURL + p)
		if err != nil {
			t.Fatal(err)
		}
		_ = badResp.Body.Close()
		if badResp.StatusCode != http.StatusNotFound {
			t.Errorf("未知 token %s status=%d, want 404", p, badResp.StatusCode)
		}
	}
}

func TestMediaProxyPreservesRefererAcrossRedirect(t *testing.T) {
	var seenReferer, seenUA string
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, srvURL+"/cdn.mp4", http.StatusFound)
		case "/cdn.mp4":
			seenReferer = r.Header.Get("Referer")
			seenUA = r.Header.Get("User-Agent")
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	srvURL = srv.URL
	t.Cleanup(srv.Close)

	proxy := NewMediaProxy()
	t.Cleanup(proxy.Close)

	wrapped := proxy.WrapStreams([]Stream{{
		URL:    srv.URL + "/start",
		Format: Str("mp4"),
		Headers: map[string]string{
			"referer":    "https://www.douyin.com/",
			"user-agent": "TestUA/1.0",
		},
	}})
	resp, err := http.Get(wrapped[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("status=%d body=%q", resp.StatusCode, string(body))
	}
	if seenReferer != "https://www.douyin.com/" || seenUA != "TestUA/1.0" {
		t.Errorf("redirect lost headers: referer=%q ua=%q", seenReferer, seenUA)
	}
}
