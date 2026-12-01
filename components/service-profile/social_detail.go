// 社交动态与图文笔记详情补全：支持小红书全文多图与微博长文补全，供主页与订阅页共用。

package profile

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"mygo-host/platform"
)

// SocialDetailKey 生成与订阅页共享的社交详情缓存键；不支持详情补全的平台返回 false。
func SocialDetailKey(ns string, item platform.Item) (string, bool) {
	ns = strings.ToLower(strings.TrimSpace(ns))
	switch ns {
	case "xhs":
		noteID := strings.TrimPrefix(item.ID, "xhs-note-")
		if noteID == "" || noteID == item.ID {
			noteID = firstGroup(xhsExploreIDRe, ptrString(item.URL))
		}
		if noteID == "" {
			return "", false
		}
		return "social:detail:xhs:" + noteID, true
	case "weibo":
		id := firstGroup(weiboPostIDRe, ptrString(item.URL))
		if id == "" {
			id = strings.TrimPrefix(item.ID, "weibo-")
		}
		if id == "" {
			return "", false
		}
		return "social:detail:weibo:" + id, true
	default:
		return "", false
	}
}

// FetchSocialDetail 按平台补全单条社交动态/笔记详情（非 xhs/weibo 原样返回）。
func FetchSocialDetail(ctx context.Context, gw platform.OpCaller, ns string, item platform.Item) (platform.Item, error) {
	ns = strings.ToLower(strings.TrimSpace(ns))
	var channel string
	var info platform.SourceInfo
	switch ns {
	case "xhs":
		noteID := strings.TrimPrefix(item.ID, "xhs-note-")
		if noteID == "" || noteID == item.ID {
			noteID = firstGroup(xhsExploreIDRe, ptrString(item.URL))
		}
		if noteID == "" {
			return item, errors.New("缺少小红书笔记 ID")
		}
		channel = "xhs:note_detail"
		info = platform.SourceInfo{
			"noteId":    noteID,
			"url":       ptrString(item.URL),
			"xsecToken": ptrString(item.XsecToken),
		}
	case "weibo":
		id := firstGroup(weiboPostIDRe, ptrString(item.URL))
		if id == "" {
			id = strings.TrimPrefix(item.ID, "weibo-")
		}
		if id == "" {
			return item, errors.New("缺少微博动态 ID")
		}
		channel = "weibo:detail"
		info = platform.SourceInfo{"id": id}
	default:
		return item, nil
	}
	if gw == nil {
		return item, errors.New("未注入网关调用面")
	}
	params, err := json.Marshal(map[string]any{"channel": channel, "info": info})
	if err != nil {
		return item, err
	}
	raw, err := gw.Call(ctx, ns+".fetch", params)
	if err != nil {
		return item, err
	}
	items := itemsOfFetch(raw)
	if len(items) == 0 {
		return item, errors.New("未获取到详情内容")
	}
	return mergeSocialDetail(item, items[0]), nil
}

func itemsOfFetch(raw any) []platform.Item {
	switch v := raw.(type) {
	case platform.FetchPage:
		return v.Items
	case platform.FetchResult:
		return v.Items
	default:
		return nil
	}
}

func mergeSocialDetail(base, detail platform.Item) platform.Item {
	if detail.Title != "" {
		base.Title = detail.Title
	}
	if detail.Content != nil && *detail.Content != "" {
		base.Content = detail.Content
	}
	if detail.URL != nil && *detail.URL != "" {
		base.URL = detail.URL
	}
	if detail.PublishedAt != nil && *detail.PublishedAt > 0 {
		base.PublishedAt = detail.PublishedAt
	}
	if len(detail.Images) > 0 {
		base.Images = detail.Images
		if detail.Thumbnail != nil {
			base.Thumbnail = detail.Thumbnail
		}
	}
	if detail.HasVideo != nil {
		base.HasVideo = detail.HasVideo
	}
	if detail.Video != nil && *detail.Video != "" {
		base.Video = detail.Video
	}
	if detail.Audio != nil && *detail.Audio != "" {
		base.Audio = detail.Audio
	}
	if detail.AudioTitle != nil && *detail.AudioTitle != "" {
		base.AudioTitle = detail.AudioTitle
	}
	if detail.Likes != nil {
		base.Likes = detail.Likes
	}
	if detail.Replies != nil {
		base.Replies = detail.Replies
	}
	if detail.Reposts != nil {
		base.Reposts = detail.Reposts
	}
	if detail.Author != nil && detail.Author.Name != "" {
		base.Author = detail.Author
	}
	return base
}
