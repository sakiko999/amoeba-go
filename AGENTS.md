# AGENTS.md

本项目（`amoeba-go` / `mygo-host`）是基于 `github.com/egoist/mygo` (v1.0.0-beta.4) 的纯 Go + WebView2 多 tab 桌面宿主，进程内无 Electron / Node 运行时。Windows（WebView2）是当前唯一已验收平台；`old/` 为旧 Electron 时代归档代码，不参与构建与 lint，**禁止修改或恢复其中的旧实现**（仅可作协议参考）。

## 目录与组件边界

- `main.go` / `state.go`：宿主入口、数据目录策略、内嵌资源/native DLL 解包、`mygo.BindAs` 绑定、主题存储与退出清理。
- `tabs/`：tab 生命周期、多 WebView 视图树、原生集成标题栏 / Tab 栏、事件广播（`tabs.changed` / `host.state` / `player.h5.play` / `profile.open` / `live.open` / `subscriptions.changed`）与原生菜单。
- `registry/`：静态页面包注册表（`page://` 与 `vendor://` scheme 服务、`component.json` 校验、HTML 重写）。仅扫描 `kind="page"`；`kind="service"` 为宿主编译期内置 Go 包，不支持目录装载。
- `services/`：内置服务 Kahn 拓扑激活（`services.go` 维护 12 个平台工厂清单，`auth.go` 汇总扫码登录配方与密钥规格）。
- `platform/`：运行时共享层（HTTP 客户端、凭据/设置中心、SQLite 存储与缓存接口、统一 loopback 媒体代理 `media_proxy.go`、WS 弹幕、MPD、搜索/Feed 契约）。
- `components/`：全部内置组件（目录按类型加前缀，运行时 ID 由各自 `component.json` 决定）：
  - `service-*`（12 个）：`api-gateway`、`storage`、`cache`、`browser`、`credentials`、`jsrunner`、`settings`、`player`、`search`、`profile`、`live`、`subscriptions`。
  - `platform-*`（12 个）：`bili`、`douyu`、`douyin`、`huya`、`twitch`、`youtube`、`weibo`、`xhs`、`tmdb`、`douban`、`bangumi`、`apple`。
  - `page-*`（19 个）：`home`、`search`、`profile`、`subscriptions`、`player-h5`、`credentials`、`settings` 及 6 个直播平台（`bili`/`douyu`/`douyin`/`huya`/`twitch`/`youtube`）各自的 `*-hot` / `*-category`。
- `web/`（Bun workspaces）：
  - `ui/`：`@demo/ui` 共享组件库（shadcn + `patterns/` Broadcast Studio 页面组合模式 + `live/` 直播页通用组件）。
  - `sdk/`：`@host/sdk` 宿主绑定类型。
  - `page-vendor/`：`vendor://` 共享 ESM 预构建层（构建与 external 约束详见 `web/page-vendor/CLAUDE.md`）。
  - `platform-icons/`：平台品牌图标、主题色与 favicon 数据。
- `scripts/`：`build.ts` + `build-cache.ts`（有界并发与指纹增量缓存编排）、`release-assets.ts`、`fetch-native.ts`、NSIS/便携打包脚本。
- `docs/`：本机排障、各平台协议调研与 UI 规范文档（`local-dev-environment.md`、`platform-third-party-research.md`、`qr-login-research.md`、`renderer-shared-layer.md`、`ui-style-guide.md` 等）。

## 常用命令与验证

```sh
bun install
bun start                                   # 增量编排前端并复用正式数据与登录态运行 dev 实例（-release-data -anon=false）
bun run dev                                 # 增量编排前端后 go run .（默认匿名隔离模式，支持 --release-data 与 -- <go-flags>）
bun run build                               # 全量发布构建：内嵌页面/vendor/Sqlitecore.dll + windowsgui
bun run scripts/build.ts fe                 # 仅构建 vendor + 全部页面
bun run scripts/build.ts pages profile home # 仅构建指定页面（-f / --force 忽略增量缓存）
bun run typecheck                           # tsc --noEmit
bun run lint                                # biome lint .
go test -count=1 ./...                      # 全量 Go 单测
```

