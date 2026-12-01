// mygo-host —— Electron 宿主的 mygo 重写原型（阶段 1：外壳 + 组件管理器）。
// 结构：native UI 窗口（Content）+ 顶部 44px chrome webview（tab 条，React）
// + 每个 tab 一个 WebView；页面包由 registry 管理，经 page:// 协议服务。
// service 组件暂不实现（按决策为宿主内置 Go 包，后续阶段落地）。
//
// 运行：bun run dev（scripts/build.ts 统一编排 chrome/页面组件构建后 go run .）
package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"flag"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/fetch"
	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/plugins/websocket"
	"github.com/egoist/mygo/ui"

	"mygo-host/components/service-browser"
	"mygo-host/components/service-cache"
	"mygo-host/components/service-credentials"
	"mygo-host/components/service-jsrunner"
	"mygo-host/components/service-live"
	"mygo-host/components/service-player"
	"mygo-host/components/service-profile"
	"mygo-host/components/service-search"
	"mygo-host/components/service-settings"
	"mygo-host/components/service-storage"
	"mygo-host/components/service-subscriptions"
	"mygo-host/platform"
	"mygo-host/registry"
	"mygo-host/services"
	"mygo-host/tabs"
)

//go:embed all:web/chrome/dist
var chromeDist embed.FS

