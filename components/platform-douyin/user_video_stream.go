// 抖音投稿视频流解析与缓存:bit_rate 提取(WebView2 优先 H.264 避免 HEVC 黑屏)、
// 内存流缓存(列表命中后点击播放零额外风控请求)与 aweme/detail 兜底回源。

package douyin

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"mygo-host/platform"
)

const (
	videoCacheTTLMs = 20 * 60 * 1000
	videoCacheLimit = 200
)

type awemePostResp struct {
	StatusCode any        `json:"status_code"`
	StatusMsg  any        `json:"status_msg"`
	HasMore    int        `json:"has_more"`
	MaxCursor  any        `json:"max_cursor"`
	AwemeList  []awemeRaw `json:"aweme_list"`
}

type awemeDetailResp struct {
	StatusCode  any       `json:"status_code"`
	StatusMsg   any       `json:"status_msg"`
	AwemeDetail *awemeRaw `json:"aweme_detail"`
}

type awemeRaw struct {
	AwemeID    string          `json:"aweme_id"`
	AwemeType  int             `json:"aweme_type"`
	Desc       string          `json:"desc"`
	CreateTime int64           `json:"create_time"`
	Duration   int64           `json:"duration"`
	Author     *awemeAuthor    `json:"author"`
	Video      *awemeVideo     `json:"video"`
	Images     []awemeImageRaw `json:"images"`
	Music      *awemeMusicRaw  `json:"music"`
	Statistics *awemeStats     `json:"statistics"`
}

type awemeAuthor struct {
	Nickname    string    `json:"nickname"`
	SecUID      string    `json:"sec_uid"`
	AvatarThumb *awemeURL `json:"avatar_thumb"`
}

type awemeStats struct {
	DiggCount    int64 `json:"digg_count"`
	CommentCount int64 `json:"comment_count"`
	ShareCount   int64 `json:"share_count"`
}

type awemeImageRaw struct {
	URLList []string    `json:"url_list"`
	Width   int         `json:"width"`
	Height  int         `json:"height"`
	Video   *awemeVideo `json:"video"`
}

type awemeMusicRaw struct {
	Title   string    `json:"title"`
	Author  string    `json:"author"`
	PlayURL *awemeURL `json:"play_url"`
}

type awemeVideo struct {
	Duration     int64          `json:"duration"`
	Width        int            `json:"width"`
	Height       int            `json:"height"`
	Cover        *awemeURL      `json:"cover"`
	OriginCover  *awemeURL      `json:"origin_cover"`
	DynamicCover *awemeURL      `json:"dynamic_cover"`
	PlayAddr     *awemePlayAddr `json:"play_addr"`
	BitRate      []awemeBitRate `json:"bit_rate"`
}

type awemeURL struct {
	URLList []string `json:"url_list"`
}

type awemePlayAddr struct {
	URLList []string `json:"url_list"`
	Width   int      `json:"width"`
	Height  int      `json:"height"`
}

type awemeBitRate struct {
	GearName string         `json:"gear_name"`
	BitRate  int            `json:"bit_rate"`
	IsH265   int            `json:"is_h265"`
	PlayAddr *awemePlayAddr `json:"play_addr"`
}

type videoStreamHit struct {
	streams   []platform.Stream
	expiresAt int64
}

type videoStreamCacheState struct {
	mu sync.Mutex
	m  map[string]videoStreamHit
}

var videoStreamCache = videoStreamCacheState{m: map[string]videoStreamHit{}}

func (c *videoStreamCacheState) reset() {
	c.mu.Lock()
	c.m = map[string]videoStreamHit{}
	c.mu.Unlock()
}

func (c *videoStreamCacheState) get(awemeID string, now int64) []platform.Stream {
	c.mu.Lock()
	defer c.mu.Unlock()
	hit, ok := c.m[awemeID]
	if !ok || now > hit.expiresAt {
		delete(c.m, awemeID)
		return nil
	}
	return cloneStreams(hit.streams)
}

func (c *videoStreamCacheState) put(awemeID string, streams []platform.Stream, now int64) {
	if awemeID == "" || len(streams) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= videoCacheLimit {
		for k, v := range c.m {
			if now > v.expiresAt {
				delete(c.m, k)
			}
		}
		for k := range c.m {
			if len(c.m) < videoCacheLimit {
				break
			}
			delete(c.m, k)
		}
	}
	c.m[awemeID] = videoStreamHit{streams: cloneStreams(streams), expiresAt: now + videoCacheTTLMs}
}