测试与调试约束：
- Windows 默认未启用 cgo，运行 `go test` 时不要加 `-race`。
- 无图形桌面/CI 环境下按 `.github/workflows/release.yml` 跳过窗口测试：`go test -count=1 ./... -skip TestTidyHidesTargetWindow`。
- `biome.json` 已排除上游混淆脚本（`abogus.js`、`webmssdk.js`）、`testdata`、`page-player-h5/.../player` 与 `web/ui/src/components/**`；不要随意放宽业务代码的 lint 规则。
- VS Code 任务配置在 `.vscode/tasks.json`：`"dev: 宿主"` 执行 `bun start`（复用正式版数据与登录态），`"dev: 宿主 (匿名隔离)"` 执行 `bun run dev`。
- 推送 `v*` tag 触发 `.github/workflows/release.yml` 自动构建并发布单文件便携版与 NSIS 安装包（`-tags release,mygo_nodownload,mygo_noinspector`，`-ldflags "-s -w -H=windowsgui -X github.com/egoist/mygo.production=1"`）。

## 核心架构约定与关键约束

### 1. 数据目录、匿名开关与启动参数
- `main.go` 固定 `mygo.App.SetName("amoeba-go")`；正式版落在 `%APPDATA%\amoeba-go`（userData）与 `%LOCALAPPDATA%\amoeba-go`（cache）。
- dev 模式默认将 userData/cache 隔离到 `amoeba-go-dev`，传 `-release-data` 可直接复用正式版全局数据与缓存；载具 profile 根（`profileRoot`）默认复用正式版 `%LOCALAPPDATA%\amoeba-go\browser-carrier`。
- dev 默认 `-anon=true`（防止调试高频请求带凭证触发平台风控；仅影响请求，不影响 `StoredLookup` 展示登录态），需真实登录态调试时传 `-anon=false` 或在设置页覆盖。
- **WebView2 user data folder 不可并发**：不要在正式版与 dev 之间同时运行同一平台的浏览器载具。

### 2. 单库 SQLite 持久化与缓存规范
- 全部持久化状态统一收口到 `<userData>/storage.db`（使用 `mygo/plugins/sqlite` 零 cgo 运行），包含 `kv`（主题、设置）、`credentials`、`subscriptions`、`cache_entries` 四张业务表与 `_migrations`。
- **Schema 单一权威**：所有建表与版本迁移集中在 `components/service-storage/migrations.go`；不保留旧 JSON 文件运行时兼容代码。
- **`service-cache` 职责分离**：不自行打开数据库，而是注入 `platform.DB` 操作 `cache_entries` 并管理 TTL、统计与每小时定时清理。
- **跨服务共享 Feed 缓存**：个人主页（`service-profile`）与订阅页（`service-subscriptions`）共用 L1 键 `feed:<channel>:<identity>` 与 `profile.DoFeedFetch` singleflight（`components/service-profile/feed_cache.go`）。退订实体时必须联动清理 `key`、`platform:uid` 与 `feed:<channel>:<uid>` 缓存。
- **缓存严禁写入代理 URL**：持久化与内存缓存一律只存原始远程 URL；`127.0.0.1` 本机媒体代理包装仅在返回给前端的边界执行。
- **单一数据源**：抖音个人视频与社媒动态统一走 `douyin:user_social` 单源抓取与缓存，视频页从中过滤，避免重复抓包与双份存储。

### 3. WebView2 载具生命周期与平台抓取策略
- **进程级与会话级分层**（`components/service-browser`）：
  - `Pool` 按平台 profile 隔离，同平台多任务通过 `Lease` 引用计数共享进程；全部 `Lease` 释放后保持 `about:blank` 热备（默认 `WarmTTL=180s`、`MaxInstances=4`），超时或池满 LRU 停止。子进程受 Windows `KILL_ON_JOB_CLOSE` JobObject 托管，并在 `App.OnQuit` 调用 `StopAll()`。
  - `Router` 区分三类调用：短任务 `Do`（`DoOnce` 用完立即关闭 target）、扫码登录长流程 `Hold`/`DoAs`/`CloseTabAs`、有状态滚动翻页会话 `DoSession`/`CloseSession`（按 `sessionKey` 保活独立 target，默认滑动空闲 `90s`、全局上限 `2` 个 LRU，且在 `tabs.Manager.OnProfileClose` 关闭/切换个人主页 tab 时主动回收）。
