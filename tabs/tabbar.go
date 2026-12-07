// 原生标题栏与 Tab 栏：基于 MyGo 1.0 retained UI 构建，支持窗口拖拽、Mica 材质透传、
// 系统 TextScale 文本缩放同步、Broadcast Studio 卡片式 Tab、拖拽排序、右键/中键/双击关闭与快捷键。

package tabs

import (
	"time"

	"github.com/egoist/mygo/plugins/loading"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type tabDrag struct{ id string }

type scaledThemeKey struct {
	theme string
	scale float32
}

var tabTransition = &ui.Transition{
	Animation: ui.Animation{Duration: 150 * time.Millisecond},
	Colors:    true,
	Opacity:   true,
	Position:  true,
}

var tabKeys = [9]ui.Key{
	ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5,
	ui.Key6, ui.Key7, ui.Key8, ui.Key9,
}

func (m *Manager) registerShortcuts() {
	ui.Shortcut(ui.Ctrl, ui.KeyW, m.CloseActive)
	ui.Shortcut(ui.Ctrl, ui.KeyTab, func() { m.ActivateNext(1) })
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab, func() { m.ActivateNext(-1) })
	ui.Shortcut(ui.Ctrl, ui.KeyComma, func() { _ = m.Create("settings") })
	for i, k := range tabKeys {
		idx := i
		ui.Shortcut(ui.Ctrl, k, func() { m.ActivateIndex(idx) })
	}
}

func (m *Manager) tabBar(c *ui.Context, bar ui.Reader[ui.TitleBar], vibrant, winActive ui.Reader[bool]) {
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			b := bar.Get()
			scale := textScale(c)
			p := paletteFor(m.themeSig.Get())
			bg := p.barBg
			if vibrant.Get() {
				bg = p.barVeil
			}
			padEdge := scaled(8, scale)
			return s.Of(
				s.Height(max(scaled(chromeBaseHeight, scale), b.Height)),
				s.Gap(scaled(6, scale)),
				s.Padding(0, b.Right+padEdge, 0, max(b.Left, padEdge)),
				s.Background(bg),
			)
		}),
	).Children(func() {
		m.tabStrip(c, winActive)
		ui.Box().Style(
			s.Width(1),
			s.NoShrink(true),
			s.Dynamic(func() s.Attr {
				return s.Of(
					s.Height(scaled(14, textScale(c))),
					s.Background(paletteFor(m.themeSig.Get()).divider),
				)
			}),
		)
		m.toolbarActions(c)
	})
}

func (m *Manager) tabStrip(c *ui.Context, winActive ui.Reader[bool]) {
	ui.Row().Role(ui.RoleTabList).Label("标签页").Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Overflow(s.ScrollX),
		s.Dynamic(func() s.Attr { return s.Gap(scaled(4, textScale(c))) }),
	).Scrollbars(false).Children(func() {
		ui.For(m.tabsSig, func(e *entry) string { return e.instanceID }, func(e *entry) {
			m.tabItem(c, e, winActive)
		})
	})
}

func (m *Manager) tabItem(c *ui.Context, e *entry, winActive ui.Reader[bool]) {
	hovered := ui.NewSignal(false)
	dragging := ui.NewSignal(false)
	dragOver := ui.NewSignal(false)

	ui.Row().Role(ui.RoleTab).Label(e.titleSig).Tooltip(e.titleSig).
		Style(m.tabItemStyle(c, e, hovered, dragging, dragOver), ui.Animate(tabTransition)).
		OnHover(hovered.Set).
		OnClick(func() { m.Activate(e.instanceID) }).
		OnPointer(func(ev ui.PointerEvent) { m.handleTabPointer(e.instanceID, ev) }).
		Drag(tabDrag{id: e.instanceID}).
		OnDragging(dragging.Set).
		OnDragOver(func(d tabDrag, over bool) { dragOver.Set(over && d.id != e.instanceID) }).
		OnDrop(func(d tabDrag, _ ui.Point) {
			dragOver.Set(false)
			if d.id != e.instanceID {
				m.Move(d.id, e.instanceID)
			}
		}).
		Children(func() {
			m.tabIndicator(c, e, hovered)
			m.tabLabel(c, e, winActive)
			m.tabCloseButton(c, e, hovered)
		})
}

func (m *Manager) tabItemStyle(c *ui.Context, e *entry, hovered, dragging, dragOver *ui.Signal[bool]) s.Attr {
	return s.Of(
		s.Grow(1),
		s.Basis(0),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			scale := textScale(c)
			p := paletteFor(m.themeSig.Get())
			active := m.activeSig.Get() == e
			op := float32(1)
			if dragging.Get() {
				op = 0.55
			}
			bg, bw, bc, sh := s.Transparent, float32(0), s.Transparent, s.BoxShadow{}
			if dragOver.Get() {
				bg, bw, bc = p.tabDropBg, 1, p.tabDropBorder
			} else if active {
				bg, bw, bc, sh = p.tabActiveBg, 1, p.tabActiveBorder, p.tabActiveShadow
			} else if hovered.Get() {
				bg = p.tabHoverBg
			}
			return s.Of(
				s.Height(scaled(28, scale)),
				s.MinWidth(scaled(88, scale)),
				s.MaxWidth(scaled(200, scale)),
				s.Padding(0, scaled(9, scale)),
				s.Gap(scaled(7, scale)),
				s.Radius(scaled(8, scale)),
				s.Background(bg),
				s.BorderWidth(bw),
				s.BorderColor(bc),
				s.Shadow(sh),
				s.Opacity(op),
			)
		}),
	)
}