func main() {
	if browser.RunCarrierIfRequested() {
		return
	}
	pagesFlag := flag.String("pages", "", "内置页面组件根目录(每子目录一个组件包;多个根用 ; 分隔;默认读内嵌资源)")
	vendorFlag := flag.String("vendor", "", "vendor:// 共享层目录(默认读内嵌资源)")
	profileFlag := flag.String("profile", "", "载具 profile 根目录(默认:正式版 %LOCALAPPDATA%\\amoeba-go\\browser-carrier;dev 构建复用正式版登录态)")
	// dev 默认匿名:开发/调试时对平台接口的调用频繁,带登录凭证易触发风控;
	// 正式版默认带登录态(低频真实使用,登录态能拿到更稳的流)。-anon=false 可覆盖。
	anonFlag := flag.Bool("anon", mygo.IsDev(), "平台请求强制匿名(不带登录 cookie;高频测试时防风控)")
	releaseDataFlag := flag.Bool("release-data", false, "dev 模式下直接使用正式版全局数据与缓存目录(默认隔离到 amoeba-go-dev)")
	flag.Parse()
	anonExplicit := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "anon" {
			anonExplicit = true
		}
	})

	// App.Name 决定 userData/cache 目录名。固定为 amoeba-go 而非可执行文件名:
	// release 的 exe 叫 amoeba-go.exe 本就如此;dev 跑 go run 时二进制叫 mygo-host,
	// 不固定的话两套目录互不可见(见 profileRoot)。
	mygo.App.SetName(appName)
	if mygo.IsDev() && !*releaseDataFlag {
		// dev 实例默认隔离在 amoeba-go-dev，避免实验配置/缓存污染正式版；
		// 仅凭据/订阅/载具 profile 默认复用，传 -release-data 可直接使用正式版全局目录。
		mygo.App.SetPath(mygo.PathUserData, devPath(os.UserConfigDir()))
		mygo.App.SetPath(mygo.PathCache, devPath(os.UserCacheDir()))
	}
	userData, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	cacheDir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		log.Fatal(err)
	}
	if mygo.IsDev() {
		log.Printf("dev 数据目录: userData=%s cacheDir=%s (releaseData=%v)", userData, cacheDir, *releaseDataFlag)
	}
	installNativeLibs(cacheDir)
	pagesDirs, vendorDir := resolveAssets(*pagesFlag, *vendorFlag, cacheDir)
	storageSvc, storageComp, err := storage.NewService(filepath.Join(userData, "storage.db"), log.Printf)
	if err != nil {
		log.Fatal(err)
	}
	theme := newThemeStore(storageSvc)
	// 亮暗源对齐宿主主题（须在 App.Run 前）：页面 prefers-color-scheme/mygo 原生菜单
	// 跟宿主而不是系统，滚动条等 UA 控件不会停在系统一侧
	tabs.ApplyThemeSource(theme.Theme())

	// 页面可调用的 Go 侧 fetch(无 CORS、任意请求头):player-h5 的 hls.js/dash.js
	// 请求出口(hostFetch.ts)与之后页面抓取都靠它。所有 trusted 页面(含外部安装的
	// 页面组件)都可调用 —— 页面本就可载任意 JS,不构成额外权限升级。
	mygo.Use(fetch.Plugin)
	// websocket:弹幕等长连接从 Go 建连(可带 Cookie/Origin 等握手头,不受页面 CSP 限制)。
	mygo.Use(websocket.Plugin)
	// sqlite:页面组件的本地库(native 模块按需加载,release 构建须随 exe 带上)。
	mygo.Use(sqlite.Plugin)

	browserPool, browserComp, err := browser.NewPoolService(profileRoot(*profileFlag, cacheDir), log.Printf)
	if err != nil {
		log.Fatal(err)
	}
	bridge := browser.NewRouter(browserPool, log.Printf)

	comps := registry.NewManager(strings.Split(pagesDirs, ";"), filepath.Join(userData, "pages"))
	comps.Logf = log.Printf
	comps.Scan()

	// 内置 Go 服务:平台运行时 + api-gateway(自检日志与 TS 宿主 smoke 同面)
	cacheSvc, cacheComp, err := cache.NewService(storageSvc, log.Printf)
	if err != nil {
		log.Fatal(err)
	}
	cacheStore := platform.NewCacheWithStore(cacheSvc)
	js := jsrunner.New()
	jsSvc, err := jsrunner.NewService(js)
	if err != nil {
		log.Fatal(err)
	}
	creds := platform.NewCredentials(storageSvc)
	appSettings := platform.NewSettings(storageSvc)
	initialSnap := appSettings.Snapshot()
	effectiveAnon := *anonFlag
	if !anonExplicit && initialSnap.Global.Anonymous != nil {
		effectiveAnon = *initialSnap.Global.Anonymous
	}
	creds.SetAnonymous(effectiveAnon)
	browserPool.Configure(initialSnap.Browser.MaxInstances, time.Duration(initialSnap.Browser.WarmTTLSec)*time.Second)
	bridge.Configure(time.Duration(initialSnap.Browser.SessionIdleTTLSec)*time.Second, initialSnap.Browser.MaxSessions)

	sc := &platform.ServiceContext{
		Logf:       log.Printf,
		HTTP:       platform.NewHostClient(),
		Storage:    storageSvc,
		Cache:      cacheStore,
		CacheStore: cacheSvc,
		Creds:      creds,
		JS:         js,
		Browser:    bridge,
		Settings:   appSettings,
	}
	credSvc, credComp, err := credentials.NewService(creds, bridge, sc.HTTP, log.Printf,
		services.LoginFlows(), services.KeySpecs())
	if err != nil {
		log.Fatal(err)
	}
	mgr := tabs.NewManager(comps, theme)
	mgr.Logf = log.Printf
	mgr.OnProfileClose = func(instanceID string) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = bridge.CloseSession(ctx, profile.SessionKey(instanceID))
		}()
	}
	// player/profile 是需要宿主依赖(打开 tab)的服务组件:构造时注入 Opener,
	// 拓扑激活时经网关取调用面;search 同为网关消费者(拓扑激活注入)
	mediaProxy := platform.NewMediaProxy()
	playerSvc, playerComp, err := player.NewService(mgr)
	if err != nil {
		log.Fatal(err)
	}
	player.AttachMediaProxy(playerSvc, mediaProxy)
	searchSvc, searchComp, err := search.NewService()
	if err != nil {
		log.Fatal(err)
	}
	search.AttachMediaProxy(searchSvc, mediaProxy)
	profileSvc, profileComp, err := profile.NewService(mgr)
	if err != nil {
		log.Fatal(err)
	}
	profile.AttachMediaProxy(profileSvc, mediaProxy)
	profile.AttachCache(profileSvc, cacheSvc, appSettings)
	liveSvc, liveComp, err := live.NewService(mgr)
	if err != nil {
		log.Fatal(err)
	}
	live.AttachCache(liveSvc, cacheSvc)
	subSvc, subComp, err := subscriptions.NewService(storageSvc, mgr, mgr.EmitSubscriptionsChanged)
	if err != nil {
		log.Fatal(err)
	}
	subscriptions.AttachImageProxy(subSvc, profile.ImageProxyOf(profileSvc))
	subscriptions.AttachCache(subSvc, cacheSvc, appSettings)
	settingsSvc, settingsComp, err := settings.NewService(
		appSettings, creds, mgr, browserSettingsAdapter{pool: browserPool, router: bridge}, *anonFlag,
	)
	if err != nil {
		log.Fatal(err)
	}
	settings.AttachCache(settingsSvc, cacheSvc)
	if _, err := services.Activate(sc, comps, storageComp, cacheComp, jsSvc, playerComp, searchComp, profileComp, liveComp, subComp, browserComp, credComp, settingsComp); err != nil {
		log.Fatal(err)
	}
	refreshCtx, cancelRefresh := context.WithCancel(context.Background())
	go func() {
		pruneOnce := func() {
			ctx, cancel := context.WithTimeout(refreshCtx, 5*time.Second)
			defer cancel()
			_, _ = cacheSvc.PruneExpired(ctx)
		}
		pruneOnce()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-refreshCtx.Done():
				return
			case <-ticker.C:
				pruneOnce()
			}
		}
	}()
	credSvc.StartRefreshLoop(refreshCtx)

	// 自定义 scheme 必须在创建窗口之前注册（mygo 约定：Run 之前完成）
	if err := mygo.Protocol.Handle("page", comps.PageHandler()); err != nil {
		log.Fatal(err)
	}
	if err := mygo.Protocol.Handle("vendor", registry.VendorHandler(vendorDir)); err != nil {
		log.Fatal(err)
	}

	mygo.BindAs("Tabs", tabs.NewService(mgr))
	mygo.BindAs("Search", searchSvc)
	mygo.BindAs("Player", playerSvc)
	mygo.BindAs("Profile", profileSvc)
	mygo.BindAs("Live", liveSvc)
	mygo.BindAs("Subscriptions", subSvc)
	mygo.BindAs("Credentials", credSvc)
	mygo.BindAs("Settings", settingsSvc)

	web, err := fs.Sub(chromeDist, "web/chrome/dist")
	if err != nil {
		log.Fatal(err)
	}
	mygo.SetFrontend(web)

	mygo.App.WhenReady(func() {
		mgr.MeasureChrome()
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           "Tabs",
			Width:           1100,
			Height:          720,
			MinWidth:        640,
			MinHeight:       400,
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  int(mgr.ChromeHeight),
			BackgroundColor: theme.Background(),
			Content:         ui.View(mgr.View),
			// 隐藏创建，chrome 首帧就绪后 Show：避免标题栏从空白到 tab 条的闪烁
			Hidden: true,
		})
		mgr.Attach(win)
		// jsrunner 的隐藏窗口挂成主窗口子窗口:主窗口关闭会连带销毁它,
		// 否则它会留在 mygo 窗口列表里,关主窗口后进程不退出、载具不清理。
		js.Init(win)
		if err := mgr.Start(); err != nil {
			log.Fatal(err)
		}
	})
	mygo.App.OnQuit(func() {
		cancelRefresh()
		mediaProxy.Close()
		browserPool.StopAll()
		_ = storageSvc.Close()
	})
	if err := mygo.App.Run(); err != nil {
		cancelRefresh()
		browserPool.StopAll()
		_ = storageSvc.Close()
		log.Fatal(err)
	}
}

