// 多平台并发实体开播状态刷新器：按平台批量或受控并发调用网关 fetch 渠道，单平台错误隔离。

package subscriptions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"mygo-host/platform"
)

const maxBatchRoomIDs = 20

var (
	defaultRefreshTimeout = 15 * time.Second
	douyinRefreshTimeout  = 25 * time.Second
)

type platformOutcome struct {
	updates map[string]Entity
	err     *RefreshError
}

func (s *Service) refreshEntities(ctx context.Context, targets []Entity, nowMs int64) (map[string]Entity, []RefreshError) {
	byPlatform := map[string][]Entity{}
	for _, item := range targets {
		byPlatform[item.Platform] = append(byPlatform[item.Platform], item)
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	updates := make(map[string]Entity, len(targets))
	var errs []RefreshError

	for ns, group := range byPlatform {
		wg.Add(1)
		go func(ns string, group []Entity) {
			defer wg.Done()
			outcome := s.refreshPlatform(ctx, ns, group, nowMs)
			mu.Lock()
			for k, v := range outcome.updates {
				updates[k] = v
			}
			if outcome.err != nil {
				errs = append(errs, *outcome.err)
			}
			mu.Unlock()
		}(ns, group)
	}
	wg.Wait()
	return updates, errs
}

func (s *Service) refreshPlatform(ctx context.Context, ns string, group []Entity, nowMs int64) platformOutcome {
	timeout := defaultRefreshTimeout
	if ns == "douyin" {
		timeout = douyinRefreshTimeout
	}
	pCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	switch ns {
	case "bili":
		return s.refreshBili(pCtx, group, nowMs)
	case "douyu":
		return s.refreshBatchRooms(pCtx, "douyu", "live:douyu", group, nowMs)
	case "huya":
		return s.refreshBatchRooms(pCtx, "huya", "live:huya", group, nowMs)
	case "twitch":
		return s.refreshBatchRooms(pCtx, "twitch", "twitch:live", group, nowMs)
	case "douyin":
		return s.refreshDouyin(pCtx, group, nowMs)
	case "youtube":
		return s.refreshYouTube(pCtx, group, nowMs)
	default:
		updates := make(map[string]Entity, len(group))
		for _, e := range group {
			next := e
			next.LiveStatus = "unsupported"
			next.CheckedAt = nowMs
			next.LastError = ""
			updates[e.Key] = next
		}
		return platformOutcome{updates: updates}
	}
}

func (s *Service) refreshBili(ctx context.Context, group []Entity, nowMs int64) platformOutcome {
	var withRoom, withoutRoom []Entity
	for _, e := range group {
		if e.RoomID != "" {
			withRoom = append(withRoom, e)
		} else {
			withoutRoom = append(withoutRoom, e)
		}
	}
	out := s.refreshBatchRooms(ctx, "bili", "bili:live", withRoom, nowMs)
	for _, e := range withoutRoom {
		next := e
		next.LiveStatus = "unsupported"
		next.CheckedAt = nowMs
		next.LastError = ""
		out.updates[e.Key] = next
	}
	return out
}

func (s *Service) refreshBatchRooms(ctx context.Context, ns, channel string, group []Entity, nowMs int64) platformOutcome {
	updates := make(map[string]Entity, len(group))
	if len(group) == 0 {
		return platformOutcome{updates: updates}
	}
	var firstErr *RefreshError
	for start := 0; start < len(group); start += maxBatchRoomIDs {
		end := start + maxBatchRoomIDs
		if end > len(group) {
			end = len(group)
		}
		chunk := group[start:end]
		roomIDs := make([]string, 0, len(chunk))
		for _, e := range chunk {
			if e.RoomID != "" {
				roomIDs = append(roomIDs, e.RoomID)
			}
		}
		if len(roomIDs) == 0 {
			continue
		}
		items, err := s.callFetch(ctx, ns+".fetch", channel, platform.SourceInfo{"roomIds": strings.Join(roomIDs, ",")})
		if err != nil {
			if firstErr == nil {
				firstErr = &RefreshError{Platform: ns, Message: err.Error()}
			}
			for _, e := range chunk {
				next := e
				next.CheckedAt = nowMs
				next.LastError = err.Error()
				updates[e.Key] = next
			}
			continue
		}
		for _, e := range chunk {
			if matched, ok := matchLiveItem(e, items); ok {
				updates[e.Key] = applyLiveItem(e, matched, nowMs)
			} else {
				next := e
				next.CheckedAt = nowMs
				next.LastError = "未返回该房间状态"
				updates[e.Key] = next
			}
		}
	}
	return platformOutcome{updates: updates, err: firstErr}
}

func (s *Service) refreshDouyin(ctx context.Context, group []Entity, nowMs int64) platformOutcome {
	var withRoom, secOnly []Entity
	for _, e := range group {
		if e.RoomID != "" {
			withRoom = append(withRoom, e)
		} else if e.UID != "" {
			secOnly = append(secOnly, e)
		}
	}
	out := s.refreshBatchRooms(ctx, "douyin", "live:douyin", withRoom, nowMs)
	if len(secOnly) == 0 {
		return out
	}

	sem := make(chan struct{}, 3)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, e := range secOnly {
		wg.Add(1)
		go func(e Entity) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			items, err := s.callFetch(ctx, "douyin.fetch", "live:douyin", platform.SourceInfo{"secUid": e.UID})
			mu.Lock()
			defer mu.Unlock()
			if err != nil || len(items) == 0 {
				msg := "未返回开播状态"
				if err != nil {
					msg = err.Error()
				}
				if out.err == nil {
					out.err = &RefreshError{Platform: "douyin", Message: msg}
				}
				next := e
				next.CheckedAt = nowMs
				next.LastError = msg
				out.updates[e.Key] = next
				return
			}
			out.updates[e.Key] = applyLiveItem(e, items[0], nowMs)
		}(e)
	}
	wg.Wait()
	return out
}

