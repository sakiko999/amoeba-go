// Play 参数校验与网关链(services smoke 之外的行为基线)。播放统一走 H5:
// 任何非空流列表都进 H5Target,页面侧再按流类型选引擎。

package player

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"mygo-host/platform"
)

type recordingOpener struct {
	title, url, quality string
	h5Open              bool
	h5                  H5Target
	targets             map[string]H5Target
}

func (o *recordingOpener) OpenPlayerH5(title string, target H5Target) error {
	o.h5Open = true
	o.h5 = target
	o.title = title
	return nil
}

func (o *recordingOpener) Target(instanceID string) (H5Target, bool) {
	t, ok := o.targets[instanceID]
	return t, ok
}

func TestPlayParamsValidation(t *testing.T) {
	svc, _, err := NewService(&recordingOpener{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []PlayParams{{}, {Namespace: "twitch"}, {URL: "https://x"}} {
		if err := svc.Play(context.Background(), p); err == nil {
			t.Errorf("Play(%+v) 应报参数错误", p)
		}
	}
}

// fakeGateway 同时实现 Registrar 与 OpCaller(与 *gateway.Gateway 同面)。
type fakeGateway struct {
	result any
	err    error
	op     string
}

func (g *fakeGateway) Register(platform.Spec) error { return nil }

func (g *fakeGateway) Call(_ context.Context, op string, _ json.RawMessage) (any, error) {
	g.op = op
	return g.result, g.err
}

// 激活后 Play 经网关调用 <ns>.play,流列表原样带进 H5Target(页面侧选引擎)。
func TestPlayThroughGateway(t *testing.T) {
	opener := &recordingOpener{}
	svc, comp, err := NewService(opener)
	if err != nil {
		t.Fatal(err)
	}
	gw := &fakeGateway{result: platform.PlayOpResult{ID: "1", Streams: []platform.Stream{
		{URL: "https://cdn/v.mpd", Format: new("dash"), DashManifest: new("<mpd/>")},
		{URL: "https://cdn/v.m3u8", Format: new("hls"), Quality: new("原画")},
	}}}
	if err := comp.Activate(gw); err != nil {
		t.Fatal(err)
	}
	err = svc.Play(context.Background(), PlayParams{
		Namespace: "bilibili", URL: "https://www.bilibili.com/video/BV1", Title: "视频", Kind: "video",
	})
	if err != nil {
		t.Fatal(err)
	}
	if gw.op != "bilibili.play" {
		t.Errorf("网关 op = %q, want bilibili.play", gw.op)
	}
	if !opener.h5Open || len(opener.h5.Streams) != 2 || opener.h5.Kind != "video" ||
		opener.h5.Title != "视频" || opener.h5.Namespace != "bilibili" {
		t.Errorf("h5 target = %+v (open=%v)", opener.h5, opener.h5Open)
	}
}

// Danmaku 把平台返回的进程内流接成 Channel 批次;ctx 取消时方法返回并退订。
// 零值 Channel 的 Send 返回 ErrChannelClosed(不 panic),可验证桥接与退订。
func TestDanmakuBridgesChannel(t *testing.T) {
	svc, comp, err := NewService(&recordingOpener{})
	if err != nil {
		t.Fatal(err)
	}
	var unsubscribed bool
	var sent int
	gw := &fakeGateway{result: platform.DanmakuOpResult{
		ID: "1",
		Subscribe: func(onItems func([]platform.DanmakuItem)) func() {
			sent++
			onItems([]platform.DanmakuItem{{Text: "hi"}})
			return func() { unsubscribed = true }
		},
	}}
	if err := comp.Activate(gw); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	ch := &mygo.Channel[[]platform.DanmakuItem]{}
	done := make(chan error, 1)
	go func() {
		done <- svc.Danmaku(ctx, DanmakuParams{Namespace: "douyin", URL: "https://live.douyin.com/1"}, ch)
	}()
	for sent == 0 {
		select {
		case <-time.After(2 * time.Second):
			t.Fatal("未订阅弹幕流")
		case <-time.After(5 * time.Millisecond):
		}
	}
	if gw.op != "douyin.danmaku" {
		t.Errorf("op = %q", gw.op)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("Danmaku = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ctx 取消后 Danmaku 未返回")
	}
	if !unsubscribed {
		t.Error("ctx 取消应退订")
	}
}

// 平台返回空流列表时报错,不打开播放 tab。
func TestPlayNoStreams(t *testing.T) {
	opener := &recordingOpener{}
	svc, comp, err := NewService(opener)
	if err != nil {
		t.Fatal(err)
	}
	if err := comp.Activate(&fakeGateway{result: platform.PlayOpResult{}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Play(context.Background(), PlayParams{Namespace: "x", URL: "https://x"}); err == nil {
		t.Error("无流应报错")
	}
	if opener.h5Open {
		t.Error("无流不应打开播放 tab")
	}
}

// Target 透传宿主存下的播放目标;没有目标时返回 nil(页面显示空态)。
func TestTargetLookup(t *testing.T) {
	opener := &recordingOpener{targets: map[string]H5Target{
		"player-h5-1": {InstanceID: "player-h5-1", URL: "https://x"},
	}}
	svc, _, err := NewService(opener)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Target(context.Background(), "player-h5-1")
	if err != nil || got == nil || got.URL != "https://x" {
		t.Fatalf("Target = %+v, %v", got, err)
	}
	none, err := svc.Target(context.Background(), "missing")
	if err != nil {
		t.Fatal(err)
	}
	if none != nil {
		t.Errorf("没有目标时应为 nil,得到 %+v", none)
	}
}

// 未激活(网关调用面缺失)时 Play 应报错而不是空指针。
func TestPlayRequiresActivation(t *testing.T) {
	svc, _, err := NewService(&recordingOpener{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Play(context.Background(), PlayParams{Namespace: "twitch", URL: "https://x"}); err == nil {
		t.Error("未激活时 Play 应报错")
	}
}