// resolveAssets 决定内置页面与 vendor 层的来源：显式 flag 优先；release 构建
// 使用内嵌资源；开发构建回退到工作区自动发现。
func resolveAssets(pagesFlag, vendorFlag, cacheDir string) (pagesDirs, vendorDir string) {
	if pagesFlag != "" && vendorFlag != "" {
		return pagesFlag, vendorFlag
	}
	roots, embeddedVendor, ok, err := embeddedAssets(cacheDir)
	if err != nil {
		log.Fatal(err)
	}
	if ok {
		if pagesFlag == "" {
			pagesDirs = strings.Join(roots, ";")
		} else {
			pagesDirs = pagesFlag
		}
		if vendorFlag == "" {
			vendorDir = embeddedVendor
		} else {
			vendorDir = vendorFlag
		}
		return pagesDirs, vendorDir
	}
	if pagesFlag == "" {
		pagesDirs = strings.Join(discoverPages(), ";")
	} else {
		pagesDirs = pagesFlag
	}
	if vendorFlag == "" {
		vendorDir = filepath.Join("web", "page-vendor", "out", "dist")
	} else {
		vendorDir = vendorFlag
	}
	return pagesDirs, vendorDir
}

// discoverPages 自动发现已构建的内置页面组件:components/*/out 下存在 page/component.json
// 即视为一个根。与 scripts/build.ts 的发现规则同源 —— 新增页面组件零登记。
func discoverPages() []string {
	matches, err := filepath.Glob(filepath.Join("components", "*", "out"))
	if err != nil {
		return nil
	}
	var roots []string
	for _, m := range matches {
		if _, err := os.Stat(filepath.Join(m, "page", "component.json")); err == nil {
			roots = append(roots, m)
		}
	}
	return roots
}