func (m *Manager) handleTabPointer(instanceID string, ev ui.PointerEvent) {
	if ev.Kind != ui.PointerPress {
		return
	}
	switch {
	case ev.Button == 2:
		m.Close(instanceID)
	case ev.Button == 1:
		m.PopupTabMenu(instanceID)
	case ev.Button == 0 && ev.Clicks == 2:
		m.Close(instanceID)
	}
}

func (m *Manager) tabIndicator(c *ui.Context, e *entry, hovered *ui.Signal[bool]) {
	ui.Show(e.loadingSig, func() {
		ui.DynamicOn(func() scaledThemeKey {
			return scaledThemeKey{m.themeSig.Get(), textScale(c)}
		}, func(k scaledThemeKey) {
			accent := resolveTabAccent(e.kind, e.color, paletteFor(k.theme).dark)
			loading.Ring(loading.Options{Size: scaled(12, k.scale), Color: accent})
		})
	}, func() {
		ui.Box().Style(
			s.NoShrink(true),
			s.Dynamic(func() s.Attr {
				scale := textScale(c)
				dark := paletteFor(m.themeSig.Get()).dark
				op := float32(0.65)
				if m.activeSig.Get() == e || hovered.Get() {
					op = 1
				}
				sz := scaled(7, scale)
				return s.Of(
					s.Width(sz),
					s.Height(sz),
					s.Radius(scaled(4, scale)),
					s.Background(resolveTabAccent(e.kind, e.color, dark)),
					s.Opacity(op),
				)
			}),
		)
	})
}

func (m *Manager) tabLabel(c *ui.Context, e *entry, winActive ui.Reader[bool]) {
	ui.Text(e.titleSig).Style(
		s.Grow(1),
		s.MinWidth(0),
		s.SingleLine(true),
		s.Ellipsis("…"),
		s.Dynamic(func() s.Attr {
			p := paletteFor(m.themeSig.Get())
			active := m.activeSig.Get() == e
			weight := s.Regular
			fg := p.fgMuted
			if !winActive.Get() {
				fg = p.fgInactiveWin
			} else if active {
				weight = s.Medium
				fg = p.fg
			}
			return s.Of(
				s.FontSize(12*textScale(c)),
				s.FontWeight(weight),
				s.TextColor(fg),
			)
		}),
	)
}

func (m *Manager) tabCloseButton(c *ui.Context, e *entry, hovered *ui.Signal[bool]) {
	ui.Show(func() bool { return m.activeSig.Get() == e || hovered.Get() }, func() {
		ui.Row().Role(ui.RoleButton).
			Label(func() string { return "关闭 " + e.titleSig.Get() }).
			Style(
				s.Align(s.Center),
				s.Justify(s.Center),
				s.NoShrink(true),
				s.Cursor(s.CursorPointer),
				s.Dynamic(func() s.Attr {
					scale := textScale(c)
					p := paletteFor(m.themeSig.Get())
					sz := scaled(18, scale)
					return s.Of(
						s.Width(sz),
						s.Height(sz),
						s.Radius(scaled(5, scale)),
						s.TextColor(p.fgMuted),
						s.Hover(s.Background(p.closeHoverBg), s.TextColor(p.fg)),
					)
				}),
			).
			OnClick(func() { m.Close(e.instanceID) }).
			Children(func() {
				ui.Icon(iconClose).Style(s.Dynamic(func() s.Attr {
					sz := scaled(11, textScale(c))
					return s.Of(s.Width(sz), s.Height(sz))
				}))
			})
	})
}

func (m *Manager) toolbarActions(c *ui.Context) {
	ui.Row().Style(
		s.Align(s.Center),
		s.NoShrink(true),
		s.Dynamic(func() s.Attr { return s.Gap(scaled(2, textScale(c))) }),
	).Children(func() {
		ui.Show(func() bool { return paletteFor(m.themeSig.Get()).dark }, func() {
			m.iconButton(c, iconSun, "切换亮色主题", nil, m.ToggleTheme)
		}, func() {
			m.iconButton(c, iconMoon, "切换暗色主题", nil, m.ToggleTheme)
		})
		m.iconButton(c, iconSettings, "设置", func() bool {
			e := m.activeSig.Get()
			return e != nil && e.kind == "settings"
		}, func() { _ = m.Create("settings") })
		m.iconButton(c, iconDevTools, "开发者工具", nil, m.OpenActiveDevTools)
	})
}

func (m *Manager) iconButton(c *ui.Context, svg *ui.SVG, tip string, isActive func() bool, onClick func()) {
	ui.Row().Role(ui.RoleButton).Label(tip).Tooltip(tip).
		Style(
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Cursor(s.CursorPointer),
			s.Dynamic(func() s.Attr {
				scale := textScale(c)
				p := paletteFor(m.themeSig.Get())
				bg, fg := s.Transparent, p.fgMuted
				if isActive != nil && isActive() {
					bg, fg = p.tabHoverBg, p.fg
				}
				sz := scaled(28, scale)
				return s.Of(
					s.Width(sz),
					s.Height(sz),
					s.Radius(scaled(7, scale)),
					s.Background(bg),
					s.TextColor(fg),
					s.Hover(s.Background(p.tabHoverBg), s.TextColor(p.fg)),
					s.Pressed(s.Background(p.tabPressedBg)),
				)
			}),
		).
		OnClick(onClick).
		Children(func() {
			ui.Icon(svg).Style(s.Dynamic(func() s.Attr {
				sz := scaled(15, textScale(c))
				return s.Of(s.Width(sz), s.Height(sz))
			}))
		})
}
