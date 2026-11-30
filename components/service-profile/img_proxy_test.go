// imageProxy 单元测试：仅代理 sinaimg.cn、同 URL 复用 token、转发带微博 Referer、未知 token 404。

package profile

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mygo-host/platform"
)

func TestIsSinaImgURLAndTokenReuse(t *testing.T) {
	if !isSinaImgURL("https://tvax1.sinaimg.cn/a.jpg") || !isSinaImgURL("http://wx3.sinaimg.cn/large/b.jpg") {
		t.Error("应识别 sinaimg.cn 域名")
	}
	if isSinaImgURL("https://i0.hdslb.com/a.jpg") || isSinaImgURL("https://sns-webpic.xhscdn.com/c.jpg") {
		t.Error("非 sinaimg.cn 不应命中代理")
	}

	proxy := newImageProxy()
	t.Cleanup(proxy.close)

	item := platform.Item{
		ID:        "w1",
		Thumbnail: platform.Str("https://tvax1.sinaimg.cn/avatar.jpg"),
		Author:    &platform.Author{Name: "博主", Avatar: platform.Str("https://tvax1.sinaimg.cn/avatar.jpg")},
		Images: []platform.SocialImage{
			{URL: "http://wx1.sinaimg.cn/1.jpg"},
			{URL: "https://i0.hdslb.com/2.jpg"},
		},
	}
	wrapped := proxy.wrapItem(item)
	if !strings.HasPrefix(*wrapped.Thumbnail, "http://127.0.0.1:") || *wrapped.Thumbnail != *wrapped.Author.Avatar {
		t.Fatalf("同 sinaimg URL 应复用代理 token: thumb=%s avatar=%s", *wrapped.Thumbnail, *wrapped.Author.Avatar)
	}
	if !strings.HasPrefix(wrapped.Images[0].URL, "http://127.0.0.1:") || wrapped.Images[1].URL != "https://i0.hdslb.com/2.jpg" {
		t.Errorf("images = %+v", wrapped.Images)
	}
	// 原对象不被原地修改
	if *item.Thumbnail != "https://tvax1.sinaimg.cn/avatar.jpg" {
		t.Errorf("原 item 被意外改写: %s", *item.Thumbnail)
	}
}

func TestImageProxyForwardsReferer(t *testing.T) {
	var seenReferer string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenReferer = r.Header.Get("Referer")
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("IMG"))
	}))
	t.Cleanup(upstream.Close)

	proxy := newImageProxy()
	t.Cleanup(proxy.close)

	if err := proxy.ensureStartedLocked(); err != nil {
		t.Fatal(err)
	}
	proxy.entries["tok123"] = imgProxyEntry{target: upstream.URL + "/a.jpg", expiresAt: proxy.now().Add(imgProxyTTL)}

	resp, err := http.Get(proxy.baseURL + "/i/tok123")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "IMG" || seenReferer != "https://weibo.com/" {
		t.Errorf("status=%d body=%q referer=%q", resp.StatusCode, string(body), seenReferer)
	}

	badResp, err := http.Get(proxy.baseURL + "/i/unknown")
	if err != nil {
		t.Fatal(err)
	}
	_ = badResp.Body.Close()
	if badResp.StatusCode != http.StatusNotFound {
		t.Errorf("未知 token status=%d, want 404", badResp.StatusCode)
	}
}
