// 视图树与内容区状态页：顶部原生集成标题栏 / Tab 栏 + 内容区（active tab / 加载覆盖层 / 空态 / 错误页）。
// 页面 webview 从创建起就放在视图树里，加载态用画在页面之上的覆盖层表达，
// 揭示时不经过「隐藏→可见」的切换帧，不会闪出洞下的默认底色。

package tabs

import (
	"time"

	"github.com/egoist/mygo/plugins/loading"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const spinnerRevealDelay = 180 * time.Millisecond

var (
	loadingOverlayTransition = &ui.Transition{
		Animation:    ui.Animation{Duration: 160 * time.Millisecond},
		Opacity:      true,
		ExitDuration: 160 * time.Millisecond,
	}
	loadingSpinnerTransition = &ui.Transition{
		Animation: ui.Animation{Duration: 180 * time.Millisecond},
		Opacity:   true,
	}
)

// View 是 native UI 视图树：支持 Windows 11 Tabbed Mica 材质与 Broadcast Studio 状态页。
func (m *Manager) View() {
	c := ui.Current()
	bar := c.TitleBar()
	vibrant := c.Vibrancy()
	winActive := c.WindowActive()

	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Background(paletteFor(m.themeSig.Get()).barBg)
	}))

	m.registerShortcuts()

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		m.tabBar(c, bar, vibrant, winActive)
		ui.Column().Style(
			s.Grow(1),
			s.Width(s.Fill),
			s.Background(func() s.Color { return paletteFor(m.themeSig.Get()).contentBg }),
		).Children(func() {
			ui.Dynamic(func() {
				e := m.activeSig.Get()
				if e == nil {
					m.emptyView(c)
					return
				}
				ui.Show(func() bool { return e.errSig.Get() != "" }, func() {
					m.errorView(c, e)
				}, func() {
					ui.WebView(e.view).Style(s.Grow(1)).Children(func() {
						ui.Show(e.loadingSig, func() {
							m.loadingView(c, e)
						})
					})
				})
			})
		})
	})
}

// loadingView 盖在页面 webview 之上：前 180ms 保持同色纯净幕布避免短加载闪圈，
// 超过阈值淡入指示器；前端首帧就绪后整层 160ms 平滑淡出露出页面。
func (m *Manager) loadingView(c *ui.Context, e *entry) {
	showSpinner := ui.NewSignal(false)
	cancel := c.After(spinnerRevealDelay, func() { showSpinner.Set(true) })
	ui.OnCleanup(cancel)

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(func() s.Color { return paletteFor(m.themeSig.Get()).contentBg }),
		s.Align(s.Center),
		s.Justify(s.Center),
		ui.Animate(loadingOverlayTransition),
		s.Exit(s.Opacity(0)),
	).Children(func() {
		ui.Show(showSpinner, func() {
			ui.Column().Style(
				s.Align(s.Center),
				s.Justify(s.Center),
				ui.Animate(loadingSpinnerTransition),
				s.Enter(s.Opacity(0)),
				s.Dynamic(func() s.Attr { return s.Gap(scaled(12, textScale(c))) }),
			).Children(func() {
				ui.DynamicOn(func() scaledThemeKey {
					return scaledThemeKey{m.themeSig.Get(), textScale(c)}
				}, func(k scaledThemeKey) {
					p := paletteFor(k.theme)
					accent := resolveTabAccent(e.kind, e.color, p.dark)
					loading.Ring(loading.Options{Size: scaled(22, k.scale), Color: accent}).
						Label(func() string { return "正在加载 " + e.titleSig.Get() })
				})
				ui.Text(func() string { return "正在加载 " + e.titleSig.Get() + "…" }).
					Style(s.Dynamic(func() s.Attr {
						return s.Of(
							s.FontSize(12*textScale(c)),
							s.TextColor(paletteFor(m.themeSig.Get()).fgMuted),
						)
					}))
			})
		})
	})
}

