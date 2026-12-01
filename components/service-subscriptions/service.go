// Subscriptions 服务组件：已订阅实体的持久化管理、跨页广播、并发开播状态刷新与个人主页直达。

package subscriptions

import (
	"context"
	_ "embed"
	"errors"
	"strings"
	"time"

	"mygo-host/components/service-profile"
	"mygo-host/platform"
)

//go:embed component.json
var manifestRaw []byte

// Service 页面绑定面：经 mygo.BindAs("Subscriptions", svc) 暴露。
type Service struct {
	store       *store
	opener      profile.Opener
	gw          platform.OpCaller
	imgProxy    ImageProxy
	cacheStore  platform.CacheStore
	settings    *platform.Settings
	socialCache *socialCache
	socialSF    platform.Singleflight[cachedEntitySocial]
	onChange    func([]Entity)
	now         func() int64
}

// AttachCache 为订阅服务注入统一 SQLite 持久化缓存与配置中心（不挂为 *Service 导出方法以免干扰 BindAs）。
func AttachCache(s *Service, store platform.CacheStore, cfg *platform.Settings) {
	if s != nil {
		s.cacheStore = store
		s.settings = cfg
	}
}

// NewService 返回页面绑定用的 Service 与参与拓扑激活的组件包装（db 为 nil 时仅存内存）。
func NewService(db platform.SQLStore, opener profile.Opener, onChange func([]Entity)) (*Service, platform.Service, error) {
	m, err := platform.ParseServiceManifest(manifestRaw)
	if err != nil {
		return nil, nil, err
	}
	st, err := newStore(db)
	if err != nil {
		return nil, nil, err
	}
	s := &Service{
		store:       st,
		opener:      opener,
		socialCache: newSocialCache(),
		onChange:    onChange,
		now:         func() int64 { return time.Now().UnixMilli() },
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
		return errors.New("subscriptions: 网关未暴露调用面(Registrar 缺 OpCaller)")
	}
	c.s.gw = caller
	return nil
}

// List 返回所有已订阅实体列表。
func (s *Service) List(_ context.Context) ([]Entity, error) {
	return s.wrapEntities(s.store.list()), nil
}

// SubscribeItem 从搜索结果或直播间条目订阅实体。
func (s *Service) SubscribeItem(_ context.Context, p SubscribeItemParams) (Entity, error) {
	e, err := entityFromItem(p.Namespace, p.Item)
	if err != nil {
		return Entity{}, err
	}
	saved, snapshot, err := s.store.upsert(e, s.now())
	if err != nil {
		return Entity{}, err
	}
	s.notify(s.wrapEntities(snapshot))
	return s.wrapEntity(saved), nil
}

// SubscribeTarget 从个人主页目标或显式字段结构订阅实体。
func (s *Service) SubscribeTarget(_ context.Context, in EntityInput) (Entity, error) {
	e, err := entityFromInput(in)
	if err != nil {
		return Entity{}, err
	}
	saved, snapshot, err := s.store.upsert(e, s.now())
	if err != nil {
		return Entity{}, err
	}
	s.notify(s.wrapEntities(snapshot))
	return s.wrapEntity(saved), nil
}

// SubscribeManual 通过手动输入的链接、房间号或频道 ID 订阅实体，并尽力执行一次单条状态刷新。
func (s *Service) SubscribeManual(ctx context.Context, p ManualParams) (Entity, error) {
	e, err := parseManual(p.Platform, p.Input, p.Name)
	if err != nil {
		return Entity{}, err
	}
	saved, snapshot, err := s.store.upsert(e, s.now())
	if err != nil {
		return Entity{}, err
	}
	if s.gw != nil {
		nowMs := s.now()
		updates, _ := s.refreshEntities(ctx, []Entity{saved}, nowMs)
		if len(updates) > 0 {
			if updated, err := s.store.applyUpdates(updates); err == nil {
				snapshot = updated
				if refreshed, ok := updates[saved.Key]; ok {
					refreshed.AddedAt = saved.AddedAt
					saved = refreshed
				}
			}
		}
	}
	s.notify(s.wrapEntities(snapshot))
	return s.wrapEntity(saved), nil
}

// Unsubscribe 按规范 Key 取消订阅，并同步清理关联的列表与详情缓存。
func (s *Service) Unsubscribe(_ context.Context, key string) (bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return false, nil
	}
	entity, hadEntity := s.store.get(key)
	removed, snapshot, err := s.store.remove(key)
	if err != nil {
		return false, err
	}
	if removed {
		s.socialCache.delete(key)
		if s.cacheStore != nil {
			bg := context.Background()
			_, _ = s.cacheStore.DeleteByEntity(bg, key)
			if hadEntity {
				if uid := strings.TrimSpace(entity.UID); uid != "" {
					if altKey := entity.Platform + ":" + uid; altKey != key {
						_, _ = s.cacheStore.DeleteByEntity(bg, altKey)
					}
				}
				if feedKey, ok := socialFeedCacheKey(entity); ok && feedKey != "" {
					_ = s.cacheStore.Delete(bg, feedKey)
				}
			}
		}
		s.notify(s.wrapEntities(snapshot))
	}
	return removed, nil
}

// Refresh 并发刷新指定 Keys（空则刷新全部已订阅实体）的直播状态并返回完整列表。
func (s *Service) Refresh(ctx context.Context, keys []string) (RefreshResult, error) {
	all := s.store.list()
	nowMs := s.now()
	targets := filterTargets(all, keys)
	if len(targets) == 0 {
		wrapped := s.wrapEntities(all)
		return RefreshResult{Items: wrapped, CheckedAt: nowMs, LiveCount: countLive(wrapped)}, nil
	}
	updates, errs := s.refreshEntities(ctx, targets, nowMs)
	snapshot, err := s.store.applyUpdates(updates)
	if err != nil {
		return RefreshResult{}, err
	}
	wrapped := s.wrapEntities(snapshot)
	s.notify(wrapped)
	return RefreshResult{
		Items:     wrapped,
		CheckedAt: nowMs,
		LiveCount: countLive(wrapped),
		Errors:    errs,
	}, nil
}

// OpenProfile 将已订阅实体转为 ProfileTarget 并打开或复用个人主页 tab。
func (s *Service) OpenProfile(_ context.Context, key string) error {
	if s.opener == nil {
		return errors.New("subscriptions 未注入个人主页 Opener")
	}
	e, ok := s.store.get(strings.TrimSpace(key))
	if !ok {
		return errors.New("未找到该订阅实体")
	}
	target := profile.ProfileTarget{
		Platform:   e.Platform,
		Name:       e.Name,
		Avatar:     e.Avatar,
		RoomID:     e.RoomID,
		UID:        e.UID,
		URL:        e.URL,
		LiveTitle:  e.LiveTitle,
		LiveStatus: e.LiveStatus,
		LiveOnline: e.LiveOnline,
		LiveCover:  e.LiveCover,
	}
	return s.opener.OpenProfile(e.Name, target)
}

func (s *Service) notify(snapshot []Entity) {
	if s.onChange != nil {
		s.onChange(snapshot)
	}
}

func filterTargets(all []Entity, keys []string) []Entity {
	if len(keys) == 0 {
		return all
	}
	want := make(map[string]bool, len(keys))
	for _, k := range keys {
		if k = strings.TrimSpace(k); k != "" {
			want[k] = true
		}
	}
	var out []Entity
	for _, item := range all {
		if want[item.Key] {
			out = append(out, item)
		}
	}
	return out
}

func countLive(items []Entity) int {
	n := 0
	for _, item := range items {
		if item.LiveStatus == "live" {
			n++
		}
	}
	return n
}