func (s *Service) refreshYouTube(ctx context.Context, group []Entity, nowMs int64) platformOutcome {
	updates := make(map[string]Entity, len(group))
	if len(group) == 0 {
		return platformOutcome{updates: updates}
	}
	sem := make(chan struct{}, 4)
	var mu sync.Mutex
	var wg sync.WaitGroup
	var firstErr *RefreshError

	for _, e := range group {
		wg.Add(1)
		go func(e Entity) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			targetID := firstNonEmpty(e.UID, e.RoomID)
			items, err := s.callFetch(ctx, "youtube.fetch", "youtube:live", platform.SourceInfo{"videoId": targetID})
			mu.Lock()
			defer mu.Unlock()
			if err != nil || len(items) == 0 {
				msg := "未返回频道直播状态"
				if err != nil {
					msg = err.Error()
				}
				if firstErr == nil {
					firstErr = &RefreshError{Platform: "youtube", Message: msg}
				}
				next := e
				next.CheckedAt = nowMs
				next.LastError = msg
				updates[e.Key] = next
				return
			}
			updates[e.Key] = applyYouTubeLiveItem(e, items[0], nowMs)
		}(e)
	}
	wg.Wait()
	return platformOutcome{updates: updates, err: firstErr}
}

func (s *Service) callFetch(ctx context.Context, op, channel string, info platform.SourceInfo) ([]platform.Item, error) {
	if s.gw == nil {
		return nil, errors.New("subscriptions 未激活(缺网关调用面)")
	}
	payload, err := json.Marshal(struct {
		Channel string              `json:"channel"`
		Info    platform.SourceInfo `json:"info"`
	}{Channel: channel, Info: info})
	if err != nil {
		return nil, err
	}
	raw, err := s.gw.Call(ctx, op, payload)
	if err != nil {
		return nil, err
	}
	switch v := raw.(type) {
	case platform.FetchPage:
		return v.Items, nil
	case platform.FetchResult:
		return v.Items, nil
	default:
		return nil, fmt.Errorf("%s 返回类型异常(%T)", op, raw)
	}
}

func matchLiveItem(e Entity, items []platform.Item) (platform.Item, bool) {
	want := strings.ToLower(strings.TrimSpace(e.RoomID))
	for _, it := range items {
		rid := strings.ToLower(strings.TrimSpace(ptrString(it.RoomID)))
		if rid != "" && rid == want {
			return it, true
		}
		if idx := strings.LastIndex(it.ID, ":"); idx >= 0 && strings.ToLower(it.ID[idx+1:]) == want {
			return it, true
		}
		if u := ptrString(it.URL); u != "" {
			if idx := strings.LastIndex(strings.TrimRight(u, "/"), "/"); idx >= 0 && strings.ToLower(u[idx+1:]) == want {
				return it, true
			}
		}
	}
	return platform.Item{}, false
}

func applyLiveItem(e Entity, it platform.Item, nowMs int64) Entity {
	next := e
	next.CheckedAt = nowMs
	next.LastError = ""
	if status := statusString(it.LiveStatus); status != "" {
		next.LiveStatus = status
	}
	if it.IsRecord != nil {
		next.IsRecord = *it.IsRecord
	} else {
		next.IsRecord = false
	}
	if it.ShowTime != nil {
		next.ShowTime = *it.ShowTime
	}
	if it.Online != nil {
		next.LiveOnline = *it.Online
	} else if next.LiveStatus != "live" {
		next.LiveOnline = 0
	}
	if title := strings.TrimSpace(it.Title); title != "" {
		next.LiveTitle = title
	}
	if cover := strings.TrimSpace(ptrString(it.Thumbnail)); cover != "" {
		next.LiveCover = cover
	}
	if rid := strings.TrimSpace(ptrString(it.RoomID)); rid != "" {
		next.RoomID = rid
	}
	if u := strings.TrimSpace(ptrString(it.URL)); u != "" {
		next.URL = u
	}
	if it.Author != nil {
		if name := strings.TrimSpace(it.Author.Name); name != "" && isPlaceholderName(next.Name, next) {
			next.Name = name
		}
		if avatar := strings.TrimSpace(ptrString(it.Author.Avatar)); avatar != "" {
			next.Avatar = avatar
		}
		if uid := strings.TrimSpace(ptrString(it.Author.Handle)); uid != "" && next.UID == "" {
			next.UID = uid
		}
	}
	return next
}

func applyYouTubeLiveItem(e Entity, it platform.Item, nowMs int64) Entity {
	next := applyLiveItem(e, it, nowMs)
	if next.UID != "" && next.LiveStatus != "live" {
		next.RoomID = ""
		next.URL = "https://www.youtube.com/channel/" + next.UID
	}
	return next
}
