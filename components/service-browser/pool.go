// 载具实例池:一个 profile 同一时刻至多一个载具进程(WebView2 user data
// folder 不能并发),同平台多任务通过引用计数共享进程,并发与隔离由 Bridge 的
// target keyLock 保证。空闲进程保持 about:blank 热备一段时间(避免短时间内冷启),
// 超时或池满(max=4)时按 LRU 停进程释放内存。

package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

const (
	maxCarrierInstances = 4
	warmProcessIdleTTL  = 3 * time.Minute
)

// instance 是一个载具进程及其 CDP 连接。
type instance struct {
	profile string
	svc     *Service
	bridge  *Bridge
	stop    func() error // 测试注入;nil 用 svc.Stop
}

func (i *instance) stopCarrier() error {
	if i.stop != nil {
		return i.stop()
	}
	return i.svc.Stop()
}

type pooled struct {
	inst      *instance
	refs      int
	starting  bool
	lastIdle  time.Time
	stopTimer *time.Timer
	// exited 标记 StopAll 已发生;启动完成后据此立刻停掉,不再入池。
	exited bool
}

// Pool 管理按 profile 隔离的载具进程集合。
type Pool struct {
	root    string
	logf    func(string, ...any)
	max     int
	warmTTL time.Duration

	newInstance func(ctx context.Context, profile string) (*instance, error)

	mu      sync.Mutex
	entries map[string]*pooled
	waiters int
	wake    chan struct{}
}

// NewPool 建池;载具实例由同一二进制 --browser-carrier 拉起。
func NewPool(root string, logf func(string, ...any)) *Pool {
	p := &Pool{
		root: root, logf: logf,
		max: maxCarrierInstances, warmTTL: warmProcessIdleTTL,
		entries: map[string]*pooled{}, wake: make(chan struct{}),
	}
	p.newInstance = p.startInstance
	return p
}

func (p *Pool) startInstance(_ context.Context, profile string) (*instance, error) {
	svc := newService(filepath.Join(p.root, profile), p.logf)
	if _, err := svc.Endpoint(context.Background()); err != nil {
		_ = svc.Stop()
		return nil, err
	}
	return &instance{profile: profile, svc: svc, bridge: NewBridge(svc, p.logf)}, nil
}

// Lease 是调用方对平台载具进程的引用租约;同一 profile 可并发持有多个 Lease,
// 最后一个 Release 后进程进入热备并在 warmTTL 到期后停止。
type Lease struct {
	pool    *Pool
	profile string
	inst    *instance
	once    sync.Once
}

func (l *Lease) Bridge() *Bridge { return l.inst.bridge }
func (l *Lease) Profile() string { return l.profile }
func (l *Lease) Release()        { l.once.Do(l.release) }

func (l *Lease) release() {
	p := l.pool
	p.mu.Lock()
	e := p.entries[l.profile]
	if e == nil || e.inst != l.inst || e.refs <= 0 {
		p.mu.Unlock()
		return
	}
	e.refs--
	if e.refs > 0 {
		p.mu.Unlock()
		return
	}
	e.lastIdle = time.Now()
	if (p.waiters > 0 && len(p.entries) >= p.max) || p.warmTTL <= 0 {
		delete(p.entries, l.profile)
		p.wakeAllLocked()
		p.mu.Unlock()
		_ = l.inst.stopCarrier()
		return
	}
	if e.stopTimer != nil {
		e.stopTimer.Stop()
	}
	e.stopTimer = time.AfterFunc(p.warmTTL, func() { p.reapWarm(l.profile, e) })
	p.wakeAllLocked()
	p.mu.Unlock()
}

// Acquire 为 profile 获取一个载具进程租约;已有同 profile 实例直接共享。
func (p *Pool) Acquire(ctx context.Context, profile string) (*Lease, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p.mu.Lock()
		if e := p.entries[profile]; e != nil {
			if e.starting {
				err := p.waitEntryLocked(ctx, e)
				p.mu.Unlock()
				if err != nil {
					return nil, err
				}
				continue
			}
			e.refs++
			if e.stopTimer != nil {
				e.stopTimer.Stop()
				e.stopTimer = nil
			}
			inst := e.inst
			p.mu.Unlock()
			return &Lease{pool: p, profile: profile, inst: inst}, nil
		}
		if len(p.entries) >= p.max {
			if err := p.evictOrWaitLocked(ctx); err != nil {
				return nil, err
			}
			continue
		}
		return p.startAndEnrollLocked(ctx, profile)
	}
}

