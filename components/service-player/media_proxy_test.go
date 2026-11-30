// mediaProxy 单元测试：仅代理带请求头的渐进式媒体流、保留 Range/Referer、拦截未知 token。

package player

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"mygo-host/platform"
)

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

	proxy := newMediaProxy()
	t.Cleanup(proxy.close)

	origHeaders := map[string]string{
		"referer":    "https://www.douyin.com/",
		"user-agent": "TestUA/1.0",
	}
	in := []platform.Stream{
		{URL: upstream.URL + "/video.mp4", Format: platform.Str("mp4"), Headers: origHeaders},
		{URL: upstream.URL + "/live.m3u8", Format: platform.Str("hls"), Headers: origHeaders},
		{URL: "", Format: platform.Str("dash"), DashManifest: platform.Str("<MPD/>"), Headers: origHeaders},
	}
	out := proxy.wrapStreams(in)

	// 原切片不得被原地改写
	if in[0].URL != upstream.URL+"/video.mp4" || len(in[0].Headers) != 2 {
		t.Fatalf("原 streams 被意外修改: %+v", in[0])
	}
	// HLS 与 DASH 原样透传
	if out[1].URL != upstream.URL+"/live.m3u8" || out[2].DashManifest == nil || *out[2].DashManifest != "<MPD/>" {
		t.Fatalf("HLS/DASH 不应被代理改写: %+v", out[1:])
	}
	// MP4 被改写到本机代理且清空 Headers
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

	// 非法 token 返回 404
	badResp, err := http.Get(proxy.baseURL + "/s/nonexistent")
	if err != nil {
		t.Fatal(err)
	}
	_ = badResp.Body.Close()
	if badResp.StatusCode != http.StatusNotFound {
		t.Errorf("未知 token status=%d, want 404", badResp.StatusCode)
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

	proxy := newMediaProxy()
	t.Cleanup(proxy.close)

	wrapped := proxy.wrapStreams([]platform.Stream{{
		URL:    srv.URL + "/start",
		Format: platform.Str("mp4"),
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