func (m *Manager) emptyView(c *ui.Context) {
	ui.Column().Style(
		s.Grow(1),
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Column().Style(
			s.Radius(16),
			s.BorderWidth(1),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				scale := textScale(c)
				p := paletteFor(m.themeSig.Get())
				return s.Of(
					s.Padding(scaled(28, scale), scaled(32, scale)),
					s.Gap(scaled(12, scale)),
					s.Background(p.cardBg),
					s.BorderColor(p.cardBorder),
				)
			}),
		).Children(func() {
			ui.Row().Style(
				s.Radius(12),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Dynamic(func() s.Attr {
					scale := textScale(c)
					p := paletteFor(m.themeSig.Get())
					sz := scaled(44, scale)
					return s.Of(
						s.Width(sz),
						s.Height(sz),
						s.Background(p.tabHoverBg),
						s.TextColor(p.fg),
					)
				}),
			).Children(func() {
				ui.Icon(iconHome).Style(s.Dynamic(func() s.Attr {
					sz := scaled(20, textScale(c))
					return s.Of(s.Width(sz), s.Height(sz))
				}))
			})
			ui.Text("没有打开的页面").Style(
				s.FontWeight(s.Semibold),
				s.Dynamic(func() s.Attr {
					return s.Of(
						s.FontSize(15*textScale(c)),
						s.TextColor(paletteFor(m.themeSig.Get()).fg),
					)
				}),
			)
			ui.Text("从首页或页面菜单打开一个工作区").Style(
				s.Dynamic(func() s.Attr {
					return s.Of(
						s.FontSize(12*textScale(c)),
						s.TextColor(paletteFor(m.themeSig.Get()).fgMuted),
					)
				}),
			)
			ui.Row().Style(s.Dynamic(func() s.Attr {
				scale := textScale(c)
				return s.Of(s.Gap(scaled(8, scale)), s.Padding(scaled(4, scale), 0, 0, 0))
			})).Children(func() {
				ui.PrimaryButton("打开首页").OnClick(func() { _ = m.Create("home") })
				ui.Button("浏览页面").OnClick(m.PopupNewTabMenu)
			})
		})
	})
}

func (m *Manager) errorView(c *ui.Context, e *entry) {
	ui.Column().Style(
		s.Grow(1),
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Column().Style(
			s.Radius(16),
			s.BorderWidth(1),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				scale := textScale(c)
				p := paletteFor(m.themeSig.Get())
				return s.Of(
					s.MaxWidth(scaled(420, scale)),
					s.Padding(scaled(24, scale), scaled(28, scale)),
					s.Gap(scaled(10, scale)),
					s.Background(p.cardBg),
					s.BorderColor(p.cardBorder),
				)
			}),
		).Children(func() {
			ui.Row().Style(
				s.Radius(12),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Dynamic(func() s.Attr {
					scale := textScale(c)
					p := paletteFor(m.themeSig.Get())
					sz := scaled(40, scale)
					return s.Of(
						s.Width(sz),
						s.Height(sz),
						s.Background(p.destructiveBg),
						s.TextColor(p.destructive),
					)
				}),
			).Children(func() {
				ui.Icon(iconAlert).Style(s.Dynamic(func() s.Attr {
					sz := scaled(20, textScale(c))
					return s.Of(s.Width(sz), s.Height(sz))
				}))
			})
			ui.Text("页面加载失败").Style(
				s.FontWeight(s.Semibold),
				s.Dynamic(func() s.Attr {
					return s.Of(
						s.FontSize(15*textScale(c)),
						s.TextColor(paletteFor(m.themeSig.Get()).fg),
					)
				}),
			)
			ui.Text(e.errSig).Style(
				s.Dynamic(func() s.Attr {
					return s.Of(
						s.FontSize(12*textScale(c)),
						s.TextColor(paletteFor(m.themeSig.Get()).fgMuted),
					)
				}),
			)
			ui.Row().Style(s.Dynamic(func() s.Attr {
				return s.Padding(scaled(4, textScale(c)), 0, 0, 0)
			})).Children(func() {
				ui.PrimaryButton("重新加载").OnClick(func() {
					e.loading = true
					e.err = ""
					if e.loadingSig != nil {
						e.loadingSig.Set(true)
					}
					if e.errSig != nil {
						e.errSig.Set("")
					}
					if e.view != nil {
						e.view.Page().Reload()
					}
				})
			})
		})
	})
}

func (m *Manager) activeEntry() *entry {
	if m.active == "" {
		return nil
	}
	return m.entries[m.active]
}
