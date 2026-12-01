// Router 把平台层的 Browser / BrowserSession 调用映射到实例池:
//   - Do 是短任务:共享平台进程,通过 DoOnce 在返回前立刻关闭自己的 target;
//   - DoSession / CloseSession 是浏览会话:按 sessionKey 保活独立 target,
//     支持滑动空闲 TTL(90s)与全局上限(2 个 LRU)自动回收;
//   - Hold / DoAs / CloseTabAs 服务于扫码登录长流程。

package browser

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"mygo-host/platform"
)

const (
	// loginPinTTL 是登录会话占住平台实例的上限;页面关闭/崩溃没回调 CloseTabAs 时兜底释放。
	loginPinTTL           = 10 * time.Minute
	defaultSessionIdleTTL = 90 * time.Second
	defaultMaxSessions    = 2
	sessionCloseTimeout   = 5 * time.Second
)

var (
	_ platform.Browser        = (*Router)(nil)
	_ platform.BrowserSession = (*Router)(nil)
)

type pin struct {
	lease *Lease
	timer *time.Timer
}

type browserSession struct {
	key      string
	profile  string
	lease    *Lease
	lastUsed time.Time
	active   int
	closed   bool
	timer    *time.Timer
}

type Router struct {
	pool        *Pool
	logf        func(string, ...any)
	sessionTTL  time.Duration
	maxSessions int

	mu       sync.Mutex
	pinned   map[string]*pin
	sessions map[string]*browserSession
}

func NewRouter(pool *Pool, logf func(string, ...any)) *Router {
	if logf == nil && pool != nil {
		logf = pool.logf
	}
	return &Router{
		pool:        pool,
		logf:        logf,
		sessionTTL:  defaultSessionIdleTTL,
		maxSessions: defaultMaxSessions,
		pinned:      map[string]*pin{},
		sessions:    map[string]*browserSession{},
	}
}

// Do 在平台实例上执行一次短任务,返回前立刻关闭自己的 target。
func (r *Router) Do(ctx context.Context, origin string, fn func(platform.BrowserPage) error) error {
	profile, err := ProfileKey(origin)
	if err != nil {
		return err
	}
	norm, err := normalizeOrigin(origin)
	if err != nil {
		return err
	}
	lease, err := r.acquire(ctx, profile)
	if err != nil {
		return err
	}
	defer lease.Release()
	return lease.Bridge().DoOnce(ctx, norm, origin, fn)
}

// CloseTab 是空操作:Do 已在返回前精确关闭自己的 target。
func (r *Router) CloseTab(context.Context, string) error { return nil }

// DoSession 在按 sessionKey 保活的独立 page target 上执行任务(用于连续滚动翻页)。
func (r *Router) DoSession(ctx context.Context, sessionKey, origin string, fn func(platform.BrowserPage) error) error {
	if strings.TrimSpace(sessionKey) == "" {
		return errors.New("browser: DoSession 缺少 sessionKey")
	}
	if fn == nil {
		return errors.New("browser: DoSession 缺少回调")
	}
	profile, err := ProfileKey(origin)
	if err != nil {
		return err
	}
	s, err := r.acquireSession(ctx, sessionKey, profile)
	if err != nil {
		return err
	}
	defer r.finishSession(s)
	return s.lease.Bridge().DoAs(ctx, sessionKey, origin, fn)
}

// CloseSession 主动关闭会话 target 并释放对应进程租约,幂等。
func (r *Router) CloseSession(ctx context.Context, sessionKey string) error {
	r.mu.Lock()
	s := r.sessions[sessionKey]
	if s == nil {
		r.mu.Unlock()
		return nil
	}
	delete(r.sessions, sessionKey)
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.closed = true
	active := s.active
	r.mu.Unlock()
	if active > 0 {
		return nil
	}
	return r.closeSessionResources(ctx, s)
}

