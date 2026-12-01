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
	"time"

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
	imgProxy *platform.MediaProxy
	cache    platform.CacheStore
	settings *platform.Settings
	now      func() int64
}

// AttachCache 为个人主页服务注入统一 SQLite 缓存与配置中心（不挂为 *Service 导出方法以免干扰 BindAs）。
func AttachCache(s *Service, store platform.CacheStore, cfg *platform.Settings) {
	if s != nil {
		s.cache = store
		s.settings = cfg
	}
}

// NewService 返回页面绑定用的 Service 与参与拓扑激活的组件包装。
func NewService(opener Opener) (*Service, platform.Service, error) {
	m, err := platform.ParseServiceManifest(manifestRaw)
	if err != nil {
		return nil, nil, err
	}
	s := &Service{
		opener:   opener,
		imgProxy: platform.NewMediaProxy(),
		now:      func() int64 { return time.Now().UnixMilli() },
	}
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
	wrapped := wrapTargetMedia(s.imgProxy, t)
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

// SessionKey 生成 profile tab 对应的浏览器载具会话标识。
func SessionKey(instanceID string) string {
	return "profile:" + strings.TrimSpace(instanceID)
}

// Videos 拉主页的视频/回看列表(平台渠道路由见 identity.go,游标原样透传)。
func (s *Service) Videos(ctx context.Context, p VideosParams) (VideosResult, error) {
	res, ns, err := s.fetchFeed(ctx, p, videosSource)
	if err != nil {
		return VideosResult{}, err
	}
	if ns == "douyin" {
		res.Items = filterVideoFeedItems(res.Items)
	}
	return res, nil
}

// Social 拉主页的用户动态/图文笔记列表(bili / douyin / weibo / xhs)。
func (s *Service) Social(ctx context.Context, p VideosParams) (VideosResult, error) {
	res, _, err := s.fetchFeed(ctx, p, socialSource)
	return res, err
}

func filterVideoFeedItems(items []platform.Item) []platform.Item {
	out := make([]platform.Item, 0, len(items))
	for _, it := range items {
		if strings.HasPrefix(it.ID, "douyin:note:") ||
			(it.Kind == platform.KindSocial && (it.HasVideo == nil || !*it.HasVideo)) {
			continue
		}
		out = append(out, it)
	}
	return out
}

type sourceResolver func(ProfileTarget) (string, platform.SourceInfo, error)

func (s *Service) fetchFeed(ctx context.Context, p VideosParams, resolve sourceResolver) (VideosResult, string, error) {
	target, ok := s.opener.ProfileTarget(p.InstanceID)
	if !ok {
		return VideosResult{}, "", errors.New("该 tab 没有个人主页目标")
	}
	if s.gw == nil {
		return VideosResult{}, "", errors.New("profile 未激活(缺网关调用面)")
	}
	if target.UID == "" && target.RoomID != "" {
		if uid := s.resolveUIDFromRoom(ctx, target); uid != "" {
			target.UID = uid
		}
	}
	channel, info, err := resolve(target)
	if err != nil {
		return VideosResult{}, "", err
	}
	cursor := strings.TrimSpace(p.Cursor)
	cacheTTL := s.settings.FeedCacheTTL()
	identity := firstNonEmpty(target.UID, target.RoomID)
	cacheKey := FeedCacheKey(channel, identity)
	entityKey := target.Platform + ":" + identity
	if cursor == "" && s.cache != nil && cacheTTL > 0 && cacheKey != "" {
		if cached, hit := ReadFeedCache(ctx, s.cache, cacheKey); hit {
			return VideosResult{
				Items:   s.imgProxy.WrapItems(cached.Items),
				HasMore: cached.HasMore,
				Cursor:  cached.Cursor,
				Total:   cached.Total,
			}, target.Platform, nil
		}
	}
	fetchOne := func() (CachedFeedPage, error) {
		raw, err := s.callProfileFetch(ctx, p.InstanceID, target.Platform, channel, info, cursor)
		if err != nil {
			return CachedFeedPage{}, err
		}
		page := CachedFeedPage{
			Items:     raw.Items,
			HasMore:   raw.HasMore,
			Cursor:    raw.Cursor,
			Total:     raw.Total,
			FetchedAt: s.nowMs(),
		}
		if cursor == "" && s.cache != nil && cacheTTL > 0 && cacheKey != "" {
			WriteFeedCache(ctx, s.cache, cacheKey, target.Platform, entityKey, page, cacheTTL)
		}
		return page, nil
	}
	var page CachedFeedPage
	if cursor == "" && s.cache != nil && cacheTTL > 0 && cacheKey != "" {
		page, err = DoFeedFetch(cacheKey, fetchOne)
	} else {
		page, err = fetchOne()
	}
	if err != nil {
		return VideosResult{}, "", err
	}
	return VideosResult{
		Items:   s.imgProxy.WrapItems(nonNilItems(page.Items)),
		HasMore: page.HasMore,
		Cursor:  page.Cursor,
		Total:   page.Total,
	}, target.Platform, nil
}

func (s *Service) callProfileFetch(
	ctx context.Context,
	instanceID, ns, channel string,
	baseInfo platform.SourceInfo,
	cursor string,
) (VideosResult, error) {
	info := platform.SourceInfo{}
	for k, v := range baseInfo {
		info[k] = v
	}
	if instanceID != "" && (ns == "xhs" || ns == "douyin" || ns == "weibo") {
		info["sessionKey"] = SessionKey(instanceID)
	}
	payload := map[string]any{"channel": channel, "info": info}
	if cursor != "" {
		payload["cursor"] = cursor
	}
	params, err := json.Marshal(payload)
	if err != nil {
		return VideosResult{}, err
	}
	raw, err := s.gw.Call(ctx, ns+".fetch", params)
	if err != nil {
		return VideosResult{}, err
	}
	switch v := raw.(type) {
	case platform.FetchPage:
		return VideosResult{Items: nonNilItems(v.Items), HasMore: v.HasMore, Cursor: v.Cursor, Total: v.Total}, nil
	case platform.FetchResult:
		return VideosResult{Items: nonNilItems(v.Items), HasMore: v.HasMore, Cursor: v.Cursor, Total: v.Total}, nil
	default:
		return VideosResult{}, fmt.Errorf("fetch 返回类型异常(%T)", raw)
	}
}

func (s *Service) nowMs() int64 {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now().UnixMilli()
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
	detailKey, cacheable := SocialDetailKey(target.Platform, p.Item)
	detailTTL := s.settings.DetailCacheTTL()
	if cacheable && s.cache != nil && detailTTL > 0 {
		if entry, hit, err := s.cache.Get(ctx, detailKey); err == nil && hit {
			var cached platform.Item
			if json.Unmarshal(entry.Payload, &cached) == nil {
				return s.imgProxy.WrapItem(cached), nil
			}
		}
	}
	enriched, err := FetchSocialDetail(ctx, s.gw, target.Platform, p.Item)
	if err == nil && cacheable && s.cache != nil && detailTTL > 0 {
		if raw, mErr := json.Marshal(enriched); mErr == nil {
			nowMs := s.nowMs()
			entityKey := target.Platform + ":" + firstNonEmpty(target.UID, target.RoomID)
			_ = s.cache.Set(ctx, platform.CacheEntry{
				Key:       detailKey,
				Scope:     platform.CacheScopeDetail,
				Platform:  target.Platform,
				EntityKey: entityKey,
				Payload:   raw,
				FetchedAt: nowMs,
				ExpiresAt: nowMs + detailTTL.Milliseconds(),
			})
		}
	}
	return s.imgProxy.WrapItem(enriched), err
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

const roomUIDCacheTTL = 24 * time.Hour

func (s *Service) resolveUIDFromRoom(ctx context.Context, target ProfileTarget) string {
	cacheKey := "room:uid:" + target.Platform + ":" + target.RoomID
	if s.cache != nil {
		if entry, hit, err := s.cache.Get(ctx, cacheKey); err == nil && hit {
			if uid := strings.TrimSpace(string(entry.Payload)); uid != "" {
				return uid
			}
		}
	}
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
		uid := strings.TrimSpace(*items[0].Author.Handle)
		if uid != "" && s.cache != nil {
			nowMs := s.nowMs()
			_ = s.cache.Set(ctx, platform.CacheEntry{
				Key:       cacheKey,
				Scope:     platform.CacheScopeKV,
				Platform:  target.Platform,
				EntityKey: target.Platform + ":" + target.RoomID,
				Payload:   []byte(uid),
				FetchedAt: nowMs,
				ExpiresAt: nowMs + roomUIDCacheTTL.Milliseconds(),
			})
		}
		return uid
	}
	return ""
}

func nonNilItems(items []platform.Item) []platform.Item {
	if items == nil {
		return []platform.Item{}
	}
	return items
}