func cloneStreams(in []platform.Stream) []platform.Stream {
	out := make([]platform.Stream, len(in))
	for i, s := range in {
		out[i] = s
		if len(s.Headers) > 0 {
			h := make(map[string]string, len(s.Headers))
			for k, v := range s.Headers {
				h[k] = v
			}
			out[i].Headers = h
		}
	}
	return out
}

func extractAwemeStreams(a awemeRaw) []platform.Stream {
	if a.Video == nil {
		return nil
	}
	headers := map[string]string{
		"referer":    douyinOrigin + "/",
		"user-agent": desktopChromeUA,
	}
	avc := make([]awemeBitRate, 0, len(a.Video.BitRate))
	hevc := make([]awemeBitRate, 0, len(a.Video.BitRate))
	for _, b := range a.Video.BitRate {
		if pickHTTPURL(b.PlayAddr) == "" {
			continue
		}
		if b.IsH265 == 0 {
			avc = append(avc, b)
		} else {
			hevc = append(hevc, b)
		}
	}
	candidates := avc
	if len(candidates) == 0 {
		candidates = hevc
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].BitRate > candidates[j].BitRate
	})
	streams := make([]platform.Stream, 0, len(candidates)+1)
	seenQuality := make(map[string]bool)
	for _, b := range candidates {
		u := pickHTTPURL(b.PlayAddr)
		q := qualityLabel(b)
		if u == "" || seenQuality[q] {
			continue
		}
		seenQuality[q] = true
		var rate *int
		if b.BitRate > 0 {
			rate = platform.Int(b.BitRate)
		}
		streams = append(streams, platform.Stream{
			URL:     u,
			Format:  platform.Str("mp4"),
			Quality: platform.Str(q),
			Rate:    rate,
			Headers: headers,
		})
	}
	if len(streams) == 0 {
		if u := pickHTTPURL(a.Video.PlayAddr); u != "" {
			streams = append(streams, platform.Stream{
				URL:     u,
				Format:  platform.Str("mp4"),
				Quality: platform.Str("原画"),
				Headers: headers,
			})
		}
	}
	return streams
}

func qualityLabel(b awemeBitRate) string {
	h := 0
	if b.PlayAddr != nil {
		h = b.PlayAddr.Height
		if b.PlayAddr.Width > 0 && b.PlayAddr.Width < h {
			h = b.PlayAddr.Width
		}
	}
	switch {
	case h >= 1080:
		return "1080p"
	case h >= 720:
		return "720p"
	case h >= 540:
		return "540p"
	case h > 0:
		return strconv.Itoa(h) + "p"
	case b.GearName != "":
		return b.GearName
	default:
		return "标清"
	}
}

func pickHTTPURL(addr *awemePlayAddr) string {
	if addr == nil {
		return ""
	}
	fallback := ""
	for _, raw := range addr.URLList {
		u := strings.TrimSpace(raw)
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			continue
		}
		if strings.Contains(u, "douyinvod.com") {
			return u
		}
		if fallback == "" {
			fallback = u
		}
	}
	return fallback
}

func resolveVideoStreams(ctx context.Context, sc *platform.ServiceContext, awemeID string) (*platform.VideoPlayResult, error) {
	if cached := videoStreamCache.get(awemeID, sc.NowMs()); len(cached) > 0 {
		return &platform.VideoPlayResult{Streams: cached}, nil
	}
	var detail awemeDetailResp
	var err error
	if douyinFetchMode(sc) == platform.FetchModeBrowser {
		if sc.Browser == nil {
			return nil, fmt.Errorf("%w: 抖音视频详情已设为浏览器载具方案", platform.ErrBrowserUnavailable)
		}
		detail, err = captureVideoDetailInBrowser(ctx, sc, awemeID)
	} else {
		detail, err = fetchVideoDetailHTTP(ctx, sc, awemeID)
	}
	if err != nil {
		return nil, err
	}
	if detail.AwemeDetail == nil {
		return nil, errors.New("抖音视频详情为空(可能已删除或触发风控)")
	}
	streams := extractAwemeStreams(*detail.AwemeDetail)
	if len(streams) == 0 {
		return nil, errors.New("该抖音作品没有可播放的视频流")
	}
	videoStreamCache.put(awemeID, streams, sc.NowMs())
	return &platform.VideoPlayResult{Streams: streams}, nil
}

