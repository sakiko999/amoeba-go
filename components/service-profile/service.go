// Profile 服务组件:主播/UP 主个人主页的数据面与 tab 打开。搜索页经
// window.mygo.call("Profile.Open", {namespace, item}) 从结果条目进入主页;
// 主页页面挂载后经 Profile.Target 取目标(与 player-h5 同模式),视频/回看
// 列表经 Profile.Videos 按平台映射到 <ns>.fetch 渠道(映射见 identity.go)。
// manifest 来自本目录 component.json(经 go:embed),Activate 注入网关调用面。
// Service(页面绑定面)与 component(拓扑参与面)分开:打开 tab 依赖宿主 UI,
// Opener 由 tabs.Manager 实现并在宿主构造时注入。

package profile

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"mygo-host/platform"
)

var (
	xhsExploreIDRe = regexp.MustCompile(`xiaohongshu\.com/explore/([^/?#]+)`)
	weiboPostIDRe  = regexp.MustCompile(`weibo\.com/\d+/([^/?#]+)`)
)

//go:embed component.json
var manifestRaw []byte

// ProfileTarget 是 profile 页面 tab 的主页目标(页面经 Profile.Target 取到)。
// Live* 是进入时的搜索现场快照,页面直接渲染直播间卡片。
type ProfileTarget struct {
	InstanceID string   `json:"instanceId"`
	Platform   string   `json:"platform"` // 网关 namespace(bili/douyin/douyu/huya/twitch/youtube/weibo/xhs)
	Name       string   `json:"name"`
	Avatar     string   `json:"avatar,omitempty"`
	RoomID     string   `json:"roomId,omitempty"` // 直播间 ID;twitch 为频道 login
	UID        string   `json:"uid,omitempty"`    // bili uid / douyin sec_uid / youtube channelId / weibo/xhs uid
	URL        string   `json:"url,omitempty"`    // 直播间外链(Player.Play 的 url)
	Sections   []string `json:"sections,omitempty"`
	LiveTitle  string   `json:"liveTitle,omitempty"`
	LiveStatus string   `json:"liveStatus,omitempty"` // live / offline / unknown / 空
	LiveOnline int      `json:"liveOnline,omitempty"`
	LiveCover  string   `json:"liveCover,omitempty"`
}

// Opener 由 tabs.Manager 实现:打开(或复用)个人主页 tab,以及取回 tab 目标。
type Opener interface {
	OpenProfile(title string, target ProfileTarget) error
	ProfileTarget(instanceID string) (ProfileTarget, bool)
}

type Service struct {
	opener   Opener
	gw       platform.OpCaller
	imgProxy *imageProxy
}

// NewService 返回页面绑定用的 Service 与参与拓扑激活的组件包装。
func NewService(opener Opener) (*Service, platform.Service, error) {
	m, err := platform.ParseServiceManifest(manifestRaw)
	if err != nil {
		return nil, nil, err
	}
	s := &Service{opener: opener, imgProxy: newImageProxy()}
	return s, &component{s: s, m: m}, nil
}

type component struct {
	s *Service
	m platform.ServiceManifest
}

func (c *component) Manifest() platform.ServiceManifest { return c.m }

func (c *component) Activate(r platform.Registrar) error {
	caller, ok := r.(platform.OpCaller)
	if !ok {
		return errors.New("profile: 网关未暴露调用面(Registrar 缺 OpCaller)")
	}
	c.s.gw = caller
	return nil
}

type OpenParams struct {
	Namespace string        `json:"namespace"`
	Item      platform.Item `json:"item"`
}

// Open 从搜索结果条目打开作者主页:身份按平台从条目解析,tab 复用换目标。
func (s *Service) Open(_ context.Context, p OpenParams) error {
	p.Namespace = strings.TrimSpace(p.Namespace)
	if p.Namespace == "" {
		return errors.New("open 需要 namespace 参数")
	}
	target, err := targetOf(p.Namespace, p.Item)
	if err != nil {
		return err
	}
	return s.opener.OpenProfile(target.Name, target)
}

// Target 是主页页面的挂载入口:取本 tab 的目标(没有则 nil)。
func (s *Service) Target(_ context.Context, instanceID string) (*ProfileTarget, error) {
	t, ok := s.opener.ProfileTarget(instanceID)
	if !ok {
		return nil, nil
	}
	if len(t.Sections) == 0 {
		t.Sections = sectionsOf(t.Platform)
	}
	wrapped := s.imgProxy.wrapTarget(t)
	return &wrapped, nil
}

type VideosParams struct {
	InstanceID string `json:"instanceId"`
	Cursor     string `json:"cursor,omitempty"` // 空 = 首页
}

type VideosResult struct {
	Items   []platform.Item `json:"items"`
	HasMore *bool           `json:"hasMore,omitempty"`
	Cursor  *string         `json:"cursor,omitempty"`
	Total   *int            `json:"total,omitempty"`
}

// Videos 拉主页的视频/回看列表(平台渠道路由见 identity.go,游标原样透传)。
func (s *Service) Videos(ctx context.Context, p VideosParams) (VideosResult, error) {
	return s.fetchFeed(ctx, p, videosSource)
}

// Social 拉主页的用户动态/图文笔记列表(bili / weibo / xhs)。
func (s *Service) Social(ctx context.Context, p VideosParams) (VideosResult, error) {
	return s.fetchFeed(ctx, p, socialSource)
}

