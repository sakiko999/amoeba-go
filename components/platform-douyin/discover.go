// douyin 直播发现层:热门/分区列房与首页 SSR 分区树。请求统一带 ABogus
// 签名与 ttwid;分区树的 type 必须与 id 一起传递(顶层 4、子分区 1)。

package douyin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"mygo-host/platform"
)

const liveRoomsPageSize = 15

var categoryMarker = []byte(`{\"pathname\":\"/\",\"categoryData\":`)

type liveRoomsResponse struct {
	StatusCode any `json:"status_code"`
	Prompts    any `json:"prompts"`
	StatusMsg  any `json:"status_msg"`
	Data       struct {
		Data []map[string]any `json:"data"`
	} `json:"data"`
}

type douyinPartition struct {
	ID    string
	Type  string
	Title string
}

type douyinCategory struct {
	Partition douyinPartition
	Subs      []douyinPartition
}

func fetchLiveRooms(ctx context.Context, sc *platform.ServiceContext, sourceID, partition, partitionType string, page int) ([]platform.Item, error) {
	if partition == "" || partitionType == "" {
		return nil, errors.New("douyin:category 需要 partition 与 partitionType 参数")
	}
	raw, err := fetchSignedLiveRooms(ctx, sc, liveRoomsParams(partition, partitionType, page))
	if err != nil {
		return nil, err
	}
	var res liveRoomsResponse
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	if err := checkEnterStatus(res.StatusCode, res.Prompts, res.StatusMsg); err != nil {
		return nil, err
	}
	return liveRoomItems(res.Data.Data, sourceID, sc.NowMs()), nil
}

func fetchSignedLiveRooms(ctx context.Context, sc *platform.ServiceContext, params string) ([]byte, error) {
	if sc.JS == nil {
		return nil, platform.ErrJSRunnerUnavailable
	}
	signed, err := signDouyinURL(ctx, sc, liveBase+"/webcast/web/partition/detail/room/v2/?"+params, uaEnter)
	if err != nil {
		return nil, err
	}
	res, err := sc.HTTP.Do(ctx, platform.Request{
		URL: signed,
		Headers: map[string]string{
			"user-agent": uaEnter,
			"referer":    liveOrigin,
			"authority":  "live.douyin.com",
			"cookie":     douyinCookie(ctx, sc),
		},
	})
	if err != nil {
		return nil, err
	}
	if res.Status < 200 || res.Status >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", res.Status, truncate(signed, 80))
	}
	body := strings.TrimSpace(res.Body)
	if body == "" {
		return nil, fmt.Errorf("douyin empty body for %s", truncate(signed, 80))
	}
	return []byte(body), nil
}

func liveRoomsParams(partition, partitionType string, page int) string {
	params := [][2]string{
		{"aid", "6383"},
		{"app_name", "douyin_web"},
		{"live_id", "1"},
		{"device_platform", "web"},
		{"language", "zh-CN"},
		{"enter_from", "link_share"},
		{"cookie_enabled", "true"},
		{"screen_width", "1980"},
		{"screen_height", "1080"},
		{"browser_language", "zh-CN"},
		{"browser_platform", "Win32"},
		{"browser_name", "Edge"},
		{"browser_version", "125.0.0.0"},
		{"browser_online", "true"},
		{"count", fmt.Sprintf("%d", liveRoomsPageSize)},
		{"offset", fmt.Sprintf("%d", (page-1)*liveRoomsPageSize)},
		{"partition", partition},
		{"partition_type", partitionType},
		{"req_from", "2"},
	}
	parts := make([]string, 0, len(params))
	for _, param := range params {
		parts = append(parts, param[0]+"="+formEncode(param[1]))
	}
	return strings.Join(parts, "&")
}

func liveRoomItems(rows []map[string]any, sourceID string, fetchedAt int64) []platform.Item {
	items := make([]platform.Item, 0, len(rows))
	for _, row := range rows {
		webRID := strings.TrimSpace(platform.JSString(row["web_rid"]))
		if webRID == "" {
			continue
		}
		room, _ := row["room"].(map[string]any)
		owner, _ := room["owner"].(map[string]any)
		title := strings.TrimSpace(platform.JSString(room["title"]))
		if title == "" {
			title = strings.TrimSpace(platform.JSString(owner["nickname"]))
		}
		item := platform.Item{
			ID:         "douyin:" + webRID,
			SourceID:   sourceID,
			Kind:       platform.KindLive,
			Title:      title,
			FetchedAt:  fetchedAt,
			URL:        platform.Str(liveBase + "/" + webRID),
			Platform:   "douyin",
			RoomID:     platform.Str(webRID),
			LiveStatus: liveStatusPtr(platform.LiveStatusLive),
			Online:     liveRoomOnline(room),
			Author: &platform.Author{
				Name:   strings.TrimSpace(platform.JSString(owner["nickname"])),
				Avatar: platform.StrOmit(firstURL(owner["avatar_thumb"])),
				Handle: platform.StrOmit(strings.TrimSpace(platform.JSString(owner["sec_uid"]))),
			},
			Thumbnail:  platform.StrOmit(firstURL(room["cover"])),
		}
		items = append(items, item)
	}
	return items
}

