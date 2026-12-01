// 设置服务组件:管理全局偏好(主题/匿名模式)与各子组件配置(载具生命周期/平台抓取方案),
// 修改后立即持久化并热更新运行态,经 mygo.BindAs("Settings", svc) 暴露给前端页面。

package settings

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"mygo-host/platform"
)

//go:embed component.json
var manifestRaw []byte

type ThemeController interface {
	Theme() string
	SetTheme(theme string)
}

type BrowserRuntimeStatus struct {
	Running int `json:"running"`
	Warm    int `json:"warm"`
}

type BrowserController interface {
	Configure(maxInstances int, warmTTL, sessionTTL time.Duration, maxSessions int)
	Status() BrowserRuntimeStatus
	StopAll()
}

type CacheController interface {
	Stats(ctx context.Context) (platform.CacheStats, error)
	Clear(ctx context.Context) (int, error)
}

type PlatformOption struct {
	ID             string   `json:"id"`
	Label          string   `json:"label"`
	FetchMode      string   `json:"fetchMode"`
	SupportedModes []string `json:"supportedModes"`
	Scope          string   `json:"scope"`
	Note           string   `json:"note"`
}

type Snapshot struct {
	Theme         string                   `json:"theme"`
	Anonymous     bool                     `json:"anonymous"`
	Browser       platform.BrowserSettings `json:"browser"`
	BrowserStatus BrowserRuntimeStatus     `json:"browserStatus"`
	Cache         platform.CacheSettings   `json:"cache"`
	CacheStatus   platform.CacheStats      `json:"cacheStatus"`
	Platforms     []PlatformOption         `json:"platforms"`
}

type UpdateParams struct {
	Theme         *string                   `json:"theme,omitempty"`
	Anonymous     *bool                     `json:"anonymous,omitempty"`
	Browser       *platform.BrowserSettings `json:"browser,omitempty"`
	Cache         *platform.CacheSettings   `json:"cache,omitempty"`
	PlatformModes map[string]string         `json:"platformModes,omitempty"`
}

type Service struct {
	store       *platform.Settings
	creds       *platform.Credentials
	theme       ThemeController
	browser     BrowserController
	cache       CacheController
	defaultAnon bool
}

// AttachCache 为设置服务注入持久化缓存管理能力（不挂为 *Service 导出方法以免干扰 BindAs）。
func AttachCache(s *Service, ctrl CacheController) {
	if s != nil {
		s.cache = ctrl
	}
}

func NewService(store *platform.Settings, creds *platform.Credentials, theme ThemeController, browser BrowserController, defaultAnon bool) (*Service, platform.Service, error) {
	m, err := platform.ParseServiceManifest(manifestRaw)
	if err != nil {
		return nil, nil, err
	}
	if store == nil {
		return nil, nil, errors.New("settings: 缺少配置存储")
	}
	s := &Service{
		store:       store,
		creds:       creds,
		theme:       theme,
		browser:     browser,
		defaultAnon: defaultAnon,
	}
	return s, &component{s: s, m: m}, nil
}

type component struct {
	s *Service
	m platform.ServiceManifest
}

func (c *component) Manifest() platform.ServiceManifest { return c.m }
func (c *component) Activate(platform.Registrar) error { return nil }

func (s *Service) Get(ctx context.Context) (Snapshot, error) {
	return s.buildSnapshot(ctx, s.store.Snapshot()), nil
}

func (s *Service) Update(ctx context.Context, p UpdateParams) (Snapshot, error) {
	if p.Theme != nil && *p.Theme != "dark" && *p.Theme != "light" {
		return Snapshot{}, fmt.Errorf("不支持的主题 %q", *p.Theme)
	}
	for id, mode := range p.PlatformModes {
		if id != "douyin" && id != "weibo" {
			return Snapshot{}, fmt.Errorf("平台 %q 不支持切换抓取方案", id)
		}
		if mode != string(platform.FetchModeHTTP) && mode != string(platform.FetchModeBrowser) {
			return Snapshot{}, fmt.Errorf("平台 %s 不支持抓取方案 %q", id, mode)
		}
	}

	snap, err := s.store.Update(func(d *platform.SettingsData) {
		if p.Anonymous != nil {
			v := *p.Anonymous
			d.Global.Anonymous = &v
		}
		if p.Browser != nil {
			d.Browser = *p.Browser
		}
		if p.Cache != nil {
			d.Cache = *p.Cache
		}
		if len(p.PlatformModes) > 0 {
			if d.Platforms == nil {
				d.Platforms = map[string]platform.PlatformSettings{}
			}
			for id, mode := range p.PlatformModes {
				d.Platforms[id] = platform.PlatformSettings{FetchMode: platform.FetchMode(mode)}
			}
		}
	})
	if err != nil {
		return Snapshot{}, err
	}
	if p.Theme != nil && s.theme != nil {
		s.theme.SetTheme(*p.Theme)
	}
	if p.Anonymous != nil && s.creds != nil {
		s.creds.SetAnonymous(*p.Anonymous)
	}
	if p.Browser != nil {
		s.applyBrowserSettings(snap.Browser)
	}
	return s.buildSnapshot(ctx, snap), nil
}

