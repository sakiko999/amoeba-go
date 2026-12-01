// Package tabs 管理 tab 生命周期（每个 tab = 一个 mygo.WebView）。
//   - 视图树只构建 active tab 的 webview；其余 tab 的 webview 不构建即隐藏，
//     页面保留（mygo 语义），切回瞬时可见
//   - 状态唯一权威源在这里；每次变更 Invalidate 原生视图并广播 tabs.changed（chrome 消费）
//   - 会话按组件隔离：persist:page-<id> ⇔ NewSession("page-"+id)
package tabs

import (
	"fmt"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	live "mygo-host/components/service-live"
	"mygo-host/components/service-player"
	"mygo-host/components/service-profile"
	"mygo-host/components/service-subscriptions"
	"mygo-host/registry"
)

// chromeBaseHeight 是 100% 文本缩放下 tab 条（chrome webview）的设计高度；
// 实际容器高度 = 基准 × 系统文本缩放：WebView2 会把页面内容按 TextScale
// 放大，native 容器必须同步放大，否则 tab 条内容溢出被裁（MeasureChrome）。
const chromeBaseHeight float32 = 44

// Summary 是广播给 chrome 的 tab 投影。
type Summary struct {
	InstanceID string `json:"instanceId"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Active     bool   `json:"active"`
	Loading    bool   `json:"loading"`
}

// Kind 是“新建 tab”菜单的数据。
type Kind struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Color string `json:"color"`
}

// ThemeInfo 是 host.state 事件与 Tabs.State 的负载。
type ThemeInfo struct {
	Theme string `json:"theme"`
}

// ChromeInfo 是 chrome 页面初始化所需的标题栏度量（native UI 的 ui.TitleBar）。
// webview 页面拿不到 --mygo-titlebar-* CSS 变量，由 chrome 主动来取。
type ChromeInfo struct {
	InsetLeft  float32 `json:"insetLeft"`
	InsetRight float32 `json:"insetRight"`
	Height     float32 `json:"height"`
	Bottom     float32 `json:"bottom"`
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
	view       *mygo.WebView
	h5Target   *player.H5Target       // 非 nil = player-h5 页面 tab 的播放目标
	profile    *profile.ProfileTarget // 非 nil = 个人主页 tab 的主页目标
	live       *live.Target           // 非 nil = 分区直播列表 tab 的目标
	loading    bool
	err        string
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
	comps  *registry.Manager
	theme  ThemeSource
	win    *mygo.Window
	chrome *mygo.WebView
	bar    ui.TitleBar
	// ChromeHeight 是 chrome 容器高度（DIP），与窗口 TitleBarHeight 一致；
	// 由 MeasureChrome 在创建窗口前按系统文本缩放计算。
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
	return &Manager{
		comps:        comps,
		theme:        theme,
		ChromeHeight: chromeBaseHeight,
		entries:      make(map[string]*entry),
		Logf:         func(string, ...any) {},
	}
}

// MeasureChrome 按系统文本缩放计算 chrome 容器高度；App 就绪后、创建窗口前调用。
// 运行中改系统文本缩放不跟随（重启生效），与窗口 TitleBarHeight 的静态语义一致。
func (m *Manager) MeasureChrome() {
	if ts := mygo.Theme.Preferences().TextScale; ts > 1 {
		m.ChromeHeight = float32(math.Round(float64(chromeBaseHeight) * ts))
	}
}

// Attach 绑定宿主窗口并装好视图；随后调用 Start 创建 chrome。
func (m *Manager) Attach(win *mygo.Window) { m.win = win }

// Start 创建 chrome webview（mygo 前端），应用窗口主题并触发首帧。
func (m *Manager) Start() error {
	chrome, err := m.win.NewWebView(mygo.WebViewOptions{
		URL:             "/",
		BackgroundColor: m.theme.Background(),
		// WebView2 的自动播放与后台节流参数由首个页面决定；chrome 最先创建，
		// 在这里放开，后续 player-h5 tab 才能无手势起播并保持后台播放。
		Page: mygo.PageOptions{
			Autoplay:             mygo.AutoplayAllow,
			BackgroundThrottling: mygo.ThrottlingOff,
			DevTools:             mygo.DevToolsEnabled,
		},
	})
	if err != nil {
		return err
	}
	m.chrome = chrome
	chrome.Page().OnDidFinishLoad(func() {
		m.logf("chrome 已加载")
		m.win.Show() // 隐藏创建的窗口在 chrome 首帧就绪后再显示
	})
	chrome.Page().OnDidFailLoad(func(err *mygo.LoadError) {
		m.logf("chrome 加载失败: %s (%d)", err.Description, err.Code)
		m.win.Show() // 失败也必须显示窗口（错误态可诊断），否则窗口永远不出现
	})
	m.applyTheme()
	m.win.Invalidate()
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
	e := &entry{instanceID: instanceID, kind: kind, title: title, view: view, h5Target: h5, loading: true}
	view.Page().OnDidFinishLoad(func() {
		e.loading = false
		m.logf("tab %s（%s）已加载", instanceID, kind)
		m.win.Invalidate()
		m.emitChanged()
	})
	view.Page().OnDidFailLoad(func(loadErr *mygo.LoadError) {
		m.logf("tab %s 加载失败: %s (%d)", instanceID, loadErr.Description, loadErr.Code)
		e.loading = false
		e.err = loadErr.Description
		m.win.Invalidate()
		m.emitChanged()
	})
	m.entries[instanceID] = e
	m.order = append(m.order, instanceID)
	m.Activate(instanceID)
	return e, nil
}

// openDevTools 打开页面或 chrome 的开发者工具：instanceID 为空表示 chrome，
// 否则必须是已存在的页面 tab。
func (m *Manager) openDevTools(instanceID string) {
	var page *mygo.Page
	if instanceID == "" {
		if m.chrome != nil {
			page = m.chrome.Page()
		}
	} else if e, ok := m.entries[instanceID]; ok {
		page = e.view.Page()
	}
	if page != nil {
		page.OpenDevTools()
	}
}

// debugTarget 返回调试菜单“当前页面”对应的 tab；无可用 tab 时为空。
func (m *Manager) debugTarget() string {
	if _, ok := m.entries[m.active]; ok {
		return m.active
	}
	return ""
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
	if _, ok := m.entries[instanceID]; !ok || m.active == instanceID {
		return
	}
	m.active = instanceID
	if m.win != nil {
		m.win.Invalidate()
	}
	m.emitChanged()
}

func (m *Manager) Close(instanceID string) {
	e, ok := m.entries[instanceID]
	if !ok {
		return
	}
	delete(m.entries, instanceID)
	m.order = removeString(m.order, instanceID)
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
	if m.win != nil {
		m.win.Invalidate()
	}
	m.emitChanged()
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

func (m *Manager) ChromeInfo() ChromeInfo {
	return ChromeInfo{
		InsetLeft:  m.bar.Left,
		InsetRight: m.bar.Right,
		Height:     m.bar.Height,
		Bottom:     m.bar.Bottom,
	}
}

// SetTitle 更新 tab 条标题（页面经 window.tab.setTitle 调用）。
func (m *Manager) SetTitle(instanceID, title string) {
	e, ok := m.entries[instanceID]
	if !ok || e.title == title {
		return
	}
	e.title = title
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
	bg := m.theme.Background()
	_ = m.win.SetBackgroundColor(bg)
	if m.theme.Theme() == "dark" {
		m.win.SetWindowButtonsTheme(mygo.ThemeDark)
	} else {
		m.win.SetWindowButtonsTheme(mygo.ThemeLight)
	}
	if m.chrome != nil {
		_ = m.chrome.SetBackgroundColor(bg)
	}
	content := m.theme.ContentBackground()
	for _, e := range m.entries {
		_ = e.view.SetBackgroundColor(content)
	}
	m.win.Invalidate()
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
