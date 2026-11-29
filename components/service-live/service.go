// Live 服务组件：直播热门/分区页的数据面与同平台分区 tab 复用。
// 页面经 window.mygo.call("Live.Channels"/"Live.Fetch"/"Live.OpenCategory") 消费。

package live

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"mygo-host/platform"
)

//go:embed component.json
var manifestRaw []byte

// Target 是分区列表 tab 的当前目标（同平台复用）。
type Target struct {
	InstanceID string              `json:"instanceId"`
	Namespace  string              `json:"namespace"`
	Channel    string              `json:"channel"`
	Info       platform.SourceInfo `json:"info"`
}

// Opener 由 tabs.Manager 实现：打开或复用同平台分区列表 tab。
type Opener interface {
	OpenLive(title, kind string, target Target) error
	LiveTarget(instanceID string) (Target, bool)
}

type Service struct {
	opener Opener
	gw     platform.OpCaller
}

// NewService 返回页面绑定 Service 与参与拓扑激活的组件包装。
func NewService(opener Opener) (*Service, platform.Service, error) {
	m, err := platform.ParseServiceManifest(manifestRaw)
	if err != nil {
		return nil, nil, err
	}
	s := &Service{opener: opener}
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
		return errors.New("live: 网关未暴露调用面(Registrar 缺 OpCaller)")
	}
	c.s.gw = caller
	return nil
}

// Channels 返回平台 feed 渠道清单。
func (s *Service) Channels(ctx context.Context, namespace string) ([]platform.ChannelMeta, error) {
	namespace = strings.TrimSpace(namespace)
	if namespace == "" {
		return nil, errors.New("channels 需要 namespace 参数")
	}
	if s.gw == nil {
		return nil, errors.New("live 未激活(缺网关调用面)")
	}
	raw, err := s.gw.Call(ctx, namespace+".channels", nil)
	if err != nil {
		return nil, err
	}
	metas, ok := raw.([]platform.ChannelMeta)
	if !ok {
		return nil, fmt.Errorf("channels 返回类型异常(%T)", raw)
	}
	return metas, nil
}

// Target 是分区直播列表页的挂载入口：取本 tab 目标（新建菜单直接打开时 nil）。
func (s *Service) Target(_ context.Context, instanceID string) (*Target, error) {
	t, ok := s.opener.LiveTarget(instanceID)
	if !ok {
		return nil, nil
	}
	return &t, nil
}

type FetchParams struct {
	Namespace string              `json:"namespace"`
	Channel   string              `json:"channel"`
	Info      platform.SourceInfo `json:"info,omitempty"`
	Cursor    string              `json:"cursor,omitempty"`
	Existing  int                 `json:"existing,omitempty"`
}

// Fetch 调用平台渠道取一页数据。
func (s *Service) Fetch(ctx context.Context, p FetchParams) (any, error) {
	p.Namespace = strings.TrimSpace(p.Namespace)
	p.Channel = strings.TrimSpace(p.Channel)
	if p.Namespace == "" || p.Channel == "" {
		return nil, errors.New("fetch 需要 namespace 与 channel 参数")
	}
	if s.gw == nil {
		return nil, errors.New("live 未激活(缺网关调用面)")
	}
	payload := struct {
		Channel  string              `json:"channel"`
		Info     platform.SourceInfo `json:"info"`
		Cursor   *string             `json:"cursor,omitempty"`
		Existing *int                `json:"existing,omitempty"`
	}{Channel: p.Channel, Info: p.Info}
	if p.Cursor != "" {
		cursor := p.Cursor
		payload.Cursor = &cursor
		existing := p.Existing
		if existing < 0 {
			existing = 0
		}
		payload.Existing = &existing
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return s.gw.Call(ctx, p.Namespace+".fetch", raw)
}

type OpenCategoryParams struct {
	Namespace string              `json:"namespace"`
	Channel   string              `json:"channel"`
	Info      platform.SourceInfo `json:"info"`
	Title     string              `json:"title"`
}

// OpenCategory 打开（或复用）同平台分区直播列表 tab。
func (s *Service) OpenCategory(_ context.Context, p OpenCategoryParams) error {
	p.Namespace = strings.TrimSpace(p.Namespace)
	p.Channel = strings.TrimSpace(p.Channel)
	p.Title = strings.TrimSpace(p.Title)
	if p.Namespace == "" || p.Channel == "" || len(p.Info) == 0 {
		return errors.New("openCategory 需要 namespace、channel 与 info 参数")
	}
	if p.Title == "" {
		p.Title = "分区直播"
	}
	return s.opener.OpenLive(p.Title, pageKind(p.Namespace), Target{
		Namespace: p.Namespace,
		Channel:   p.Channel,
		Info:      p.Info,
	})
}

func pageKind(namespace string) string {
	return namespace + "-category"
}
