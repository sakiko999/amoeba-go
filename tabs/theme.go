// 原生外壳视觉 token 与矢量图标：严格对齐 web/ui/src/styles/theme.css（Broadcast Studio）
// 的 neutral 色阶与亮暗对比度规则，避免暗色下品牌点缀色隐形或亮暗切换割裂。

package tabs

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type shellPalette struct {
	dark            bool
	barBg           s.Color
	barVeil         s.Color
	contentBg       s.Color
	cardBg          s.Color
	cardBorder      s.Color
	tabActiveBg     s.Color
	tabActiveBorder s.Color
	tabActiveShadow s.BoxShadow
	tabHoverBg      s.Color
	tabPressedBg    s.Color
	tabDropBg       s.Color
	tabDropBorder   s.Color
	fg              s.Color
	fgMuted         s.Color
	fgInactiveWin   s.Color
	closeHoverBg    s.Color
	divider         s.Color
	destructive     s.Color
	destructiveBg   s.Color
}

var darkShellPalette = shellPalette{
	dark:            true,
	barBg:           s.Hex("#0e0e0e"),
	barVeil:         s.RGBA(10, 10, 10, 0.72),
	contentBg:       s.Hex("#0a0a0a"),
	cardBg:          s.Hex("#171717"),
	cardBorder:      s.RGBA(255, 255, 255, 0.10),
	tabActiveBg:     s.Hex("#1b1b1b"),
	tabActiveBorder: s.RGBA(255, 255, 255, 0.07),
	tabActiveShadow: s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, 0.28)},
	tabHoverBg:      s.RGBA(255, 255, 255, 0.045),
	tabPressedBg:    s.RGBA(255, 255, 255, 0.08),
	tabDropBg:       s.RGBA(255, 255, 255, 0.10),
	tabDropBorder:   s.RGBA(255, 255, 255, 0.20),
	fg:              s.Hex("#fafafa"),
	fgMuted:         s.Hex("#a1a1a1"),
	fgInactiveWin:   s.Hex("#737373"),
	closeHoverBg:    s.RGBA(255, 255, 255, 0.12),
	divider:         s.RGBA(255, 255, 255, 0.09),
	destructive:     s.Hex("#e5484d"),
	destructiveBg:   s.RGBA(229, 72, 77, 0.12),
}

var lightShellPalette = shellPalette{
	dark:            false,
	barBg:           s.Hex("#fafafa"),
	barVeil:         s.RGBA(252, 252, 252, 0.74),
	contentBg:       s.Hex("#ffffff"),
	cardBg:          s.Hex("#ffffff"),
	cardBorder:      s.RGBA(0, 0, 0, 0.09),
	tabActiveBg:     s.Hex("#ffffff"),
	tabActiveBorder: s.RGBA(0, 0, 0, 0.06),
	tabActiveShadow: s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, 0.055)},
	tabHoverBg:      s.RGBA(0, 0, 0, 0.035),
	tabPressedBg:    s.RGBA(0, 0, 0, 0.065),
	tabDropBg:       s.RGBA(0, 0, 0, 0.065),
	tabDropBorder:   s.RGBA(0, 0, 0, 0.16),
	fg:              s.Hex("#171717"),
	fgMuted:         s.Hex("#737373"),
	fgInactiveWin:   s.Hex("#a3a3a3"),
	closeHoverBg:    s.RGBA(0, 0, 0, 0.08),
	divider:         s.RGBA(0, 0, 0, 0.08),
	destructive:     s.Hex("#dc2626"),
	destructiveBg:   s.RGBA(220, 38, 38, 0.08),
}

func textScale(c *ui.Context) float32 {
	if ts := c.Preferences().TextScale; ts > 0 {
		return ts
	}
	return 1
}

func scaled(base, scale float32) float32 {
	return float32(math.Round(float64(base * scale)))
}

func paletteFor(theme string) shellPalette {
	if theme == "light" {
		return lightShellPalette
	}
	return darkShellPalette
}

// resolveTabAccent 对齐 platformThemeColors（docs/ui-style-guide.md §3.2）：
// 抖音暗色切换为 #fe2c55，过暗或过亮品牌色分别在暗/亮模式下回退为高对比中性色。
func resolveTabAccent(kind, rawHex string, dark bool) s.Color {
	if dark && (strings.HasPrefix(kind, "douyin") || strings.EqualFold(strings.TrimSpace(rawHex), "#161823")) {
		return s.Hex("#fe2c55")
	}
	c, err := s.ParseHex(rawHex)
	if err != nil {
		c = s.Hex("#7aa2f7")
	}
	lum := relativeLuminance(c)
	if dark && lum < 0.08 {
		return s.Hex("#e5e5e5")
	}
	if !dark && lum > 0.82 {
		return s.Hex("#262626")
	}
	return c
}

func relativeLuminance(c s.Color) float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

var (
	iconSun      = mustParseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M4.93 4.93l1.41 1.41m11.32 11.32 1.41 1.41M2 12h2m16 0h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/></svg>`)
	iconMoon     = mustParseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/></svg>`)
	iconSettings = mustParseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z"/></svg>`)
	iconDevTools = mustParseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>`)
	iconClose    = mustParseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18M6 6l12 12"/></svg>`)
	iconHome     = mustParseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8"/><path d="M3 10a2 2 0 0 1 .709-1.528l7-5.999a2 2 0 0 1 2.582 0l7 5.999A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`)
	iconAlert    = mustParseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><line x1="12" x2="12" y1="8" y2="12"/><line x1="12" x2="12.01" y1="16" y2="16"/></svg>`)
)

func mustParseSVG(raw string) *ui.SVG {
	svg, err := ui.ParseSVG([]byte(raw))
	if err != nil {
		panic(fmt.Sprintf("tabs: 解析内置 SVG 失败: %v", err))
	}
	return svg
}