func (p *Pool) evictOrWaitLocked(ctx context.Context) error {
	var victimProfile string
	var victim *pooled
	for prof, e := range p.entries {
		if e.refs == 0 && !e.starting && (victim == nil || e.lastIdle.Before(victim.lastIdle)) {
			victimProfile, victim = prof, e
		}
	}
	if victim != nil {
		if victim.stopTimer != nil {
			victim.stopTimer.Stop()
			victim.stopTimer = nil
		}
		delete(p.entries, victimProfile)
		inst := victim.inst
		p.wakeAllLocked()
		p.mu.Unlock()
		if inst != nil {
			_ = inst.stopCarrier()
		}
		return nil
	}
	ch := p.wake
	p.waiters++
	p.mu.Unlock()
	err := waitCh(ctx, ch)
	p.mu.Lock()
	p.waiters--
	p.mu.Unlock()
	return err
}

func (p *Pool) startAndEnrollLocked(ctx context.Context, profile string) (*Lease, error) {
	e := &pooled{starting: true}
	p.entries[profile] = e
	p.mu.Unlock()

	inst, err := p.newInstance(ctx, profile)
	if err == nil {
		err = ctx.Err()
	}
	p.mu.Lock()
	if e.exited {
		delete(p.entries, profile)
		p.wakeAllLocked()
		p.mu.Unlock()
		if inst != nil {
			_ = inst.stopCarrier()
		}
		return nil, fmt.Errorf("browser: 宿主退出,取消 %s 载具启动", profile)
	}
	if err != nil {
		delete(p.entries, profile)
		p.wakeAllLocked()
		p.mu.Unlock()
		if inst != nil {
			_ = inst.stopCarrier()
		}
		return nil, startupError(profile, err)
	}
	e.inst = inst
	e.starting = false
	e.refs = 1
	p.wakeAllLocked()
	p.mu.Unlock()
	return &Lease{pool: p, profile: profile, inst: inst}, nil
}

func (p *Pool) waitEntryLocked(ctx context.Context, _ *pooled) error {
	ch := p.wake
	p.waiters++
	p.mu.Unlock()
	err := waitCh(ctx, ch)
	p.mu.Lock()
	p.waiters--
	return err
}

func (p *Pool) reapWarm(profile string, target *pooled) {
	p.mu.Lock()
	if p.entries[profile] != target || target.refs > 0 || target.starting || time.Since(target.lastIdle) < p.warmTTL {
		p.mu.Unlock()
		return
	}
	delete(p.entries, profile)
	inst := target.inst
	p.wakeAllLocked()
	p.mu.Unlock()
	if inst != nil {
		_ = inst.stopCarrier()
	}
}

// Configure 热更新最大实例数与热备超时,并按新策略整理当前空闲实例。
func (p *Pool) Configure(maxInstances int, warmTTL time.Duration) {
	maxInstances = min(max(maxInstances, 1), 8)
	if warmTTL < 0 {
		warmTTL = 0
	}
	p.mu.Lock()
	p.max, p.warmTTL = maxInstances, warmTTL
	victims := p.reconcileWarmLocked()
	p.wakeAllLocked()
	p.mu.Unlock()
	for _, inst := range victims {
		_ = inst.stopCarrier()
	}
}