func (s *Service) Reset(ctx context.Context) (Snapshot, error) {
	snap, err := s.store.Reset()
	if err != nil {
		return Snapshot{}, err
	}
	if s.creds != nil {
		s.creds.SetAnonymous(s.defaultAnon)
	}
	s.applyBrowserSettings(snap.Browser)
	return s.buildSnapshot(ctx, snap), nil
}

func (s *Service) StopBrowsers(ctx context.Context) (Snapshot, error) {
	if s.browser != nil {
		s.browser.StopAll()
	}
	return s.buildSnapshot(ctx, s.store.Snapshot()), nil
}

func (s *Service) ClearCache(ctx context.Context) (Snapshot, error) {
	if s.cache != nil {
		if _, err := s.cache.Clear(ctx); err != nil {
			return Snapshot{}, err
		}
	}
	return s.buildSnapshot(ctx, s.store.Snapshot()), nil
}

func (s *Service) applyBrowserSettings(cfg platform.BrowserSettings) {
	if s.browser == nil {
		return
	}
	s.browser.Configure(
		cfg.MaxInstances,
		time.Duration(cfg.WarmTTLSec)*time.Second,
		time.Duration(cfg.SessionIdleTTLSec)*time.Second,
		cfg.MaxSessions,
	)
}

func (s *Service) buildSnapshot(ctx context.Context, data platform.SettingsData) Snapshot {
	theme := "dark"
	if s.theme != nil && s.theme.Theme() != "" {
		theme = s.theme.Theme()
	}
	anon := s.defaultAnon
	if s.creds != nil {
		anon = s.creds.Anonymous()
	}
	var st BrowserRuntimeStatus
	if s.browser != nil {
		st = s.browser.Status()
	}
	var cs platform.CacheStats
	if s.cache != nil {
		if stats, err := s.cache.Stats(ctx); err == nil {
			cs = stats
		}
	}
	return Snapshot{
		Theme:         theme,
		Anonymous:     anon,
		Browser:       data.Browser,
		BrowserStatus: st,
		Cache:         data.Cache,
		CacheStatus:   cs,
		Platforms:     s.platformOptions(),
	}
}

func (s *Service) platformOptions() []PlatformOption {
	return []PlatformOption{
		{
			ID:             "douyin",
			Label:          "抖音",
			FetchMode:      string(s.store.PlatformFetchMode("douyin", platform.FetchModeHTTP)),
			SupportedModes: []string{string(platform.FetchModeHTTP), string(platform.FetchModeBrowser)},
			Scope:          "个人投稿列表与视频流详情",
			Note:           "严格按所选方案执行，失败时不自动回退。关键词搜索与扫码登录固定使用浏览器载具。",
		},
		{
			ID:             "weibo",
			Label:          "微博",
			FetchMode:      string(s.store.PlatformFetchMode("weibo", platform.FetchModeHTTP)),
			SupportedModes: []string{string(platform.FetchModeHTTP), string(platform.FetchModeBrowser)},
			Scope:          "用户动态列表（主页与翻页）",
			Note:           "严格按所选方案执行，失败时不自动回退。关键词搜索与扫码登录固定使用浏览器载具。",
		},
		{
			ID:             "xhs",
			Label:          "小红书",
			FetchMode:      string(platform.FetchModeBrowser),
			SupportedModes: []string{string(platform.FetchModeBrowser)},
			Scope:          "用户笔记列表、笔记详情与搜索",
			Note:           "接口强依赖页面端签名与风控指纹，固定使用浏览器载具会话。",
		},
	}
}