func (r *Router) acquireSession(ctx context.Context, key, profile string) (*browserSession, error) {
	r.mu.Lock()
	if s := r.sessions[key]; s != nil && !s.closed {
		if s.profile == profile {
			if s.timer != nil {
				s.timer.Stop()
				s.timer = nil
			}
			s.active++
			s.lastUsed = time.Now()
			r.mu.Unlock()
			return s, nil
		}
		delete(r.sessions, key)
		if s.timer != nil {
			s.timer.Stop()
			s.timer = nil
		}
		s.closed = true
		if s.active == 0 {
			r.mu.Unlock()
			_ = r.closeSessionResources(ctx, s)
			r.mu.Lock()
		}
	}
	victim := r.popLRUSessionLocked()
	r.mu.Unlock()
	if victim != nil {
		_ = r.closeSessionResources(ctx, victim)
	}

	lease, err := r.acquire(ctx, profile)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	if existing := r.sessions[key]; existing != nil && !existing.closed && existing.profile == profile {
		if existing.timer != nil {
			existing.timer.Stop()
			existing.timer = nil
		}
		existing.active++
		existing.lastUsed = time.Now()
		r.mu.Unlock()
		lease.Release()
		return existing, nil
	}
	s := &browserSession{key: key, profile: profile, lease: lease, lastUsed: time.Now(), active: 1}
	r.sessions[key] = s
	r.mu.Unlock()
	return s, nil
}

func (r *Router) popLRUSessionLocked() *browserSession {
	if r.maxSessions <= 0 || len(r.sessions) < r.maxSessions {
		return nil
	}
	var victim *browserSession
	for _, s := range r.sessions {
		if s.active == 0 && !s.closed && (victim == nil || s.lastUsed.Before(victim.lastUsed)) {
			victim = s
		}
	}
	if victim == nil {
		return nil
	}
	delete(r.sessions, victim.key)
	if victim.timer != nil {
		victim.timer.Stop()
		victim.timer = nil
	}
	victim.closed = true
	return victim
}

func (r *Router) finishSession(s *browserSession) {
	r.mu.Lock()
	s.active--
	s.lastUsed = time.Now()
	shouldClose := s.closed && s.active == 0
	if !s.closed && s.active == 0 {
		if r.sessionTTL <= 0 {
			delete(r.sessions, s.key)
			s.closed = true
			shouldClose = true
		} else {
			if s.timer != nil {
				s.timer.Stop()
			}
			s.timer = time.AfterFunc(r.sessionTTL, func() { r.expireSession(s) })
		}
	}
	r.mu.Unlock()
	if shouldClose {
		_ = r.closeSessionResources(context.Background(), s)
	}
}

func (r *Router) expireSession(target *browserSession) {
	r.mu.Lock()
	if r.sessions[target.key] != target || target.active > 0 || target.closed || time.Since(target.lastUsed) < r.sessionTTL {
		r.mu.Unlock()
		return
	}
	delete(r.sessions, target.key)
	target.closed = true
	r.mu.Unlock()
	_ = r.closeSessionResources(context.Background(), target)
}

// Configure 热更新会话空闲 TTL 与最大保活会话数,超限或已到期会话立即回收。
func (r *Router) Configure(sessionTTL time.Duration, maxSessions int) {
	if maxSessions < 1 {
		maxSessions = 1
	}
	if sessionTTL < 15*time.Second {
		sessionTTL = 15 * time.Second
	}
	r.mu.Lock()
	r.sessionTTL = sessionTTL
	r.maxSessions = maxSessions
	var victims []*browserSession
	for len(r.sessions) > r.maxSessions {
		v := r.popLRUSessionLocked()
		if v == nil {
			break
		}
		victims = append(victims, v)
	}
	now := time.Now()
	for key, s := range r.sessions {
		if s.active > 0 || s.closed {
			continue
		}
		if s.timer != nil {
			s.timer.Stop()
			s.timer = nil
		}
		elapsed := now.Sub(s.lastUsed)
		if elapsed >= r.sessionTTL {
			delete(r.sessions, key)
			s.closed = true
			victims = append(victims, s)
			continue
		}
		sess := s
		sess.timer = time.AfterFunc(r.sessionTTL-elapsed, func() { r.expireSession(sess) })
	}
	r.mu.Unlock()
	for _, v := range victims {
		_ = r.closeSessionResources(context.Background(), v)
	}
}

func (r *Router) closeSessionResources(ctx context.Context, s *browserSession) error {
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sessionCloseTimeout)
	defer cancel()
	err := s.lease.Bridge().CloseTabAs(closeCtx, s.key)
	s.lease.Release()
	return err
}

// DoAs 在 pin 住的登录实例上执行;未 pin 时作为一次性任务执行。
func (r *Router) DoAs(ctx context.Context, key, origin string, fn func(platform.BrowserPage) error) error {
	if lease := r.pinnedLease(key); lease != nil {
		return lease.Bridge().DoAs(ctx, key, origin, fn)
	}
	profile, err := ProfileKey(origin)
	if err != nil {
		return err
	}
	lease, err := r.acquire(ctx, profile)
	if err != nil {
		return err
	}
	defer lease.Release()
	return lease.Bridge().DoAs(ctx, key, origin, fn)
}

