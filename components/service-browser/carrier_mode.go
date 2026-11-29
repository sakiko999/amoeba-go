// 载具子进程入口:同一二进制的 --browser-carrier 分支。默认只创建一个隐藏的
// about:blank 窗口把 WebView2 环境带起来,CDP 端口由父进程设置的环境变量
// 开启;stdin EOF(父进程 Stop 或退出)即 App.Quit。基础页 Untrusted,
// 没有 window.mygo 桥;CDP 新建的 target 也不经过 mygo 注入。
//
// 调试用 --carrier-visible [--carrier-url <url>]:窗口可见并导航到指定页面,
// 不整理任务栏样式,用于人工确认 profile 的登录态。

package browser

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/egoist/mygo"
)

// RunCarrierIfRequested 处理 --browser-carrier;返回 true 时宿主 main 应直接结束。
func RunCarrierIfRequested() bool {
	if slices.Contains(os.Args[1:], carrierFlag) {
		RunCarrier()
		return true
	}
	return false
}

// RunCarrier 阻塞运行载具,直到 stdin EOF 触发 App.Quit。
func RunCarrier() {
	visible, targetURL, profile := carrierDisplay(os.Args[1:])
	if profile != "" {
		_ = os.Setenv("WEBVIEW2_USER_DATA_FOLDER", profile)
	}
	if visible && os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS") == "" {
		_ = os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--remote-debugging-port=0")
	}
	mygo.App.WhenReady(func() {
		opts := mygo.WindowOptions{
			Title:       "browser-carrier",
			URL:         "about:blank",
			Width:       320,
			Height:      240,
			Hidden:      true,
			SkipTaskbar: true,
			Page: mygo.PageOptions{
				BackgroundThrottling: mygo.ThrottlingOff,
				Untrusted:            true,
			},
		}
		if visible {
			opts.URL, opts.Width, opts.Height = targetURL, 1280, 800
			opts.Hidden, opts.SkipTaskbar = false, false
		}
		mygo.NewWindow(opts)
		if visible {
			return
		}
		startTidy(func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, format+"\n", args...)
		})
		go func() {
			scanner := bufio.NewScanner(os.Stdin)
			for scanner.Scan() {
				if strings.TrimSpace(scanner.Text()) == "tidy" {
					kickTidy()
				}
			}
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "browser-carrier:", err)
		os.Exit(1)
	}
}

// carrierDisplay 解析调试参数:visible 决定窗口是否隐藏,url 缺省 about:blank,
// profile 非空时覆盖 WebView2 user data folder(独立调试可指定正式版目录)。
func carrierDisplay(args []string) (visible bool, url, profile string) {
	url = "about:blank"
	for i, arg := range args {
		if arg == "--carrier-visible" {
			visible = true
		}
		if arg == "--carrier-url" && i+1 < len(args) {
			url = args[i+1]
		}
		if arg == "--carrier-profile" && i+1 < len(args) {
			profile = args[i+1]
		}
	}
	return visible, url, profile
}
