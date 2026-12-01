// Router 与 BrowserSession 单测:短任务 Do 即用即关、DoSession 保活与复用、
// 同平台并发互不阻塞、滑动空闲 TTL 淘汰、maxSessions LRU 淘汰及 CloseSession 清理。

package browser

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mygo-host/platform"
)

type routerHarness struct {
	pool   *Pool
	router *Router
	mu     sync.Mutex
	cdps   map[string]*fakeCDP
	closed map[string][]string
	starts map[string]int
}

func newRouterHarness(t *testing.T, sessionTTL time.Duration, maxSessions int) *routerHarness {
	t.Helper()
	h := &routerHarness{
		cdps:   map[string]*fakeCDP{},
		closed: map[string][]string{},
		starts: map[string]int{},
	}
	p := NewPool(t.TempDir(), t.Logf)
	p.warmTTL = time.Minute
	p.newInstance = func(_ context.Context, profile string) (*instance, error) {
		f := newFakeCDP(t)
		f.handle("Target.closeTarget", func(c cdpCommand) {
			var params struct {
				TargetID string `json:"targetId"`
			}
			_ = json.Unmarshal(c.Params, &params)
			h.mu.Lock()
			h.closed[profile] = append(h.closed[profile], params.TargetID)
			h.mu.Unlock()
			f.respond(c.ID, map[string]any{"success": true})
		})
		b := NewBridge(nil, t.Logf)
		b.connect = func(context.Context) (*cdpConn, error) {
			return f.dial(t, b.handleEvent), nil
		}
		h.mu.Lock()
		h.cdps[profile] = f
		h.starts[profile]++
		h.mu.Unlock()
		return &instance{
			profile: profile,
			bridge:  b,
			stop:    func() error { return nil },
		}, nil
	}
	r := NewRouter(p, t.Logf)
	r.sessionTTL = sessionTTL
	r.maxSessions = maxSessions
	h.pool = p
	h.router = r
	t.Cleanup(p.StopAll)
	return h
}

func (h *routerHarness) closedCount(profile string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.closed[profile])
}

func (h *routerHarness) startCount(profile string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.starts[profile]
}

