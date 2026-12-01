// 池调度单测:同平台引用计数共享、空闲热备与超时回收、容量满 LRU 淘汰、全部忙碌时排队。
// 载具启动用假 newInstance 注入,不拉 WebView2。

package browser

import (
	"context"
	"sync"
	"testing"
	"time"
)

type poolHarness struct {
	p       *Pool
	mu      sync.Mutex
	created map[string]int
	stopped map[string]int
}

func newPoolHarness(t *testing.T, max int, warmTTL time.Duration) *poolHarness {
	t.Helper()
	h := &poolHarness{
		created: map[string]int{}, stopped: map[string]int{},
	}
	p := NewPool(t.TempDir(), t.Logf)
	p.max, p.warmTTL = max, warmTTL
	p.newInstance = func(_ context.Context, profile string) (*instance, error) {
		h.mu.Lock()
		h.created[profile]++
		h.mu.Unlock()
		return &instance{
			profile: profile,
			stop: func() error {
				h.mu.Lock()
				h.stopped[profile]++
				h.mu.Unlock()
				return nil
			},
		}, nil
	}
	h.p = p
	return h
}

func (h *poolHarness) counts(profile string) (created, stopped int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.created[profile], h.stopped[profile]
}

func TestPoolSharedRefsAndWarmTTL(t *testing.T) {
	h := newPoolHarness(t, 4, 80*time.Millisecond)
	ctx := context.Background()

	l1, err := h.p.Acquire(ctx, "xhs")
	if err != nil {
		t.Fatal(err)
	}
	l2, err := h.p.Acquire(ctx, "xhs")
	if err != nil {
		t.Fatal(err)
	}
	if l2.inst != l1.inst {
		t.Fatal("同 profile 并发应共享同一实例")
	}
	if st := h.p.Status(); len(st.Instances) != 1 || st.Instances[0].Refs != 2 || !st.Instances[0].Busy {
		t.Fatalf("共享租约状态 = %+v", st)
	}

	l1.Release()
	if st := h.p.Status(); len(st.Instances) != 1 || st.Instances[0].Refs != 1 || !st.Instances[0].Busy {
		t.Fatalf("释放一个租约后仍应 Busy: %+v", st)
	}

	l2.Release()
	if st := h.p.Status(); len(st.Instances) != 1 || st.Instances[0].Refs != 0 || !st.Instances[0].Warm || st.Instances[0].Busy {
		t.Fatalf("全释放后应进入 Warm 热备: %+v", st)
	}
	if created, stopped := h.counts("xhs"); created != 1 || stopped != 0 {
		t.Fatalf("热备期不应停进程: created=%d stopped=%d", created, stopped)
	}

	l3, err := h.p.Acquire(ctx, "xhs")
	if err != nil {
		t.Fatal(err)
	}
	if l3.inst != l1.inst {
		t.Fatal("热备期内应直接复用原实例")
	}
	l3.Release()

	// 等待超过 warmTTL 自动停止进程
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, stopped := h.counts("xhs"); stopped == 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if created, stopped := h.counts("xhs"); created != 1 || stopped != 1 {
		t.Fatalf("热备到期应停止进程: created=%d stopped=%d", created, stopped)
	}
	if st := h.p.Status(); st.Running != 0 {
		t.Fatalf("停止后池应清空: %+v", st)
	}
}

