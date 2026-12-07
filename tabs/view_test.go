package tabs

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func newTestEntry(id, kind, title, color string, loading bool) *entry {
	return &entry{
		instanceID: id,
		kind:       kind,
		title:      title,
		color:      color,
		loading:    loading,
		titleSig:   ui.NewSignal(title),
		loadingSig: ui.NewSignal(loading),
		errSig:     ui.NewSignal(""),
	}
}

func TestManagerViewStates(t *testing.T) {
	m := NewManager(nil, nil)
	tt := ui.NewTester(m.View, 1000, 640)

	// 1. 初始空态与无 + 号按钮验证
	if !tt.HasText("没有打开的页面") {
		t.Fatalf("初始空态未显示提示文案, texts=%v", tt.Texts())
	}
	if _, ok := tt.Find("打开首页"); !ok {
		t.Fatal("初始空态未找到「打开首页」按钮")
	}
	if _, ok := tt.Find("浏览页面"); !ok {
		t.Fatal("初始空态未找到「浏览页面」按钮")
	}
	if _, ok := tt.Find("新建 tab"); ok {
		t.Fatal("tab 栏不应存在「新建 tab」/+ 按钮")
	}
	if _, ok := tt.Find("+"); ok {
		t.Fatal("tab 栏不应存在「+」按钮")
	}

	// 2. 添加两个 tab 并切换激活态
	home := newTestEntry("home-1", "home", "首页", "#7aa2f7", true)
	douyin := newTestEntry("douyin-2", "douyin-hot", "抖音热门", "#161823", false)
	m.entries[home.instanceID] = home
	m.entries[douyin.instanceID] = douyin
	m.order = []string{home.instanceID, douyin.instanceID}
	m.syncTabsUI()
	m.Activate(home.instanceID)
	tt.Frame()

	if !tt.HasText("首页") || !tt.HasText("抖音热门") {
		t.Fatalf("tab 栏未显示全部 tab 标题, texts=%v", tt.Texts())
	}
	// 180ms 内仅显示纯净底色幕布，不闪出大转圈与文案
	if tt.HasText("正在加载 首页…") {
		t.Fatalf("加载未满 180ms 不应提前显示「正在加载 首页…」, texts=%v", tt.Texts())
	}
	tt.Advance(200 * time.Millisecond)
	if !tt.HasText("正在加载 首页…") {
		t.Fatalf("超过 180ms 后应显示「正在加载 首页…」, texts=%v", tt.Texts())
	}

	// 3. 前端首帧就绪触发 MarkReady，推进 160ms 退场淡出完成
	m.MarkReady(home.instanceID)
	tt.Advance(250 * time.Millisecond)
	if tt.HasText("正在加载 首页…") {
		t.Fatalf("退场动画完成后仍显示加载覆盖层, texts=%v", tt.Texts())
	}

	// 4. 点击另一个 tab 切换激活态
	if err := tt.Click("抖音热门"); err != nil {
		t.Fatalf("点击切换 tab 失败: %v", err)
	}
	if m.active != douyin.instanceID {
		t.Fatalf("点击后 active = %q, want %q", m.active, douyin.instanceID)
	}

	// 5. 加载失败态
	douyin.errSig.Set("boom")
	tt.Frame()
	if !tt.HasText("页面加载失败") || !tt.HasText("boom") {
		t.Fatalf("错误态未显示预期文案, texts=%v", tt.Texts())
	}
	if _, ok := tt.Find("重新加载"); !ok {
		t.Fatal("错误态未找到「重新加载」按钮")
	}

	// 6. 主题切换（暗色 → 亮色 → 暗色）
	m.themeSig.Set("light")
	tt.Frame()
	if _, ok := tt.Find("切换暗色主题"); !ok {
		t.Fatal("亮色模式下未显示「切换暗色主题」按钮")
	}
	m.themeSig.Set("dark")
	tt.Frame()
	if _, ok := tt.Find("切换亮色主题"); !ok {
		t.Fatal("暗色模式下未显示「切换亮色主题」按钮")
	}

	// 7. 系统文本缩放（TextScale 1.0 → 1.5）同步放大 tab 与工具按钮高度
	homeRect1, ok := tt.Find("首页")
	if !ok {
		t.Fatal("未找到「首页」tab")
	}
	btnRect1, ok := tt.Find("设置")
	if !ok {
		t.Fatal("未找到「设置」按钮")
	}
	tt.SetPreferences(ui.Preferences{TextScale: 1.5})
	tt.Frame()
	homeRect15, ok := tt.Find("首页")
	if !ok {
		t.Fatal("缩放后未找到「首页」tab")
	}
	btnRect15, ok := tt.Find("设置")
	if !ok {
		t.Fatal("缩放后未找到「设置」按钮")
	}
	if homeRect15.H <= homeRect1.H {
		t.Fatalf("TextScale=1.5 时 tab 高度未放大: before=%.1f after=%.1f", homeRect1.H, homeRect15.H)
	}
	if btnRect15.H <= btnRect1.H {
		t.Fatalf("TextScale=1.5 时工具按钮高度未放大: before=%.1f after=%.1f", btnRect1.H, btnRect15.H)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("检测到 untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("检测到 static effects: %v", se)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Fatalf("检测到 owned writes: %v", ow)
	}
}