func TestRouterDoClosesTargetImmediatelyWithoutDisturbingSession(t *testing.T) {
	h := newRouterHarness(t, time.Minute, 2)
	ctx := context.Background()

	// 先建立会话 target
	if err := h.router.DoSession(ctx, "profile:1", "https://www.xiaohongshu.com", func(platform.BrowserPage) error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if closed := h.closedCount("xhs"); closed != 0 {
		t.Fatalf("DoSession 不应提前关 target, closed=%d", closed)
	}

	// 同平台短任务 Do（如详情页）用完即关，不破坏会话 target
	if err := h.router.Do(ctx, "https://www.xiaohongshu.com", func(platform.BrowserPage) error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if closed := h.closedCount("xhs"); closed != 1 {
		t.Fatalf("Do 结束后应立即关闭自己的 target, closed=%d", closed)
	}
	if starts := h.startCount("xhs"); starts != 1 {
		t.Fatalf("应共享同一载具进程, starts=%d", starts)
	}

	// 再调用 DoSession 仍复用原 target（不新建第三个 target）
	if err := h.router.DoSession(ctx, "profile:1", "https://www.xiaohongshu.com", func(platform.BrowserPage) error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if h.cdps["xhs"].targets != 2 {
		t.Fatalf("总 target 创建数 = %d, want 2 (1 session + 1 ephemeral)", h.cdps["xhs"].targets)
	}
}

func TestRouterSessionAndDoConcurrentSamePlatform(t *testing.T) {
	h := newRouterHarness(t, time.Minute, 2)
	ctx := context.Background()

	entered := make(chan struct{})
	release := make(chan struct{})
	var doDone atomic.Bool

	go func() {
		_ = h.router.DoSession(ctx, "profile:1", "https://www.xiaohongshu.com", func(platform.BrowserPage) error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered

	err := h.router.Do(ctx, "https://www.xiaohongshu.com", func(platform.BrowserPage) error {
		doDone.Store(true)
		return nil
	})
	close(release)
	if err != nil {
		t.Fatal(err)
	}
	if !doDone.Load() {
		t.Fatal("DoSession 执行期间不应阻塞同平台短任务 Do")
	}
}

func TestRouterSessionIdleTTLAndNoExpireWhileActive(t *testing.T) {
	h := newRouterHarness(t, 70*time.Millisecond, 2)
	ctx := context.Background()

	// 执行时长超过 sessionTTL 时不应中途过期
	if err := h.router.DoSession(ctx, "profile:1", "https://www.douyin.com", func(platform.BrowserPage) error {
		time.Sleep(110 * time.Millisecond)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if closed := h.closedCount("douyin"); closed != 0 {
		t.Fatalf("执行中不应过期关闭, closed=%d", closed)
	}

	// 空闲超过 sessionTTL 后自动关闭 target 并释放 lease
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if h.closedCount("douyin") == 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if closed := h.closedCount("douyin"); closed != 1 {
		t.Fatalf("超时后未关闭会话 target, closed=%d", closed)
	}
	if st := h.pool.Status(); len(st.Instances) != 1 || st.Instances[0].Refs != 0 {
		t.Fatalf("会话过期后应释放池租约, status=%+v", st)
	}
}

func TestRouterSessionLRUEviction(t *testing.T) {
	h := newRouterHarness(t, time.Minute, 2)
	ctx := context.Background()

	if err := h.router.DoSession(ctx, "profile:1", "https://www.xiaohongshu.com", func(platform.BrowserPage) error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if err := h.router.DoSession(ctx, "profile:2", "https://www.douyin.com", func(platform.BrowserPage) error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	// 第三个会话挤掉最早的 profile:1 (xhs)
	if err := h.router.DoSession(ctx, "profile:3", "https://www.douyin.com", func(platform.BrowserPage) error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if closed := h.closedCount("xhs"); closed != 1 {
		t.Fatalf("应淘汰最早的 xhs 会话, closed=%d", closed)
	}
	if closed := h.closedCount("douyin"); closed != 0 {
		t.Fatalf("douyin 会话不应被淘汰, closed=%d", closed)
	}
}

func TestRouterCloseSessionIdleAndInflight(t *testing.T) {
	h := newRouterHarness(t, time.Minute, 2)
	ctx := context.Background()

	// 空闲关闭
	if err := h.router.DoSession(ctx, "profile:1", "https://www.xiaohongshu.com", func(platform.BrowserPage) error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := h.router.CloseSession(ctx, "profile:1"); err != nil {
		t.Fatal(err)
	}
	if closed := h.closedCount("xhs"); closed != 1 {
		t.Fatalf("CloseSession 后应关闭 target, closed=%d", closed)
	}

	// 在途关闭:CloseSession 等到 DoSession 返回后清理
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- h.router.DoSession(ctx, "profile:2", "https://www.xiaohongshu.com", func(platform.BrowserPage) error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered
	if err := h.router.CloseSession(ctx, "profile:2"); err != nil {
		t.Fatal(err)
	}
	if closed := h.closedCount("xhs"); closed != 1 {
		t.Fatalf("在途时不应提前关闭 target, closed=%d", closed)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if closed := h.closedCount("xhs"); closed != 2 {
		t.Fatalf("在途结束后应补关 target, closed=%d", closed)
	}
	if st := h.pool.Status(); len(st.Instances) != 1 || st.Instances[0].Refs != 0 {
		t.Fatalf("结束后应释放全部 lease, status=%+v", st)
	}
}

func TestRouterConfigureEvictsExcessSessions(t *testing.T) {
	h := newRouterHarness(t, time.Minute, 3)
	ctx := context.Background()

	if err := h.router.DoSession(ctx, "profile:1", "https://www.xiaohongshu.com", func(platform.BrowserPage) error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if err := h.router.DoSession(ctx, "profile:2", "https://www.douyin.com", func(platform.BrowserPage) error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	h.router.Configure(30*time.Second, 1)
	if closed := h.closedCount("xhs"); closed != 1 {
		t.Fatalf("Configure 缩减 maxSessions=1 应淘汰最早会话 xhs, closed=%d", closed)
	}
	if closed := h.closedCount("douyin"); closed != 0 {
		t.Fatalf("较新的 douyin 会话不应被淘汰, closed=%d", closed)
	}
}
