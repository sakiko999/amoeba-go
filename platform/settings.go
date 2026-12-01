// 宿主与子组件统一配置存储:落盘到 storage.db 的 kv["settings"],经 ServiceContext.Settings
// 注入各平台与服务组件;所有读取方法均支持 nil receiver 兜底默认值。

package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"sync"
	"time"
)

// FetchMode 平台内容抓取方案(仅 http 或 browser,不做自动回退)。
type FetchMode string

const (
	FetchModeHTTP    FetchMode = "http"
	FetchModeBrowser FetchMode = "browser"
)

type GlobalSettings struct {
	Anonymous *bool `json:"anonymous,omitempty"`
}

type BrowserSettings struct {
	MaxInstances      int `json:"maxInstances"`      // 1..4, 默认 4
	WarmTTLSec        int `json:"warmTtlSec"`        // 0..600, 默认 180
	SessionIdleTTLSec int `json:"sessionIdleTtlSec"` // 15..600, 默认 90
	MaxSessions       int `json:"maxSessions"`       // 1..4, 默认 2
}

type CacheSettings struct {
	FeedTTLMin    int `json:"feedTtlMin"`    // 0..1440, 默认 15（0 = 关闭列表缓存）
	DetailTTLDays int `json:"detailTtlDays"` // 1..90, 默认 7
}

type PlatformSettings struct {
	FetchMode FetchMode `json:"fetchMode,omitempty"`
}

type SettingsData struct {
	Global    GlobalSettings              `json:"global"`
	Browser   BrowserSettings             `json:"browser"`
	Cache     CacheSettings               `json:"cache"`
	Platforms map[string]PlatformSettings `json:"platforms,omitempty"`
}

// DefaultSettingsData 返回缺省配置快照。
func DefaultSettingsData() SettingsData {
	return SettingsData{
		Browser: BrowserSettings{
			MaxInstances:      4,
			WarmTTLSec:        180,
			SessionIdleTTLSec: 90,
			MaxSessions:       2,
		},
		Cache: CacheSettings{
			FeedTTLMin:    15,
			DetailTTLDays: 7,
		},
		Platforms: map[string]PlatformSettings{},
	}
}

// Settings 是并发安全且落盘的配置中心。
type Settings struct {
	mu    sync.Mutex
	store SQLStore
	data  SettingsData
}

// NewSettings 加载或初始化配置;store 为 nil 时仅存内存。
func NewSettings(store SQLStore) *Settings {
	s := &Settings{
		store: store,
		data:  DefaultSettingsData(),
	}
	if store != nil {
		if raw, ok, err := store.KVGet(context.Background(), "settings"); err == nil && ok {
			var loaded SettingsData
			if json.Unmarshal([]byte(raw), &loaded) == nil {
				s.data = normalizeSettings(loaded)
			}
		}
	}
	return s
}