func liveRoomOnline(room map[string]any) *int {
	stats, _ := room["room_view_stats"].(map[string]any)
	for _, value := range []any{room["user_count"], room["online_user_count"], stats["user_count"], stats["online_user_count"], stats["display_value"]} {
		if n, ok := platform.JSNumber(value); ok {
			return platform.Int(int(n))
		}
	}
	return nil
}

func firstURL(raw any) string {
	cover, _ := raw.(map[string]any)
	list, _ := cover["url_list"].([]any)
	if len(list) == 0 || list[0] == nil {
		return ""
	}
	return platform.JSString(list[0])
}

func liveStatusPtr(status platform.LiveStatus) *platform.LiveStatus {
	return &status
}

func fetchDouyinCategories(ctx context.Context, sc *platform.ServiceContext) ([]douyinCategory, error) {
	html, err := sc.HTTP.GetText(ctx, liveBase+"/", map[string]string{
		"user-agent": uaEnter,
		"referer":    liveOrigin,
	})
	if err != nil {
		return nil, err
	}
	jsonText, ok := extractCategoryJSON(html)
	if !ok {
		return nil, errors.New("douyin: 首页 SSR 未找到 categoryData")
	}
	var payload struct {
		CategoryData []struct {
			Partition    map[string]any `json:"partition"`
			SubPartition []struct {
				Partition map[string]any `json:"partition"`
			} `json:"sub_partition"`
		} `json:"categoryData"`
	}
	if err := json.Unmarshal([]byte(jsonText), &payload); err != nil {
		return nil, err
	}
	tree := make([]douyinCategory, 0, len(payload.CategoryData))
	for _, row := range payload.CategoryData {
		partition := partitionOf(row.Partition)
		if partition.ID == "" {
			continue
		}
		category := douyinCategory{Partition: partition}
		for _, sub := range row.SubPartition {
			if child := partitionOf(sub.Partition); child.ID != "" {
				category.Subs = append(category.Subs, child)
			}
		}
		tree = append(tree, category)
	}
	return tree, nil
}

func partitionOf(raw map[string]any) douyinPartition {
	id := strings.TrimSpace(platform.JSString(raw["id_str"]))
	partitionType := strings.TrimSpace(platform.JSString(raw["type"]))
	if id == "" || partitionType == "" {
		return douyinPartition{}
	}
	return douyinPartition{ID: id, Type: partitionType, Title: strings.TrimSpace(platform.JSString(raw["title"]))}
}

func extractCategoryJSON(html string) (string, bool) {
	start := strings.Index(html, string(categoryMarker))
	if start < 0 {
		return "", false
	}
	depth, end, found := 0, start, false
	for ; end < len(html); end++ {
		switch html[end] {
		case '{':
			depth++
			found = true
		case '}':
			depth--
			if found && depth == 0 {
				text := html[start : end+1]
				text = strings.ReplaceAll(text, `\"`, `"`)
				text = strings.ReplaceAll(text, `\\`, `\`)
				return text, true
			}
		}
	}
	return "", false
}

func douyinCategoryItems(sourceID string, fetchedAt int64, tree []douyinCategory) []platform.Item {
	items := make([]platform.Item, 0, 2*len(tree))
	for _, category := range tree {
		summary := "顶层分区"
		if len(category.Subs) > 0 {
			summary = fmt.Sprintf("%d 个子分区", len(category.Subs))
		}
		items = append(items, douyinCategoryItem(sourceID, fetchedAt, category.Partition, summary))
		for _, sub := range category.Subs {
			items = append(items, douyinCategoryItem(sourceID, fetchedAt, sub, category.Partition.Title+" · 子分区"))
		}
	}
	return items
}

func douyinCategoryItem(sourceID string, fetchedAt int64, partition douyinPartition, summary string) platform.Item {
	return platform.Item{
		ID:              "douyin-partition:" + partition.ID,
		SourceID:        sourceID,
		Kind:            platform.KindCategory,
		Title:           partition.Title,
		Summary:         platform.Str(summary),
		FetchedAt:       fetchedAt,
		CategoryChannel: platform.Str("live:douyin:category"),
		CategoryInfo:    map[string]string{"partition": partition.ID, "partitionType": partition.Type},
	}
}
