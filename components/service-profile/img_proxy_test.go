// profile 媒体代理封装测试：验证 AttachMediaProxy / ImageProxyOf 与 ProfileTarget 包装。

package profile

import (
	"strings"
	"testing"

	"mygo-host/platform"
)

func TestWrapTargetMediaAndProxySharing(t *testing.T) {
	proxy := platform.NewMediaProxy()
	t.Cleanup(proxy.Close)

	svc, _ := newSvc(t, &stubOpener{})
	AttachMediaProxy(svc, proxy)
	if ImageProxyOf(svc) != proxy {
		t.Fatal("ImageProxyOf 应返回注入的共享代理")
	}

	raw := ProfileTarget{
		Platform:  "weibo",
		Name:      "博主",
		Avatar:    "http://tvax1.sinaimg.cn/avatar.jpg",
		LiveCover: "https://wx1.sinaimg.cn/cover.jpg",
	}
	wrapped := wrapTargetMedia(ImageProxyOf(svc), raw)
	if !strings.HasPrefix(wrapped.Avatar, "http://127.0.0.1:") || !strings.HasPrefix(wrapped.LiveCover, "http://127.0.0.1:") {
		t.Fatalf("wrapped = %+v", wrapped)
	}
	if raw.Avatar != "http://tvax1.sinaimg.cn/avatar.jpg" {
		t.Error("原 ProfileTarget 不得被原地修改")
	}
}