func TestPoolEvictsLRUWarmWhenFull(t *testing.T) {
	h := newPoolHarness(t, 2, time.Minute)
	ctx := context.Background()

	la, err := h.p.Acquire(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	lb, err := h.p.Acquire(ctx, "b")
	if err != nil {
		t.Fatal(err)
	}
	la.Release()
	time.Sleep(25 * time.Millisecond)
	lb.Release()

	lc, err := h.p.Acquire(ctx, "c")
	if err != nil {
		t.Fatal(err)
	}
	defer lc.Release()

	if _, stoppedA := h.counts("a"); stoppedA != 1 {
		t.Fatalf("应优先淘汰最早闲置的 a, stoppedA=%d", stoppedA)
	}
	if _, stoppedB := h.counts("b"); stoppedB != 0 {
		t.Fatalf("较新的 b 不应被淘汰, stoppedB=%d", stoppedB)
	}
}

func TestPoolCapacityWaitsWhenAllBusy(t *testing.T) {
	h := newPoolHarness(t, 2, time.Minute)
	ctx := context.Background()
	l1, err := h.p.Acquire(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	l2, err := h.p.Acquire(ctx, "b")
	if err != nil {
		t.Fatal(err)
	}
	defer l2.Release()

	got := make(chan *Lease, 1)
	go func() {
		l, _ := h.p.Acquire(ctx, "c")
		got <- l
	}()
	select {
	case <-got:
		t.Fatal("全部实例忙碌时不应再建新实例")
	case <-time.After(80 * time.Millisecond):
	}

	l1.Release()
	select {
	case l3 := <-got:
		if l3 == nil {
			t.Fatal("让位后应取得租约")
		}
		l3.Release()
	case <-time.After(2 * time.Second):
		t.Fatal("让位后仍排队")
	}
	if created, stopped := h.counts("a"); created != 1 || stopped != 1 {
		t.Fatalf("a created=%d stopped=%d, want 1/1", created, stopped)
	}
}

func TestPoolStopAll(t *testing.T) {
	h := newPoolHarness(t, 4, time.Minute)
	ctx := context.Background()
	l, err := h.p.Acquire(ctx, "douyin")
	if err != nil {
		t.Fatal(err)
	}
	_ = l
	h.p.StopAll()
	if created, stopped := h.counts("douyin"); created != 1 || stopped != 1 {
		t.Fatalf("created=%d stopped=%d, want 1/1", created, stopped)
	}
	if st := h.p.Status(); st.Running != 0 {
		t.Fatalf("StopAll 后 status = %+v", st)
	}
}

// 宿主在载具冷启动期间退出:启动完成后必须立刻停掉,不能把实例留在池外变成孤儿进程。
func TestPoolStopAllDuringStartup(t *testing.T) {
	h := newPoolHarness(t, 4, time.Minute)
	releaseStart := make(chan struct{})
	h.p.newInstance = func(_ context.Context, profile string) (*instance, error) {
		<-releaseStart
		h.mu.Lock()
		h.created[profile]++
		h.mu.Unlock()
		return &instance{profile: profile, stop: func() error {
			h.mu.Lock()
			h.stopped[profile]++
			h.mu.Unlock()
			return nil
		}}, nil
	}
	got := make(chan error, 1)
	go func() { _, err := h.p.Acquire(context.Background(), "douyin"); got <- err }()
	for i := 0; i < 100; i++ {
		h.p.mu.Lock()
		e := h.p.entries["douyin"]
		starting := e != nil && e.starting
		h.p.mu.Unlock()
		if starting {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	h.p.StopAll()
	close(releaseStart)
	if err := <-got; err == nil {
		t.Fatal("退出期间启动的实例不应成功入池")
	}
	if _, stopped := h.counts("douyin"); stopped != 1 {
		t.Fatalf("启动中退出应停掉载具, stopped=%d", stopped)
	}
}

func TestPoolConfigureTrimsWarmAndUpdatesTTL(t *testing.T) {
	h := newPoolHarness(t, 4, time.Minute)
	ctx := context.Background()

	la, err := h.p.Acquire(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	lb, err := h.p.Acquire(ctx, "b")
	if err != nil {
		t.Fatal(err)
	}
	la.Release()
	time.Sleep(20 * time.Millisecond)
	lb.Release()

	// 容量调低到 1 应立刻淘汰较早空闲的 a
	h.p.Configure(1, time.Minute)
	if _, stoppedA := h.counts("a"); stoppedA != 1 {
		t.Fatalf("Configure 缩小容量应淘汰 a, stoppedA=%d", stoppedA)
	}
	if _, stoppedB := h.counts("b"); stoppedB != 0 {
		t.Fatalf("b 应保留热备, stoppedB=%d", stoppedB)
	}

	// 热备时间设为 0 应立刻停掉剩余空闲实例
	h.p.Configure(1, 0)
	if _, stoppedB := h.counts("b"); stoppedB != 1 {
		t.Fatalf("Configure warmTTL=0 应立刻停止 b, stoppedB=%d", stoppedB)
	}
}
