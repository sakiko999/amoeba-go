// douyin 单房/用户开播状态渠道(live:douyin):支持按 web_rid 列表或 secUid 查直播状态。

package douyin

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"mygo-host/platform"
)

var roomIDsSplitRe = regexp.MustCompile(`[,，\s]+`)

func liveChannel(sc *platform.ServiceContext) platform.DataChannel {
	return platform.MakeChannel(platform.ChannelSpec{
		Key:  "live:douyin",
		Name: "抖音直播房间",
		Kind: platform.KindLive,
		InfoTpl: []platform.SourceInfoField{
			{Key: "roomIds", Label: "直播间短号(web_rid，逗号分隔，可选)"},
			{Key: "secUid", Label: "用户 sec_uid(可选，与 roomIds 二选一)"},
		},
		FetchPage: func(ctx context.Context, info platform.SourceInfo, _ int) (platform.PageItems, error) {
			roomIDs := parseRoomIDs(info["roomIds"])
			if len(roomIDs) > 0 {
				items, err := fetchLiveByRoomIDs(ctx, sc, roomIDs)
				return platform.PageItems{Items: items}, err
			}
			secUID := strings.TrimSpace(info["secUid"])
			if secUID == "" {
				return platform.PageItems{}, errors.New("live:douyin 需要 roomIds 或 secUid")
			}
			item, err := fetchLiveBySecUID(ctx, sc, secUID)
			if err != nil {
				return platform.PageItems{}, err
			}
			return platform.PageItems{Items: []platform.Item{item}}, nil
		},
	})
}

func parseRoomIDs(raw string) []string {
	var out []string
	seen := map[string]bool{}
	for _, part := range roomIDsSplitRe.Split(raw, -1) {
		id := strings.TrimSpace(part)
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func fetchLiveByRoomIDs(ctx context.Context, sc *platform.ServiceContext, roomIDs []string) ([]platform.Item, error) {
	now := sc.NowMs()
	results := make([]*platform.Item, len(roomIDs))
	var wg sync.WaitGroup
	for i, webRID := range roomIDs {
		wg.Add(1)
		go func(i int, webRID string) {
			defer wg.Done()
			res, err := fetchRoom(ctx, sc, webRID)
			if err != nil {
				sc.Log("douyin: 房间 %s 拉取失败,跳过: %v", webRID, err)
				return
			}
			item := mapEnterRoomItem(webRID, res, now)
			results[i] = &item
		}(i, webRID)
	}
	wg.Wait()
	items := make([]platform.Item, 0, len(roomIDs))
	for _, item := range results {
		if item != nil {
			items = append(items, *item)
		}
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("live:douyin 全部房间拉取失败(%d 个)", len(roomIDs))
	}
	return items, nil
}

func fetchLiveBySecUID(ctx context.Context, sc *platform.ServiceContext, secUID string) (platform.Item, error) {
	info, err := fetchLiveInfo(ctx, sc, secUID)
	if err != nil {
		return platform.Item{}, err
	}
	now := sc.NowMs()
	status := platform.LiveStatusOffline
	if info.status != nil {
		status = *info.status
	}
	if status == platform.LiveStatusLive && info.webRID != "" {
		if res, roomErr := fetchRoom(ctx, sc, info.webRID); roomErr == nil {
			item := mapEnterRoomItem(info.webRID, res, now)
			if item.Author == nil {
				item.Author = &platform.Author{Name: info.webRID}
			}
			if item.Author.Handle == nil || *item.Author.Handle == "" {
				item.Author.Handle = platform.Str(secUID)
			}
			return item, nil
		}
	}
	itemURL := "https://www.douyin.com/user/" + secUID
	if info.webRID != "" {
		itemURL = liveOrigin + "/" + info.webRID
	}
	return platform.Item{
		ID:         "douyin:" + firstNonEmptyStr(info.webRID, secUID),
		SourceID:   "live:douyin",
		Kind:       platform.KindLive,
		Title:      firstNonEmptyStr(info.webRID, secUID),
		URL:        platform.Str(itemURL),
		FetchedAt:  now,
		Platform:   "douyin",
		RoomID:     platform.StrOmit(info.webRID),
		LiveStatus: &status,
		Author:     &platform.Author{Name: firstNonEmptyStr(info.webRID, secUID), Handle: platform.Str(secUID)},
	}, nil
}

func mapEnterRoomItem(webRID string, res enterResponse, fetchedAt int64) platform.Item {
	room := res.room()
	status := enterLiveStatus(room.Status, res.Data.RoomStatus)
	nick, avatar, secUID := extractEnterAuthor(room.Owner, res.Data.User)
	title := strings.TrimSpace(platform.JSString(room.Title))
	if title == "" {
		title = firstNonEmptyStr(nick, webRID)
	}
	if nick == "" {
		nick = webRID
	}
	return platform.Item{
		ID:         "douyin:" + webRID,
		SourceID:   "live:douyin",
		Kind:       platform.KindLive,
		Title:      title,
		URL:        platform.Str(liveOrigin + "/" + webRID),
		Thumbnail:  platform.StrOmit(firstURL(room.Cover)),
		FetchedAt:  fetchedAt,
		Platform:   "douyin",
		RoomID:     platform.Str(webRID),
		LiveStatus: &status,
		Online:     enterRoomOnline(room),
		Author: &platform.Author{
			Name:   nick,
			Avatar: platform.StrOmit(avatar),
			Handle: platform.StrOmit(secUID),
		},
	}
}

func enterLiveStatus(roomStatus, dataRoomStatus any) platform.LiveStatus {
	if n, ok := platform.JSNumber(roomStatus); ok {
		if n == 2 {
			return platform.LiveStatusLive
		}
		return platform.LiveStatusOffline
	}
	if n, ok := platform.JSNumber(dataRoomStatus); ok && n == 0 {
		return platform.LiveStatusLive
	}
	return platform.LiveStatusOffline
}

func enterRoomOnline(room enterRoom) *int {
	stats := room.RoomViewStats
	candidates := []any{room.UserCount, room.OnlineUserCount}
	if stats != nil {
		candidates = append(candidates, stats["user_count"], stats["online_user_count"], stats["display_value"])
	}
	for _, v := range candidates {
		if n, ok := platform.JSNumber(v); ok {
			return platform.Int(int(n))
		}
	}
	return nil
}

func extractEnterAuthor(owner, user *enterUser) (nick, avatar, secUID string) {
	for _, u := range []*enterUser{owner, user} {
		if u == nil {
			continue
		}
		if nick == "" {
			nick = strings.TrimSpace(platform.JSString(u.Nickname))
		}
		if avatar == "" {
			avatar = firstURL(u.AvatarThumb)
		}
		if secUID == "" {
			secUID = strings.TrimSpace(platform.JSString(u.SecUID))
		}
	}
	return nick, avatar, secUID
}

func firstNonEmptyStr(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
