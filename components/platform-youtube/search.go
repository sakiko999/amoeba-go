// InnerTube search:搜频道(params=EgIQAg==)与一次直播搜索(params=EgJAAQ==)补充
// 频道的在播状态。
// 与 player 同一套 WEB client context;结果取 sectionListRenderer 两层 contents。

package youtube

import (
	"context"

	"mygo-host/platform"
)

func youtubeSearch(ctx context.Context, sc *platform.ServiceContext, keyword, params string) (*jsonValue, error) {
	visitorData, err := getVisitorData(ctx, sc)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"context": map[string]any{"client": map[string]any{
			"clientName": "WEB", "clientVersion": webClientVersion,
			"hl": "en", "gl": "US", "visitorData": visitorData,
		}},
		"query":  keyword,
		"params": params,
	}
	raw, err := postJSON(ctx, sc, youtubeiV1+"/search?prettyPrint=false", body, map[string]string{
		"user-agent": desktopChromeUA,
	})
	if err != nil {
		return nil, err
	}
	return parseJSONValue(raw)
}

func searchSections(root *jsonValue) []*jsonValue {
	return root.path("contents", "twoColumnSearchResultsRenderer", "primaryContents", "sectionListRenderer", "contents").items()
}

// searchYouTubeChannels 搜频道(匿名约 20 条;channelId 是 youtube 渠道的订阅参数)。
func searchYouTubeChannels(ctx context.Context, sc *platform.ServiceContext, keyword string) ([]youtubeChannelHit, error) {
	root, err := youtubeSearch(ctx, sc, keyword, "EgIQAg==")
	if err != nil {
		return nil, err
	}
	// 直播补充失败不影响频道搜索;两路各一次请求(不会按频道放大)。
	liveByChannel, liveErr := searchYouTubeChannelLives(ctx, sc, keyword)
	if liveErr != nil {
		sc.Log("youtube: 直播状态补充失败: %v", liveErr)
	}
	out := []youtubeChannelHit{}
	for _, section := range searchSections(root) {
		for _, item := range section.path("itemSectionRenderer", "contents").items() {
			renderer := item.get("channelRenderer")
			if renderer == nil {
				continue
			}
			channelID := renderer.get("channelId").asJSString()
			if channelID == "" {
				continue
			}
			title := channelID
			if text, ok := ytText(renderer.get("title")); ok {
				title = text
			}
			subsText, _ := ytText(renderer.get("subscriberCountText"))
			videoCountText, _ := ytText(renderer.get("videoCountText"))
			out = append(out, youtubeChannelHit{
				ChannelID:      channelID,
				Title:          title,
				Thumb:          ytThumb(renderer.get("thumbnail")),
				SubsText:       subsText,
				VideoCountText: videoCountText,
				Live:           liveByChannel[channelID],
			})
		}
	}
	return out, nil
}

// searchYouTubeChannelLives 直播搜索(视频)按 owner 频道 ID 归并;同一频道只留
// 首个在播场(搜索相关性序即上游排序)。
func searchYouTubeChannelLives(ctx context.Context, sc *platform.ServiceContext, keyword string) (map[string]*youtubeChannelLive, error) {
	root, err := youtubeSearch(ctx, sc, keyword, "EgJAAQ==")
	if err != nil {
		return nil, err
	}
	return channelLivesFromSearch(root), nil
}

// channelLivesFromSearch 直播搜索结果 → 频道 ID → 在播场(纯函数)。
func channelLivesFromSearch(root *jsonValue) map[string]*youtubeChannelLive {
	out := map[string]*youtubeChannelLive{}
	for _, section := range searchSections(root) {
		for _, item := range section.path("itemSectionRenderer", "contents").items() {
			renderer := item.get("videoRenderer")
			if renderer == nil || !videoIsLive(renderer) {
				continue
			}
			videoID := renderer.get("videoId").asJSString()
			channelID := ownerChannelID(renderer)
			if videoID == "" || channelID == "" || out[channelID] != nil {
				continue
			}
			out[channelID] = &youtubeChannelLive{
				VideoID: videoID,
				Thumb:   ytThumb(renderer.get("thumbnail")),
			}
		}
	}
	return out
}

// ownerChannelID 视频 owner 频道 ID(旧版 ownerText / 新版 longBylineText)。
func ownerChannelID(renderer *jsonValue) string {
	for _, key := range []string{"ownerText", "longBylineText"} {
		runs := renderer.path(key, "runs").items()
		if len(runs) == 0 {
			continue
		}
		if id := runs[0].path("navigationEndpoint", "browseEndpoint", "browseId").asJSString(); id != "" {
			return id
		}
	}
	return ""
}

// videoIsLive 直播搜索结果的在播判据:badges 里有 LIVE 图标。
func videoIsLive(renderer *jsonValue) bool {
	for _, badge := range renderer.get("badges").items() {
		if iconType, ok := badge.path("metadataBadgeRenderer", "iconType").asText(); ok && iconType == "LIVE" {
			return true
		}
	}
	return false
}
