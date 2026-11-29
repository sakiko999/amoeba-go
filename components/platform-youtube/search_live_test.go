// 频道搜索的直播补充:直播搜索结果按 owner 频道 ID 归并,并映射到 entity item。

package youtube

import (
	"testing"

	"mygo-host/platform"
)

func liveSearchPage(videos ...any) map[string]any {
	return map[string]any{
		"contents": map[string]any{
			"twoColumnSearchResultsRenderer": map[string]any{
				"primaryContents": map[string]any{
					"sectionListRenderer": map[string]any{
						"contents": []any{
							map[string]any{
								"itemSectionRenderer": map[string]any{"contents": videos},
							},
						},
					},
				},
			},
		},
	}
}

func liveVideo(videoID, channelID string, live bool) map[string]any {
	renderer := map[string]any{
		"videoId": videoID,
		"ownerText": map[string]any{"runs": []any{
			map[string]any{"text": "频道", "navigationEndpoint": map[string]any{
				"browseEndpoint": map[string]any{"browseId": channelID},
			}},
		}},
		"thumbnail": map[string]any{"thumbnails": []any{
			map[string]any{"url": "https://i.ytimg.com/vi/" + videoID + "/hq.jpg"},
		}},
	}
	if live {
		renderer["badges"] = []any{map[string]any{
			"metadataBadgeRenderer": map[string]any{"iconType": "LIVE"},
		}}
	}
	return map[string]any{"videoRenderer": renderer}
}

func TestChannelLivesFromSearch(t *testing.T) {
	root := mustMarshal(t, liveSearchPage(
		liveVideo("v1", "UCchan1", true),
		liveVideo("v2", "UCchan1", true), // 同一频道只留首个
		liveVideo("v3", "UCchan2", false), // 非直播忽略
		liveVideo("v4", "UCchan3", true),
	))
	lives := channelLivesFromSearch(root)
	if len(lives) != 2 {
		t.Fatalf("lives = %+v", lives)
	}
	if live := lives["UCchan1"]; live == nil || live.VideoID != "v1" ||
		live.Thumb != "https://i.ytimg.com/vi/v1/hq.jpg" {
		t.Errorf("UCchan1 = %+v", live)
	}
	if live := lives["UCchan3"]; live == nil || live.VideoID != "v4" {
		t.Errorf("UCchan3 = %+v", live)
	}
}

func TestChannelHitsToItemsCarriesLive(t *testing.T) {
	hits := []youtubeChannelHit{
		{ChannelID: "UCa", Title: "在播频道", Live: &youtubeChannelLive{VideoID: "v1"}},
		{ChannelID: "UCb", Title: "未开播频道"},
	}
	items := channelHitsToItems("youtube:user", hits, 1)
	if items[0].LiveStatus == nil || *items[0].LiveStatus != platform.LiveStatusLive ||
		items[0].RoomID == nil || *items[0].RoomID != "v1" || items[0].Platform != "youtube" {
		t.Errorf("在播 item = %+v", items[0])
	}
	if items[0].URL == nil || *items[0].URL != "https://www.youtube.com/channel/UCa" {
		t.Errorf("entity url 应保持频道页: %v", items[0].URL)
	}
	if items[1].LiveStatus != nil || items[1].RoomID != nil {
		t.Errorf("未开播 item 不应带直播字段: %+v", items[1])
	}
}
