// Fetch 参数契约与分区列表渠道路由测试（页面 → 宿主 → 网关）。

package live

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"mygo-host/platform"
)

type stubOpener struct {
	title  string
	kind   string
	target Target
}

func (o *stubOpener) OpenLive(title, kind string, target Target) error {
	o.title, o.kind, o.target = title, kind, target
	return nil
}

func (o *stubOpener) LiveTarget(string) (Target, bool) { return o.target, true }

type fakeGateway struct {
	op     string
	params json.RawMessage
}

func (g *fakeGateway) Register(platform.Spec) error { return nil }

func (g *fakeGateway) Call(_ context.Context, op string, params json.RawMessage) (any, error) {
	g.op, g.params = op, params
	return platform.FetchPage{}, nil
}

func newActivatedSvc(t *testing.T, opener Opener, gw *fakeGateway) *Service {
	t.Helper()
	svc, comp, err := NewService(opener)
	if err != nil {
		t.Fatal(err)
	}
	if err := comp.Activate(gw); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestFetchRoutesParams(t *testing.T) {
	gw := &fakeGateway{}
	svc := newActivatedSvc(t, &stubOpener{}, gw)
	if _, err := svc.Fetch(context.Background(), FetchParams{
		Namespace: " bili ",
		Channel:   "bili:live:hot",
		Info:      platform.SourceInfo{"x": "1"},
		Cursor:    "3",
		Existing:  20,
	}); err != nil {
		t.Fatal(err)
	}
	if gw.op != "bili.fetch" {
		t.Fatalf("op = %q, want bili.fetch", gw.op)
	}
	var payload struct {
		Channel  string            `json:"channel"`
		Info     map[string]string `json:"info"`
		Cursor   *string           `json:"cursor"`
		Existing *int              `json:"existing"`
	}
	if err := json.Unmarshal(gw.params, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Channel != "bili:live:hot" || payload.Info["x"] != "1" {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Cursor == nil || *payload.Cursor != "3" || payload.Existing == nil || *payload.Existing != 20 {
		t.Fatalf("cursor/existing = %v/%v", payload.Cursor, payload.Existing)
	}
}

func TestOpenCategoryRoutesPlatformPage(t *testing.T) {
	opener := &stubOpener{}
	svc := newActivatedSvc(t, opener, &fakeGateway{})
	svc.OpenCategory(context.Background(), OpenCategoryParams{
		Namespace: "twitch",
		Channel:   "twitch:category",
		Info:      platform.SourceInfo{"category": "gaming"},
		Title:     "Gaming",
	})
	if opener.kind != "twitch-category" || opener.target.Channel != "twitch:category" {
		t.Fatalf("opener = %+v", opener)
	}
	if err := svc.OpenCategory(context.Background(), OpenCategoryParams{Namespace: "x"}); err == nil ||
		!strings.Contains(err.Error(), "channel") {
		t.Fatalf("err = %v, want channel validation", err)
	}
}