// appName 固定的应用名(userData/cache 子目录名)。安装版 exe 也叫 amoeba-go.exe,
// 两边一致,dev 与正式版才落在同一个父目录下。
const appName = "amoeba-go"

// devDir dev 实例独立的 userData/cache 目录名(与正式版 amoeba-go 平级)。
const devDir = "amoeba-go-dev"

// devPath 把系统配置/缓存目录映射到 dev 专属子目录。
func devPath(base string, err error) string {
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, devDir)
}

// profileRoot 载具 profile 根目录(各平台 WebView2 user data folder 的父目录)。
// 显式 flag 优先;dev 构建默认复用正式版 profile —— 用户在安装版扫码登录后,
// dev 实例直接可用登录态,不必重复扫码;storage.db / 主题 / 设置 / 缓存默认隔离在
// amoeba-go-dev,传入 -release-data 后统一切到正式版全局目录。
// ⚠️ WebView2 user data folder 不能并发:正式版与 dev 不要同时跑同一个平台的载具
// (第二个进程会等不到 DevToolsActivePort)。
func profileRoot(flagValue, cacheDir string) string {
	if flagValue != "" {
		return flagValue
	}
	if !mygo.IsDev() {
		return filepath.Join(cacheDir, "browser-carrier")
	}
	if base, err := os.UserCacheDir(); err == nil {
		return filepath.Join(base, appName, "browser-carrier")
	}
	return filepath.Join(cacheDir, "browser-carrier")
}

// nativeDir 内嵌 native 库的解包目录(按文件内容 hash 版本化,避免 dll 被锁时
// 无法覆盖:升级后新 hash 目录,旧目录留着不碍事)。
const nativeDir = "native"

// installNativeLibs 把内嵌的 native 库解包到缓存,并用 MYGO_NATIVE_<NAME> 指给
// ffi(ffi 按「环境变量优先」找库,见 mygo/ffi.Library.Path)。只在内容变化时重写。
// dev 构建无内嵌(走 ffi 自己的下载路径),直接返回。
func installNativeLibs(cacheDir string) {
	embedded, ok := nativeEntries()
	if !ok {
		return
	}
	entries, err := fs.ReadDir(embedded, ".")
	if err != nil {
		log.Printf("native: 读取内嵌清单失败: %v", err)
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := fs.ReadFile(embedded, entry.Name())
		if err != nil {
			log.Printf("native: 读取 %s 失败: %v", entry.Name(), err)
			continue
		}
		sum := sha256.Sum256(data)
		dir := filepath.Join(cacheDir, nativeDir, hex.EncodeToString(sum[:8]))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Printf("native: 创建解包目录失败: %v", err)
			continue
		}
		target := filepath.Join(dir, entry.Name())
		if _, err := os.Stat(target); err != nil {
			if err := os.WriteFile(target, data, 0o644); err != nil {
				log.Printf("native: 解包 %s 失败: %v", entry.Name(), err)
				continue
			}
			log.Printf("native: 已解包 %s", entry.Name())
		}
		_ = os.Setenv(nativeEnvName(entry.Name()), target)
	}
}

// nativeEnvName 对应 mygo/ffi.EnvVar:MYGO_NATIVE_<NAME>,NAME 取 dll 文件名去掉
// 扩展名、非字母数字转 _ 并大写(Sqlitecore.dll → MYGO_NATIVE_SQLITECORE)。
// 库名即 ffi.New(name) 的 name,与模块 mygo-plugin.json 的 libraries[].name 一致。
func nativeEnvName(file string) string {
	name := strings.TrimSuffix(file, filepath.Ext(file))
	mapped := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, name)
	return "MYGO_NATIVE_" + strings.ToUpper(mapped)
}

type browserSettingsAdapter struct {
	pool   *browser.Pool
	router *browser.Router
}

func (a browserSettingsAdapter) Configure(maxInstances int, warmTTL, sessionTTL time.Duration, maxSessions int) {
	a.pool.Configure(maxInstances, warmTTL)
	a.router.Configure(sessionTTL, maxSessions)
}

func (a browserSettingsAdapter) Status() settings.BrowserRuntimeStatus {
	st := a.pool.Status()
	warm := 0
	for _, inst := range st.Instances {
		if inst.Warm {
			warm++
		}
	}
	return settings.BrowserRuntimeStatus{Running: st.Running, Warm: warm}
}

func (a browserSettingsAdapter) StopAll() {
	a.pool.StopAll()
}
