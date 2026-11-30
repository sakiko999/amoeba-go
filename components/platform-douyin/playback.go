// douyin 播放能力:live.douyin.com/<web_rid> → 直播间取流(kind=live);
// douyin.com/video/<aweme_id> → 投稿视频取流(kind=video)。
// 弹幕:WebMSSDK 签名 + wss PushFrame(见 danmaku.go)。路由正则只用捕获组
// (RE2 兼容);extractId 取 pathname 最后一个非空段。

package douyin

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"mygo-host/platform"
)

var (
	liveRouteRe  = regexp.MustCompile(`(^|[./])live\.douyin\.com/\S+`)
	videoRouteRe = regexp.MustCompile(`(?:^|[./])douyin\.com/video/(\d+)`)
)

// newPlayback 组装 douyin 播放能力;sc 供 enter 与投稿详情取流使用。
func newPlayback(sc *platform.ServiceContext) *platform.Playback {
	return &platform.Playback{
		Platform: "douyin",
		Routes: []platform.Route{
			{
				Re:        liveRouteRe,
				Kind:      "live",
				ExtractID: extractLiveID,
			},
			{
				Re:        videoRouteRe,
				Kind:      "video",
				ExtractID: extractVideoID,
			},
		},
		ResolveLivePlay: func(ctx context.Context, id string, _ platform.ResolveInfo) ([]platform.Stream, error) {
			return resolveLiveStreams(ctx, sc, id)
		},
		ResolveVideoPlay: func(ctx context.Context, id string, _ platform.ResolveInfo) (*platform.VideoPlayResult, error) {
			return resolveVideoStreams(ctx, sc, id)
		},
		GetDanmaku: func(id string, _ platform.DanmakuInfo) platform.DanmakuStream {
			return platform.SharedDanmaku("douyin", id, "live", danmakuStream(sc, id))
		},
	}
}

func extractVideoID(raw string) (string, bool) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", false
	}
	m := videoRouteRe.FindStringSubmatch(raw)
	if len(m) < 2 {
		return "", false
	}
	return m[1], true
}

// extractLiveID 对齐 TS extractId:绝对 URL 的 pathname 末段(不解码),空段或 "-" 不命中。
func extractLiveID(raw string) (string, bool) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", false
	}
	path := strings.TrimRight(parsed.EscapedPath(), "/")
	segments := strings.Split(path, "/")
	last := segments[len(segments)-1]
	if last == "" || last == "-" {
		return "", false
	}
	return last, true
}