func (p *Pool) reconcileWarmLocked() []*instance {
	var victims []*instance
	type idleItem struct {
		profile string
		e       *pooled
	}
	var kept []idleItem
	now := time.Now()
	for prof, e := range p.entries {
		if e.refs > 0 || e.starting {
			continue
		}
		if e.stopTimer != nil {
			e.stopTimer.Stop()
			e.stopTimer = nil
		}
		elapsed := now.Sub(e.lastIdle)
		if p.warmTTL == 0 || elapsed >= p.warmTTL {
			delete(p.entries, prof)
			if e.inst != nil {
				victims = append(victims, e.inst)
			}
			continue
		}
		kept = append(kept, idleItem{prof, e})
	}
	if len(p.entries) > p.max && len(kept) > 0 {
		slices.SortFunc(kept, func(a, b idleItem) int {
			return a.e.lastIdle.Compare(b.e.lastIdle)
		})
		for _, it := range kept {
			if len(p.entries) <= p.max {
				break
			}
			delete(p.entries, it.profile)
			if it.e.inst != nil {
				victims = append(victims, it.e.inst)
			}
		}
	}
	for _, it := range kept {
		if p.entries[it.profile] != it.e {
			continue
		}
		remain := max(p.warmTTL-now.Sub(it.e.lastIdle), time.Millisecond)
		prof, entry := it.profile, it.e
		entry.stopTimer = time.AfterFunc(remain, func() { p.reapWarm(prof, entry) })
	}
	return victims
}

func startupError(profile string, err error) error {
	if errors.Is(err, errProfileLocked) {
		return fmt.Errorf("browser: %s 载具 profile 被占用: 请退出使用同一登录态的另一个宿主后重试", profile)
	}
	return fmt.Errorf("browser: 启动 %s 载具失败: %w", profile, err)
}

func waitCh(ctx context.Context, ch <-chan struct{}) error {
	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Pool) wakeAllLocked() {
	close(p.wake)
	p.wake = make(chan struct{})
}

// StopAll 停掉全部实例(宿主退出/重置)。
func (p *Pool) StopAll() {
	p.mu.Lock()
	entries := p.entries
	p.entries = map[string]*pooled{}
	for _, e := range entries {
		if e.stopTimer != nil {
			e.stopTimer.Stop()
		}
		e.exited = true
	}
	p.wakeAllLocked()
	p.mu.Unlock()
	for _, e := range entries {
		if e.inst != nil {
			_ = e.inst.stopCarrier()
		}
	}
}

// ResetAll 停掉全部实例并删除 profile 根目录(登录态/缓存全部清除)。
func (p *Pool) ResetAll(ctx context.Context) error {
	p.StopAll()
	var err error
	for range 20 {
		if err = os.RemoveAll(p.root); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("清理载具 profile 失败: %w", err)
}

// InstanceStatus 是一个运行中实例的诊断信息。
type InstanceStatus struct {
	Profile  string `json:"profile"`
	PID      int    `json:"pid,omitempty"`
	Port     int    `json:"port,omitempty"`
	Busy     bool   `json:"busy"`
	Refs     int    `json:"refs,omitempty"`
	Starting bool   `json:"starting,omitempty"`
	Warm     bool   `json:"warm,omitempty"` // 空闲热备中(仅保留 about:blank)
}

// PoolStatus 是池的只读状态。
type PoolStatus struct {
	Running   int              `json:"running"`
	Instances []InstanceStatus `json:"instances"`
}

// Status 只读当前实例,不启动任何进程。
func (p *Pool) Status() PoolStatus {
	type snap struct {
		item InstanceStatus
		svc  *Service
	}
	p.mu.Lock()
	snaps := make([]snap, 0, len(p.entries))
	for profile, e := range p.entries {
		item := InstanceStatus{
			Profile: profile, Busy: e.refs > 0, Refs: e.refs, Starting: e.starting,
			Warm: e.refs == 0 && !e.starting && e.inst != nil,
		}
		var svc *Service
		if e.inst != nil {
			svc = e.inst.svc
		}
		snaps = append(snaps, snap{item, svc})
	}
	p.mu.Unlock()
	out := PoolStatus{Instances: make([]InstanceStatus, 0, len(snaps))}
	for _, s := range snaps {
		if s.svc != nil {
			st := s.svc.Status()
			s.item.PID, s.item.Port = st.PID, st.Port
		}
		out.Instances = append(out.Instances, s.item)
	}
	out.Running = len(out.Instances)
	return out
}