- **取消平台隐式自动回退**：同时支持 `http` 与 `browser` 方案的平台（如微博、抖音）严格按 `platform.Settings` 中的 `FetchMode` 执行，不静默回退到另一套方案。
- **平台特有坑点**：
  - 小红书个人主页首屏由 SSR（`window.__INITIAL_STATE__.user.notes`）注入，前端水合时可能先发带非空 `cursor` 的第二页 `user_posted`，解析必须区分 `cursor` 是否为空并与 SSR 首屏去重合并。
  - 微博接口反序列化需容忍 `page_info` 等字段类型漂移；短文且无外链视频时前端不应再触发 `weibo:detail` 二次请求。
  - 日志严禁输出明文 Cookie、Token 或未脱敏的敏感 query 参数。

### 4. 统一本机媒体代理与 CSP
- 全宿主共用单个懒启动 `platform.MediaProxy`（在 `main.go` 构造并注入 `player`、`profile`、`subscriptions`、`search`，退出时 `Close()`）：`/i/<token>` 按域名注入防盗链 `Referer` 代理图片/实况/配乐，`/s/<token>` 代理显式带头音视频流，支持 HTTP `Range` 与 `302` 跨域名保留 `Referer`/`User-Agent`。
- 任何页面若加载本机代理资源，必须在对应 `src/renderer/index.html` 的 CSP 中放行 `http://127.0.0.1:*`（`img-src` / `media-src`）。

### 5. 多 Tab、播放器与前端共享层
- **Tab 行为**：`tabs.Manager.Create` 对单例页面按 `kind` 去重激活，个人主页按目标实体区分。顶部标题栏与 Tab 栏由 `tabs/` 原生 GPU UI 绘制（Windows 11 `VibrancyTabbed`）；`jsrunner` 作为首个创建的 WebView 开启 `AutoplayAllow` 与 `ThrottlingOff`，供 `page-player-h5` 无手势起播与后台播放；非激活 tab 下播放器应挂起不可见的弹幕渲染/轮询/统计采样，保留音频流与进度上报。
- **jsrunner 退出约束**：隐藏 WebView 必须通过 `js.Init(win)` 挂为主窗口子窗口，否则关闭主窗口后宿主进程不会退出、载具无法回收。
- **流媒体引擎约定**：抖音/斗鱼直播优先 HTTP-FLV（`mpegts.js`）；B 站/虎牙/Twitch/YouTube 保持 HLS 优先；B 站 VOD 弹幕走分段 `seg.so` 流式拉取（点播 `kind: "video"` 归入 `"vod"` 链路）。
- **UI 与 `page-vendor` 约定**：
  - 视觉遵循 Broadcast Studio 体系，通用组合模式沉淀到 `web/ui/src/patterns/`（`PageShell`、`SocialDetailLayout`、`SocialMediaStage`、`ProgressBar` 等）。
  - `web/ui/src/styles/theme.css` 使用 `@import "tailwindcss" source(none);`，各页面 CSS 须显式声明 `@source`；滚动条与亮暗主题跟随 `.dark`（`color-scheme` + `.ui-scrollbar` / `.ui-scrollbar-dark`）。
  - 共享层改动涉及 `web/ui` 或 `web/platform-icons` 时须重建 `web/page-vendor` 再打包消费页面（`scripts/build.ts` 会自动串联）；严禁在 `web/page-vendor` 将 entry 自身的包设为 external，共享包组件也不要依赖消费方 Tailwind 扫描不到的类名（详见 `web/page-vendor/CLAUDE.md`）。

## 扩展新组件的最小 checklist

- **新增页面组件**：创建 `components/page-<name>/` 与 `component.json`（`kind: "page"`），加入根 `package.json` 的 `workspaces`；`scripts/build.ts` 与 `main.go:discoverPages` 自动发现，无需手工登记。
- **新增内置服务/平台组件**：在 `components/` 下实现 `platform.Service`（含 `go:embed` 的 `component.json`）；平台服务登记到 `services/services.go`（如需扫码登录/密钥则同步登记 `services/auth.go`），宿主依赖型服务在 `main.go` 构造后传入 `services.Activate`。