func (s *Settings) Snapshot() SettingsData {
	if s == nil {
		return DefaultSettingsData()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneSettingsData(s.data)
}

func (s *Settings) Update(fn func(*SettingsData)) (SettingsData, error) {
	if s == nil {
		return DefaultSettingsData(), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneSettingsData(s.data)
	if fn != nil {
		fn(&next)
	}
	next = normalizeSettings(next)
	if err := persistSettings(s.store, next); err != nil {
		return cloneSettingsData(s.data), err
	}
	s.data = next
	return cloneSettingsData(s.data), nil
}

func (s *Settings) Reset() (SettingsData, error) {
	return s.Update(func(d *SettingsData) {
		*d = DefaultSettingsData()
	})
}

// PlatformFetchMode 读取平台抓取方案;s 为 nil 或未配置时返回 defaultMode。
func (s *Settings) PlatformFetchMode(platformID string, defaultMode FetchMode) FetchMode {
	if defaultMode != FetchModeBrowser {
		defaultMode = FetchModeHTTP
	}
	if s == nil {
		return defaultMode
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg, ok := s.data.Platforms[platformID]; ok && isValidFetchMode(cfg.FetchMode) {
		return cfg.FetchMode
	}
	return defaultMode
}

func (s *Settings) SetPlatformFetchMode(platformID string, mode FetchMode) error {
	if !isValidFetchMode(mode) {
		return fmt.Errorf("不支持的抓取方案 %q", mode)
	}
	_, err := s.Update(func(d *SettingsData) {
		if d.Platforms == nil {
			d.Platforms = map[string]PlatformSettings{}
		}
		cur := d.Platforms[platformID]
		cur.FetchMode = mode
		d.Platforms[platformID] = cur
	})
	return err
}

func isValidFetchMode(m FetchMode) bool {
	return m == FetchModeHTTP || m == FetchModeBrowser
}

// FeedCacheTTL 返回列表与动态缓存的有效期（<=0 表示关闭）。
func (s *Settings) FeedCacheTTL() time.Duration {
	if s == nil {
		return time.Duration(DefaultSettingsData().Cache.FeedTTLMin) * time.Minute
	}
	s.mu.Lock()
	min := s.data.Cache.FeedTTLMin
	s.mu.Unlock()
	if min <= 0 {
		return 0
	}
	return time.Duration(min) * time.Minute
}

// DetailCacheTTL 返回详情全文持久化缓存的有效期。
func (s *Settings) DetailCacheTTL() time.Duration {
	if s == nil {
		return time.Duration(DefaultSettingsData().Cache.DetailTTLDays) * 24 * time.Hour
	}
	s.mu.Lock()
	days := s.data.Cache.DetailTTLDays
	s.mu.Unlock()
	if days <= 0 {
		days = DefaultSettingsData().Cache.DetailTTLDays
	}
	return time.Duration(days) * 24 * time.Hour
}

func normalizeSettings(in SettingsData) SettingsData {
	def := DefaultSettingsData()
	cacheUninitialized := in.Cache.DetailTTLDays == 0 && in.Cache.FeedTTLMin == 0
	out := SettingsData{
		Global: GlobalSettings{
			Anonymous: cloneBoolPtr(in.Global.Anonymous),
		},
		Browser: BrowserSettings{
			MaxInstances:      clampInt(in.Browser.MaxInstances, 1, 4, def.Browser.MaxInstances),
			WarmTTLSec:        clampOrDefault(in.Browser.WarmTTLSec, 0, 600, def.Browser.WarmTTLSec, in.Browser.MaxInstances == 0),
			SessionIdleTTLSec: clampInt(in.Browser.SessionIdleTTLSec, 15, 600, def.Browser.SessionIdleTTLSec),
			MaxSessions:       clampInt(in.Browser.MaxSessions, 1, 4, def.Browser.MaxSessions),
		},
		Cache: CacheSettings{
			FeedTTLMin:    clampOrDefault(in.Cache.FeedTTLMin, 0, 1440, def.Cache.FeedTTLMin, cacheUninitialized),
			DetailTTLDays: clampInt(in.Cache.DetailTTLDays, 1, 90, def.Cache.DetailTTLDays),
		},
		Platforms: map[string]PlatformSettings{},
	}
	for k, v := range in.Platforms {
		if isValidFetchMode(v.FetchMode) {
			out.Platforms[k] = PlatformSettings{FetchMode: v.FetchMode}
		}
	}
	return out
}

func clampInt(v, minV, maxV, fallback int) int {
	if v == 0 {
		return fallback
	}
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func clampOrDefault(v, minV, maxV, fallback int, uninitialized bool) int {
	if uninitialized && v == 0 {
		return fallback
	}
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func cloneBoolPtr(p *bool) *bool {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneSettingsData(in SettingsData) SettingsData {
	out := SettingsData{
		Global: GlobalSettings{
			Anonymous: cloneBoolPtr(in.Global.Anonymous),
		},
		Browser:   in.Browser,
		Cache:     in.Cache,
		Platforms: map[string]PlatformSettings{},
	}
	maps.Copy(out.Platforms, in.Platforms)
	return out
}

func persistSettings(store SQLStore, data SettingsData) error {
	if store == nil {
		return nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return store.KVSet(context.Background(), "settings", string(raw))
}
