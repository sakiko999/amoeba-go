// Package tabs 管理 tab 生命周期与原生外壳 UI（每个 tab = 一个 mygo.WebView）。
//   - 视图树只构建 active tab 的 webview；其余 tab 的 webview 不构建即隐藏，
//     页面保留（mygo 语义），切回瞬时可见
//   - 状态唯一权威源在这里；每次变更同步 UI signal 并广播 tabs.changed
//   - 会话按组件隔离：persist:page-<id> ⇔ NewSession("page-"+id)
package tabs

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	live "mygo-host/components/service-live"
	"mygo-host/components/service-player"
	"mygo-host/components/service-profile"
	"mygo-host/components/service-subscriptions"
	"mygo-host/registry"
)

// chromeBaseHeight 是原生标题栏 / Tab 栏的设计高度（DIP，对齐 Windows 11 标题栏比例）。
const chromeBaseHeight float32 = 40

// readyFallbackTimeout 是 OnDidFinishLoad 后等待前端首帧上报的最大兜底时长。
const readyFallbackTimeout = 300 * time.Millisecond

// Summary 是广播给页面（如 player-h5 后台可见性判断）的 tab 投影。
type Summary struct {
	InstanceID string `json:"instanceId"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Active     bool   `json:"active"`
	Loading    bool   `json:"loading"`
}

// Kind 是页面类型列表条目（Tabs.Kinds 与空态浏览菜单使用）。
type Kind struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Color string `json:"color"`
}

// ThemeInfo 是 host.state 事件与 Tabs.State 的负载。
type ThemeInfo struct {
	Theme string `json:"theme"`
}

// TabsChanged 在 tab 集合/顺序/激活态/加载态变化时广播到本窗口全部 webview 页面。
var TabsChanged = mygo.NewEvent[[]Summary]("tabs.changed")

// HostStateChanged 在主题变化时广播。
var HostStateChanged = mygo.NewEvent[ThemeInfo]("host.state")

// PlayerH5Play 在复用 player-h5 tab 播放新内容时广播（页面按 instanceId 过滤）。
var PlayerH5Play = mygo.NewEvent[player.H5Target]("player.h5.play")

// ProfileOpen 在复用个人主页 tab 换目标时广播（页面按 instanceId 过滤）。
var ProfileOpen = mygo.NewEvent[profile.ProfileTarget]("profile.open")

// LiveOpen 在复用同平台分区列表 tab 换目标时广播（页面按 instanceId 过滤）。
var LiveOpen = mygo.NewEvent[live.Target]("live.open")

// SubscriptionsChanged 在订阅实体集合或直播状态更新时广播到全部 webview 页面。
var SubscriptionsChanged = mygo.NewEvent[[]subscriptions.Entity]("subscriptions.changed")

type entry struct {
	instanceID string
	kind       string
	title      string
	color      string
	view       *mygo.WebView
	h5Target   *player.H5Target       // 非 nil = player-h5 页面 tab 的播放目标
	profile    *profile.ProfileTarget // 非 nil = 个人主页 tab 的主页目标
	live       *live.Target           // 非 nil = 分区直播列表 tab 的目标
	loading    bool
	err        string
	readyMu    sync.Mutex
	readyTimer *time.Timer
	titleSig   *ui.Signal[string]
	loadingSig *ui.Signal[bool]
	errSig     *ui.Signal[string]
}

func (e *entry) stopReadyTimer() {
	e.readyMu.Lock()
	if e.readyTimer != nil {
		e.readyTimer.Stop()
		e.readyTimer = nil
	}
	e.readyMu.Unlock()
}

// ThemeSource 是 Manager 对主题存储的最小依赖（main 包实现落盘）。
type ThemeSource interface {
	Theme() string
	Background() string
	ContentBackground() string
	Foreground() string
	Set(theme string) string
	Toggle() string
}

type Manager struct {
	comps     *registry.Manager
	theme     ThemeSource
	win       *mygo.Window
	tabsSig   *ui.Signal[[]*entry]
	activeSig *ui.Signal[*entry]
	themeSig  *ui.Signal[string]
	// ChromeHeight 是原生标题栏 / Tab 栏容器高度（DIP），与窗口 TitleBarHeight 一致。
	ChromeHeight float32
	entries      map[string]*entry
	order        []string
	active       string
	seq          int
	// Logf 由宿主注入（缺省丢弃）
	Logf func(format string, args ...any)
	// OnProfileClose 在关闭个人主页 tab 或复用该 tab 切换目标时触发。
	OnProfileClose func(instanceID string)
}

func NewManager(comps *registry.Manager, theme ThemeSource) *Manager {
	initialTheme := "dark"
	if theme != nil && theme.Theme() == "light" {
		initialTheme = "light"
	}
	return &Manager{
		comps:        comps,
		theme:        theme,
		tabsSig:      ui.NewSignalFunc([]*entry(nil), nil),
		activeSig:    ui.NewSignal[*entry](nil),
		themeSig:     ui.NewSignal(initialTheme),
		ChromeHeight: chromeBaseHeight,
		entries:      make(map[string]*entry),
		Logf:         func(string, ...any) {},
	}
}

func (m *Manager) postUI(fn func()) {
	if m.win == nil {
		fn()
		return
	}
	m.win.Update(fn)
}

func (m *Manager) orderedEntries() []*entry {
	out := make([]*entry, 0, len(m.order))
	for _, id := range m.order {
		if e := m.entries[id]; e != nil {
			out = append(out, e)
		}
	}
	return out
}

func (m *Manager) syncTabsUI() {
	list := m.orderedEntries()
	m.postUI(func() { m.tabsSig.Set(list) })
}

// MeasureChrome 按系统文本缩放计算标题栏初始高度（DIP），在创建窗口前调用，
// 使系统窗口控制按钮（TitleBarHeight）与缩放后的原生 Tab 栏高度一致。
func (m *Manager) MeasureChrome() {
	if ts := mygo.Theme.Preferences().TextScale; ts > 1 {
		m.ChromeHeight = float32(math.Round(float64(chromeBaseHeight) * ts))
	}
}

// Attach 绑定宿主窗口。
func (m *Manager) Attach(win *mygo.Window) { m.win = win }

// Start 应用窗口主题并打开默认首页 tab。
func (m *Manager) Start() error {
	m.applyTheme()
	m.emitChanged()
	if len(m.order) == 0 && m.comps.Get("home") != nil {
		if err := m.Create("home"); err != nil {
			return err
		}
	}
	return nil
}

// Create 打开页面组件 tab：若已存在同 kind 的 tab 则直接定位激活，避免重复打开。
func (m *Manager) Create(kind string) error {
	if id := m.findKind(kind); id != "" {
		m.Activate(id)
		return nil
	}
	_, err := m.create(kind, "", nil)
	return err
}

func (m *Manager) findKind(kind string) string {
	for _, id := range m.order {
		if e := m.entries[id]; e != nil && e.kind == kind {
			return id
		}
	}
	return ""
}

// create 是 Create 与 OpenPlayerH5 的公共创建路径；title 为空时取组件名。
func (m *Manager) create(kind, title string, h5 *player.H5Target) (*entry, error) {
	comp := m.comps.Get(kind)
	if comp == nil {
		return nil, fmt.Errorf("页面组件 %q 未安装或未就绪", kind)
	}
	if title == "" {
		title = comp.Manifest.Name
	}
	m.seq++
	instanceID := fmt.Sprintf("%s-%d", kind, m.seq)
	view, err := m.win.NewWebView(mygo.WebViewOptions{
		URL:             comp.Manifest.EntryURL(),
		BackgroundColor: m.theme.ContentBackground(),
		Page: mygo.PageOptions{
			Session:       mygo.NewSession("page-" + kind),
			PreloadScript: pageBridgeScript(instanceID, kind, m.theme.Theme()),
			// 播放页在新 tab 冷启动时没有用户手势；多直播同时播放依赖这一授权。
			Autoplay:             autoplayPolicy(kind),
			BackgroundThrottling: backgroundThrottlingPolicy(kind),
			DevTools:             mygo.DevToolsEnabled,
		},
	})
	if err != nil {
		return nil, err
	}
	color := comp.Manifest.Color
	if color == "" {
		color = "#7aa2f7"
	}
	e := &entry{
		instanceID: instanceID,
		kind:       kind,
		title:      title,
		color:      color,
		view:       view,
		h5Target:   h5,
		loading:    true,
		titleSig:   ui.NewSignal(title),
		loadingSig: ui.NewSignal(true),
		errSig:     ui.NewSignal(""),
	}
	view.Page().OnDidFinishLoad(func() {
		m.logf("tab %s（%s）已加载", instanceID, kind)
		if kind == "player-h5" {
			m.finishLoading(instanceID)
			return
		}
		e.readyMu.Lock()
		if e.readyTimer != nil {
			e.readyTimer.Stop()
		}
		if e.loading {
			e.readyTimer = time.AfterFunc(readyFallbackTimeout, func() {
				m.MarkReady(instanceID)
			})
		}
		e.readyMu.Unlock()
	})
	view.Page().OnDidFailLoad(func(loadErr *mygo.LoadError) {
		e.stopReadyTimer()
		desc := loadErr.Description
		m.logf("tab %s 加载失败: %s (%d)", instanceID, desc, loadErr.Code)
		e.loading = false
		e.err = desc
		m.postUI(func() {
			if e.loadingSig != nil {
				e.loadingSig.Set(false)
			}
			if e.errSig != nil {
				e.errSig.Set(desc)
			}
		})
		m.emitChanged()
	})
	m.entries[instanceID] = e
	m.order = append(m.order, instanceID)
	m.syncTabsUI()
	m.Activate(instanceID)
	return e, nil
}

// MarkReady 由前端首帧就绪或兜底定时器触发，切回主线程幂等撤除加载遮罩。
func (m *Manager) MarkReady(instanceID string) {
	m.postUI(func() { m.finishLoading(instanceID) })
}

func (m *Manager) finishLoading(instanceID string) {
	e, ok := m.entries[instanceID]
	if !ok {
		return
	}
	e.stopReadyTimer()
	if !e.loading {
		return
	}
	e.loading = false
	if e.loadingSig != nil {
		e.loadingSig.Set(false)
	}
	m.emitChanged()
}

// openDevTools 打开指定页面 tab 的开发者工具。
func (m *Manager) openDevTools(instanceID string) {
	if e, ok := m.entries[instanceID]; ok && e.view != nil {
		e.view.Page().OpenDevTools()
	}
}

// OpenActiveDevTools 打开当前激活页面 tab 的开发者工具。
func (m *Manager) OpenActiveDevTools() {
	if m.active != "" {
		m.openDevTools(m.active)
	}
}

// autoplayPolicy 为播放页及包含视频/配乐的社交浏览页放开自动播放，其余页面保持宿主默认策略。
func autoplayPolicy(kind string) mygo.Autoplay {
	switch kind {
	case "player-h5", "subscriptions", "profile":
		return mygo.AutoplayAllow
	default:
		return mygo.AutoplayUserGesture
	}
}

// backgroundThrottlingPolicy 只让播放页在后台继续跑；直播多开时后台 tab 也要持续拉流。
func backgroundThrottlingPolicy(kind string) mygo.BackgroundThrottling {
	if kind == "player-h5" {
		return mygo.ThrottlingOff
	}
	return mygo.ThrottlingOn
}

// OpenPlayerH5 打开(或复用)player-h5 页面 tab。点播保留单 tab 复用；直播按
// 房间各开一个 tab(同一房间仍复用)，这样多个直播间可以同时播放。
func (m *Manager) OpenPlayerH5(title string, target player.H5Target) error {
	for _, id := range m.order {
		e := m.entries[id]
		if e.kind != "player-h5" || !canReusePlayerTab(e.h5Target, target) {
			continue
		}
		target.InstanceID = id
		e.h5Target = &target
		if title != "" {
			e.title = title
			if e.titleSig != nil {
				m.postUI(func() { e.titleSig.Set(title) })
			}
		}
		m.Activate(id)
		PlayerH5Play.Emit(m.win, target)
		return nil
	}
	e, err := m.create("player-h5", title, &target)
	if err != nil {
		return err
	}
	target.InstanceID = e.instanceID
	return nil
}

// canReusePlayerTab 决定新播放目标能否落到已有播放 tab：空 tab 可复用；
// 直播只复用同一直播间，点播只复用点播 tab，避免点视频时中断直播。
func canReusePlayerTab(existing *player.H5Target, incoming player.H5Target) bool {
	if existing == nil {
		return true
	}
	if incoming.Kind == "live" {
		return existing.Kind == "live" && existing.URL == incoming.URL
	}
	return existing.Kind != "live"
}

// Target 取 player-h5 tab 的播放目标（页面挂载时调用；从新建菜单直接打开的没有目标）。
func (m *Manager) Target(instanceID string) (player.H5Target, bool) {
	e, ok := m.entries[instanceID]
	if !ok || e.h5Target == nil {
		return player.H5Target{}, false
	}
	return *e.h5Target, true
}

// OpenProfile 打开(或复用)个人主页页面 tab。同一创作者或空主页 tab 复用；
// 不同创作者各开一个独立 tab（避免从直播/搜索切看多个作者时互相覆盖）。
func (m *Manager) OpenProfile(title string, target profile.ProfileTarget) error {
	for _, id := range m.order {
		e := m.entries[id]
		if e.kind != "profile" || !canReuseProfileTab(e.profile, target) {
			continue
		}
		if e.profile != nil && (e.profile.Platform != target.Platform || e.profile.UID != target.UID) {
			m.notifyProfileClose(id)
		}
		target.InstanceID = id
		e.profile = &target
		if title != "" {
			e.title = title
			if e.titleSig != nil {
				m.postUI(func() { e.titleSig.Set(title) })
			}
		}
		m.Activate(id)
		ProfileOpen.Emit(m.win, target)
		return nil
	}
	e, err := m.create("profile", title, nil)
	if err != nil {
		return err
	}
	// webview 首次加载完成前页面脚本不会执行,这里补写目标无竞态。
	target.InstanceID = e.instanceID
	e.profile = &target
	return nil
}

// canReuseProfileTab 决定新个人主页目标能否复用已有 tab：空 tab 可复用；
// 同一平台且同一创作者身份（优先 UID，其次 RoomID，再次 URL）才复用。
func canReuseProfileTab(existing *profile.ProfileTarget, incoming profile.ProfileTarget) bool {
	if existing == nil {
		return true
	}
	if existing.Platform != incoming.Platform {
		return false
	}
	if existing.UID != "" && incoming.UID != "" {
		return existing.UID == incoming.UID
	}
	if existing.RoomID != "" && incoming.RoomID != "" {
		return existing.RoomID == incoming.RoomID
	}
	if existing.URL != "" && incoming.URL != "" {
		return existing.URL == incoming.URL
	}
	return false
}

// ProfileTarget 取个人主页 tab 的目标（页面挂载时调用；新建菜单直接打开的没有目标）。
func (m *Manager) ProfileTarget(instanceID string) (profile.ProfileTarget, bool) {
	e, ok := m.entries[instanceID]
	if !ok || e.profile == nil {
		return profile.ProfileTarget{}, false
	}
	return *e.profile, true
}

// OpenLive 打开（或复用）同平台分区直播列表 tab。
func (m *Manager) OpenLive(title, kind string, target live.Target) error {
	for _, id := range m.order {
		e := m.entries[id]
		if e.kind != kind {
			continue
		}
		target.InstanceID = id
		e.live = &target
		if title != "" {
			e.title = title
			if e.titleSig != nil {
				m.postUI(func() { e.titleSig.Set(title) })
			}
		}
		m.Activate(id)
		LiveOpen.Emit(m.win, target)
		return nil
	}
	e, err := m.create(kind, title, nil)
	if err != nil {
		return err
	}
	target.InstanceID = e.instanceID
	e.live = &target
	return nil
}

// LiveTarget 取分区直播列表 tab 的目标。
func (m *Manager) LiveTarget(instanceID string) (live.Target, bool) {
	e, ok := m.entries[instanceID]
	if !ok || e.live == nil {
		return live.Target{}, false
	}
	return *e.live, true
}

func (m *Manager) Activate(instanceID string) {
	active, ok := m.entries[instanceID]
	if !ok || m.active == instanceID {
		return
	}
	m.active = instanceID
	m.postUI(func() { m.activeSig.Set(active) })
	m.emitChanged()
}

func (m *Manager) Close(instanceID string) {
	e, ok := m.entries[instanceID]
	if !ok {
		return
	}
	delete(m.entries, instanceID)
	m.order = removeString(m.order, instanceID)
	e.stopReadyTimer()
	if e.kind == "profile" {
		m.notifyProfileClose(instanceID)
	}
	if e.view != nil && !e.view.IsDestroyed() {
		e.view.Destroy()
	}
	if m.active == instanceID {
		m.active = ""
		if rest := len(m.order); rest > 0 {
			m.active = m.order[rest-1]
		}
	}
	active := m.activeEntry()
	m.syncTabsUI()
	m.postUI(func() { m.activeSig.Set(active) })
	m.emitChanged()
}

// CloseActive 关闭当前激活的 tab。
func (m *Manager) CloseActive() {
	if m.active != "" {
		m.Close(m.active)
	}
}

// ActivateNext 按当前 tab 顺序向前/后循环切换（delta = +1 / -1）。
func (m *Manager) ActivateNext(delta int) {
	n := len(m.order)
	if n < 2 {
		return
	}
	idx := indexOf(m.order, m.active)
	if idx < 0 {
		idx = 0
	} else {
		idx = ((idx+delta)%n + n) % n
	}
	m.Activate(m.order[idx])
}

// ActivateIndex 按索引切换 tab（idx == 8 对应 Ctrl+9 跳转到最后一个）。
func (m *Manager) ActivateIndex(idx int) {
	n := len(m.order)
	if n == 0 || idx < 0 {
		return
	}
	if idx == 8 {
		idx = n - 1
	}
	if idx < n {
		m.Activate(m.order[idx])
	}
}

func (m *Manager) notifyProfileClose(instanceID string) {
	if m.OnProfileClose != nil {
		m.OnProfileClose(instanceID)
	}
}

func (m *Manager) CloseOthers(instanceID string) {
	if _, ok := m.entries[instanceID]; !ok {
		return
	}
	for _, id := range append([]string(nil), m.order...) {
		if id != instanceID {
			m.Close(id)
		}
	}
}

func (m *Manager) CloseRight(instanceID string) {
	idx := indexOf(m.order, instanceID)
	if idx < 0 {
		return
	}
	for _, id := range append([]string(nil), m.order[idx+1:]...) {
		m.Close(id)
	}
}

// Move 把 instanceID 移到 overInstanceID 当前的位置（对应拖拽排序）。
// 语义与 chrome 侧 dnd-kit 的 arrayMove 一致：移除后按原 to 下标插回——右移落在
// over 之后、左移落在 over 之前；多做 to-- 会导致右移一格被宿主视为不变，
// tabs.changed 回推后与乐观更新不一致（拖到最右端弹回一格）。
func (m *Manager) Move(instanceID, overInstanceID string) {
	from := indexOf(m.order, instanceID)
	to := indexOf(m.order, overInstanceID)
	if from < 0 || to < 0 || from == to {
		return
	}
	m.order = removeString(m.order, instanceID)
	m.order = insertString(m.order, to, instanceID)
	m.syncTabsUI()
	m.emitChanged()
}

func (m *Manager) Kinds() []Kind {
	pages := m.comps.Pages()
	kinds := make([]Kind, 0, len(pages))
	for _, c := range pages {
		color := c.Manifest.Color
		if color == "" {
			color = "#565f89"
		}
		kinds = append(kinds, Kind{ID: c.Manifest.ID, Title: c.Manifest.Name, Color: color})
	}
	return kinds
}

func (m *Manager) Theme() string {
	if m.theme == nil {
		return "dark"
	}
	return m.theme.Theme()
}

func (m *Manager) ThemeInfo() ThemeInfo { return ThemeInfo{Theme: m.Theme()} }

// SetTitle 更新 tab 条标题（页面经 window.tab.setTitle 调用）。
func (m *Manager) SetTitle(instanceID, title string) {
	e, ok := m.entries[instanceID]
	if !ok || e.title == title {
		return
	}
	e.title = title
	if e.titleSig != nil {
		m.postUI(func() { e.titleSig.Set(title) })
	}
	m.emitChanged()
}

// Ping 是页面 ↔ 宿主的 IPC 往返演示（sysinfo 页面用）。
func (m *Manager) Ping(instanceID, value string) (string, error) {
	e, ok := m.entries[instanceID]
	if !ok {
		return "", fmt.Errorf("tab %q 不存在", instanceID)
	}
	return fmt.Sprintf("pong:%s @ %s", value, e.kind), nil
}

// SetTheme 设置主题：持久化、窗口按钮明暗、全部 webview 底色、广播 host.state。
func (m *Manager) SetTheme(theme string) {
	next := m.theme.Set(theme)
	m.syncTheme(next)
}

// ToggleTheme 切换主题：持久化、窗口按钮明暗、全部 webview 底色、广播 host.state。
func (m *Manager) ToggleTheme() {
	next := m.theme.Toggle()
	m.syncTheme(next)
}

func (m *Manager) syncTheme(next string) {
	ApplyThemeSource(next)
	if m.win == nil {
		return
	}
	m.applyTheme()
	HostStateChanged.Emit(m.win, m.ThemeInfo())
}

// ApplyThemeSource 把 mygo 的全局亮暗源对齐宿主主题：页面 prefers-color-scheme、
// mygo 原生菜单跟随宿主而不是系统。注意 mygo 限制——运行期 SetSource 只影响之后
// 创建的 webview，已建页面的 UA 控件靠 theme.css 的 color-scheme（跟 .dark class）保证。
func ApplyThemeSource(theme string) {
	if theme == "light" {
		mygo.Theme.SetSource(mygo.ThemeLight)
	} else {
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
}

func (m *Manager) applyTheme() {
	if m.theme == nil {
		return
	}
	bg := m.theme.Background()
	nextTheme := m.theme.Theme()
	if m.win != nil {
		_ = m.win.SetBackgroundColor(bg)
		if nextTheme == "dark" {
			m.win.SetWindowButtonsTheme(mygo.ThemeDark)
		} else {
			m.win.SetWindowButtonsTheme(mygo.ThemeLight)
		}
	}
	content := m.theme.ContentBackground()
	for _, e := range m.entries {
		if e.view != nil {
			_ = e.view.SetBackgroundColor(content)
		}
	}
	m.postUI(func() { m.themeSig.Set(nextTheme) })
}

func (m *Manager) emitChanged() {
	if m.win == nil {
		return
	}
	TabsChanged.Emit(m.win, m.Summaries())
}

// EmitSubscriptionsChanged 向主窗口全部页面广播最新的已订阅实体快照。
func (m *Manager) EmitSubscriptionsChanged(list []subscriptions.Entity) {
	if m.win == nil {
		return
	}
	SubscriptionsChanged.Emit(m.win, list)
}

func (m *Manager) Summaries() []Summary {
	out := make([]Summary, 0, len(m.order))
	for _, id := range m.order {
		e := m.entries[id]
		out = append(out, Summary{
			InstanceID: e.instanceID,
			Kind:       e.kind,
			Title:      e.title,
			Active:     id == m.active,
			Loading:    e.loading,
		})
	}
	return out
}

// Logf 由宿主注入（缺省丢弃）。
func (m *Manager) logf(format string, args ...any) { m.Logf(format, args...) }

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

func removeString(list []string, s string) []string {
	out := list[:0]
	for _, v := range list {
		if v != s {
			out = append(out, v)
		}
	}
	return out
}

func insertString(list []string, i int, s string) []string {
	list = append(list, "")
	copy(list[i+1:], list[i:])
	list[i] = s
	return list
}
