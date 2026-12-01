// 主题状态：持久化到 storage.db 的 kv["theme"]。窗口/标题栏底色与按钮明暗取 @demo/ui 的
// --sidebar；页面内容区（loading 视图与页面 webview 预绘制底色）取 --background，两者不可混用。
package main

import (
	"context"

	"mygo-host/platform"
)

type themeStore struct {
	store platform.SQLStore
	theme string
}

var backgrounds = map[string]string{
	"dark":  "#171717",
	"light": "#fafafa",
}

// contentBackgrounds 与 @demo/ui 的 --background 对齐：页面 body 就是它，
// 内容区（loading/空态视图、页面 webview 预绘制）必须同色，否则每次开页整块
// 内容区会从 --sidebar 色调跳到 --background（暗色变深、亮色变白）形成闪烁。
var contentBackgrounds = map[string]string{
	"dark":  "#0a0a0a",
	"light": "#ffffff",
}

// foregrounds 用于 native UI 的空态/加载页文字（与 @demo/ui 的 --foreground 对齐）。
var foregrounds = map[string]string{
	"dark":  "#c0caf5",
	"light": "#3b3f5c",
}

func newThemeStore(store platform.SQLStore) *themeStore {
	s := &themeStore{store: store, theme: "dark"}
	if store != nil {
		if val, ok, err := store.KVGet(context.Background(), "theme"); err == nil && (val == "light" || val == "dark") && ok {
			s.theme = val
		}
	}
	return s
}

func (s *themeStore) Theme() string { return s.theme }

func (s *themeStore) Background() string {
	if bg, ok := backgrounds[s.theme]; ok {
		return bg
	}
	return backgrounds["dark"]
}

func (s *themeStore) ContentBackground() string {
	if bg, ok := contentBackgrounds[s.theme]; ok {
		return bg
	}
	return contentBackgrounds["dark"]
}

func (s *themeStore) Foreground() string {
	if fg, ok := foregrounds[s.theme]; ok {
		return fg
	}
	return foregrounds["dark"]
}

// Set 写入指定主题并落盘到 storage.db(仅接受 dark / light);返回规范化后的主题值。
func (s *themeStore) Set(theme string) string {
	if theme != "light" {
		theme = "dark"
	}
	s.theme = theme
	if s.store != nil {
		_ = s.store.KVSet(context.Background(), "theme", s.theme)
	}
	return s.theme
}

// Toggle 翻转并落盘；返回新主题。
func (s *themeStore) Toggle() string {
	if s.theme == "dark" {
		return s.Set("light")
	}
	return s.Set("dark")
}