type sourceResolver func(ProfileTarget) (string, platform.SourceInfo, error)

func (s *Service) fetchFeed(ctx context.Context, p VideosParams, resolve sourceResolver) (VideosResult, error) {
	target, ok := s.opener.ProfileTarget(p.InstanceID)
	if !ok {
		return VideosResult{}, errors.New("该 tab 没有个人主页目标")
	}
	if s.gw == nil {
		return VideosResult{}, errors.New("profile 未激活(缺网关调用面)")
	}
	if target.UID == "" && target.RoomID != "" {
		if uid := s.resolveUIDFromRoom(ctx, target); uid != "" {
			target.UID = uid
		}
	}
	channel, info, err := resolve(target)
	if err != nil {
		return VideosResult{}, err
	}
	payload := map[string]any{"channel": channel, "info": info}
	if cursor := strings.TrimSpace(p.Cursor); cursor != "" {
		payload["cursor"] = cursor
	}
	params, err := json.Marshal(payload)
	if err != nil {
		return VideosResult{}, err
	}
	raw, err := s.gw.Call(ctx, target.Platform+".fetch", params)
	if err != nil {
		return VideosResult{}, err
	}
	switch v := raw.(type) {
	case platform.FetchPage:
		return VideosResult{Items: s.imgProxy.wrapItems(nonNilItems(v.Items)), HasMore: v.HasMore, Cursor: v.Cursor, Total: v.Total}, nil
	case platform.FetchResult:
		return VideosResult{Items: s.imgProxy.wrapItems(nonNilItems(v.Items)), HasMore: v.HasMore, Cursor: v.Cursor, Total: v.Total}, nil
	default:
		return VideosResult{}, fmt.Errorf("fetch 返回类型异常(%T)", raw)
	}
}

type SocialDetailParams struct {
	InstanceID string        `json:"instanceId"`
	Item       platform.Item `json:"item"`
}

// SocialDetail 补全单条社交动态/笔记详情（xhs 全文多图 / weibo 长文展示；bili 等直接透传）。
func (s *Service) SocialDetail(ctx context.Context, p SocialDetailParams) (platform.Item, error) {
	target, ok := s.opener.ProfileTarget(p.InstanceID)
	if !ok {
		return p.Item, errors.New("该 tab 没有个人主页目标")
	}
	var channel string
	var info platform.SourceInfo
	switch target.Platform {
	case "xhs":
		noteID := strings.TrimPrefix(p.Item.ID, "xhs-note-")
		if noteID == "" || noteID == p.Item.ID {
			noteID = firstGroup(xhsExploreIDRe, ptrString(p.Item.URL))
		}
		if noteID == "" {
			return s.imgProxy.wrapItem(p.Item), errors.New("缺少小红书笔记 ID")
		}
		channel = "xhs:note_detail"
		info = platform.SourceInfo{
			"noteId":    noteID,
			"url":       ptrString(p.Item.URL),
			"xsecToken": ptrString(p.Item.XsecToken),
		}
	case "weibo":
		id := firstGroup(weiboPostIDRe, ptrString(p.Item.URL))
		if id == "" {
			id = strings.TrimPrefix(p.Item.ID, "weibo-")
		}
		if id == "" {
			return s.imgProxy.wrapItem(p.Item), errors.New("缺少微博动态 ID")
		}
		channel = "weibo:detail"
		info = platform.SourceInfo{"id": id}
	default:
		return s.imgProxy.wrapItem(p.Item), nil
	}
	if s.gw == nil {
		return s.imgProxy.wrapItem(p.Item), errors.New("profile 未激活(缺网关调用面)")
	}
	params, err := json.Marshal(map[string]any{"channel": channel, "info": info})
	if err != nil {
		return s.imgProxy.wrapItem(p.Item), err
	}
	raw, err := s.gw.Call(ctx, target.Platform+".fetch", params)
	if err != nil {
		return s.imgProxy.wrapItem(p.Item), err
	}
	items := itemsOfFetch(raw)
	if len(items) == 0 {
		return s.imgProxy.wrapItem(p.Item), errors.New("未获取到详情内容")
	}
	return s.imgProxy.wrapItem(mergeSocialDetail(p.Item, items[0])), nil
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

func (s *Service) resolveUIDFromRoom(ctx context.Context, target ProfileTarget) string {
	var channel string
	switch target.Platform {
	case "bili":
		channel = "bili:live"
	case "douyin":
		channel = "live:douyin"
	default:
		return ""
	}
	params, err := json.Marshal(map[string]any{
		"channel": channel,
		"info":    map[string]string{"roomIds": target.RoomID},
	})
	if err != nil {
		return ""
	}
	raw, err := s.gw.Call(ctx, target.Platform+".fetch", params)
	if err != nil {
		return ""
	}
	var items []platform.Item
	switch v := raw.(type) {
	case platform.FetchPage:
		items = v.Items
	case platform.FetchResult:
		items = v.Items
	}
	if len(items) > 0 && items[0].Author != nil && items[0].Author.Handle != nil {
		return strings.TrimSpace(*items[0].Author.Handle)
	}
	return ""
}

func nonNilItems(items []platform.Item) []platform.Item {
	if items == nil {
		return []platform.Item{}
	}
	return items
}