// Hold 为登录会话占住平台实例直到 CloseTabAs;超过 loginPinTTL 自动释放。
func (r *Router) Hold(ctx context.Context, key, origin string) error {
	profile, err := ProfileKey(origin)
	if err != nil {
		return err
	}
	r.mu.Lock()
	if r.pinned[key] != nil {
		r.mu.Unlock()
		return nil
	}
	r.mu.Unlock()

	lease, err := r.acquire(ctx, profile)
	if err != nil {
		return err
	}
	r.mu.Lock()
	if old := r.pinned[key]; old != nil {
		r.mu.Unlock()
		lease.Release()
		return nil
	}
	p := &pin{lease: lease}
	p.timer = time.AfterFunc(loginPinTTL, func() {
		if err := r.CloseTabAs(context.Background(), key); err != nil && r.logf != nil {
			r.logf("browser: 登录会话 %s 超时释放失败: %v", key, err)
		}
	})
	r.pinned[key] = p
	r.mu.Unlock()
	return nil
}

// CloseTabAs 关闭登录 target 并释放实例;未 pin 时为空操作。
func (r *Router) CloseTabAs(ctx context.Context, key string) error {
	r.mu.Lock()
	p := r.pinned[key]
	delete(r.pinned, key)
	r.mu.Unlock()
	if p == nil {
		return nil
	}
	if p.timer != nil {
		p.timer.Stop()
	}
	err := p.lease.Bridge().CloseTabAs(ctx, key)
	p.lease.Release()
	return err
}

// Cookies 在平台实例上读一次 cookie(短任务)。
func (r *Router) Cookies(ctx context.Context, origin string) ([]platform.BrowserCookie, error) {
	profile, err := ProfileKey(origin)
	if err != nil {
		return nil, err
	}
	lease, err := r.acquire(ctx, profile)
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	return lease.Bridge().AllCookies(ctx)
}

// CookiesAs 优先读 pin 住的登录实例,否则退化为一次短任务。
func (r *Router) CookiesAs(ctx context.Context, key, origin string) ([]platform.BrowserCookie, error) {
	if lease := r.pinnedLease(key); lease != nil {
		return lease.Bridge().AllCookies(ctx)
	}
	return r.Cookies(ctx, origin)
}

// ClearCookies 按 hosts 推导 profile,逐个清除(退出登录)。
func (r *Router) ClearCookies(ctx context.Context, hosts []string) (int, error) {
	total := 0
	for _, profile := range profilesForHosts(hosts) {
		lease, err := r.acquire(ctx, profile)
		if err != nil {
			return total, err
		}
		n, err := lease.Bridge().ClearCookies(ctx, hosts)
		lease.Release()
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

// SetCookies 按 cookie 域名分派到对应平台 profile(HTTP 登录回灌)。
func (r *Router) SetCookies(ctx context.Context, cookies []platform.BrowserCookie) error {
	groups := map[string][]platform.BrowserCookie{}
	for _, c := range cookies {
		host := strings.TrimPrefix(strings.TrimSpace(c.Domain), ".")
		if host == "" {
			continue
		}
		key, err := ProfileKey("https://" + host)
		if err != nil {
			continue
		}
		groups[key] = append(groups[key], c)
	}
	for profile, group := range groups {
		lease, err := r.acquire(ctx, profile)
		if err != nil {
			return err
		}
		err = lease.Bridge().SetCookies(ctx, group)
		lease.Release()
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Router) pinnedLease(key string) *Lease {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p := r.pinned[key]; p != nil {
		return p.lease
	}
	return nil
}

// acquire 把池错误归一成平台错误语义。
func (r *Router) acquire(ctx context.Context, profile string) (*Lease, error) {
	lease, err := r.pool.Acquire(ctx, profile)
	if err == nil {
		return lease, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, fmt.Errorf("%w: %v", platform.ErrBrowserUnavailable, err)
}

func profilesForHosts(hosts []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		h = strings.TrimPrefix(strings.TrimSpace(h), ".")
		if h == "" {
			continue
		}
		key, err := ProfileKey("https://" + h)
		if err != nil || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	return out
}