// fetchDouyinSignedJSON 请求抖音签名 JSON 接口，匿名态遇 415 或空包刷新 ttwid 后重试一次。
func fetchDouyinSignedJSON(ctx context.Context, sc *platform.ServiceContext, rawURL, referer, label string, dst any) error {
	cookie, isAnon := douyinCookieWithSource(ctx, sc)
	retryable, err := fetchDouyinSignedJSONOnce(ctx, sc, rawURL, referer, label, cookie, dst)
	if err == nil || !retryable || !isAnon {
		return err
	}
	anonCookie.invalidate()
	cookie, _ = douyinCookieWithSource(ctx, sc)
	_, err = fetchDouyinSignedJSONOnce(ctx, sc, rawURL, referer, label, cookie, dst)
	return err
}

func fetchDouyinSignedJSONOnce(ctx context.Context, sc *platform.ServiceContext, rawURL, referer, label, cookie string, dst any) (bool, error) {
	signed, err := signDouyinURL(ctx, sc, rawURL, uaEnter)
	if err != nil {
		return false, err
	}
	res, err := sc.HTTP.Do(ctx, platform.Request{
		URL: signed,
		Headers: map[string]string{
			"user-agent": uaEnter,
			"referer":    referer,
			"cookie":     cookie,
		},
	})
	if err != nil {
		return false, err
	}
	if res.Status < 200 || res.Status >= 300 {
		return res.Status == 415, fmt.Errorf("%s HTTP %d", label, res.Status)
	}
	body := strings.TrimSpace(res.Body)
	if body == "" {
		return true, fmt.Errorf("%s返回空内容(可能触发风控)", label)
	}
	if err := platform.UnmarshalJSON(platform.RawJSON(body), dst); err != nil {
		return false, err
	}
	return false, nil
}

func fetchVideoDetailHTTP(ctx context.Context, sc *platform.ServiceContext, awemeID string) (awemeDetailResp, error) {
	rawURL := videoDetailAPI + "?" + videoDetailParams(awemeID)
	referer := douyinOrigin + "/video/" + awemeID
	var data awemeDetailResp
	if err := fetchDouyinSignedJSON(ctx, sc, rawURL, referer, "抖音视频详情", &data); err != nil {
		return awemeDetailResp{}, err
	}
	if code, ok := platform.JSNumber(data.StatusCode); ok && code != 0 {
		return awemeDetailResp{}, fmt.Errorf("抖音视频详情不可用: %s(code %s)", platform.JSString(data.StatusMsg), platform.JSString(data.StatusCode))
	}
	return data, nil
}

func captureVideoDetailInBrowser(ctx context.Context, sc *platform.ServiceContext, awemeID string) (awemeDetailResp, error) {
	var captured []platform.CapturedResponse
	err := sc.Browser.Do(ctx, douyinOrigin, func(page platform.BrowserPage) error {
		var capErr error
		captured, capErr = page.CaptureNavigate(ctx, douyinOrigin+"/video/"+awemeID, isVideoDetailAPI, captureIdle, captureTimeout)
		return capErr
	})
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()
	if closeErr := sc.Browser.CloseTab(closeCtx, douyinOrigin); closeErr != nil {
		sc.Log("douyin: 关闭视频页失败: %v", closeErr)
	}
	if err != nil {
		return awemeDetailResp{}, err
	}
	for i := len(captured) - 1; i >= 0; i-- {
		var data awemeDetailResp
		if platform.UnmarshalJSON(platform.RawJSON(captured[i].Body), &data) != nil {
			continue
		}
		if data.AwemeDetail != nil {
			return data, nil
		}
	}
	return awemeDetailResp{}, errors.New("未捕获到抖音视频详情")
}

func videoDetailParams(awemeID string) string {
	params := url.Values{}
	for _, kv := range [][2]string{
		{"device_platform", "webapp"},
		{"aid", "6383"},
		{"channel", "channel_pc_web"},
		{"aweme_id", awemeID},
		{"pc_client_type", "1"},
		{"version_code", "170400"},
		{"version_name", "17.4.0"},
		{"cookie_enabled", "true"},
		{"platform", "PC"},
	} {
		params.Set(kv[0], kv[1])
	}
	return params.Encode()
}

func isVideoDetailAPI(u *url.URL) bool {
	return isDouyinHost(u) && strings.Contains(u.Path, "/aweme/v1/web/aweme/detail")
}
