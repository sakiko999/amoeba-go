# mygo 多 tab 宿主（Go + WebView2）

Go 单二进制桌面宿主：native UI 窗口 + 多 WebView tab，页面组件（静态页面包）+ 内置 Go 服务
（平台数据 / 播放器 / 聚合搜索），宿主进程内无 JS 运行时。旧 Electron 实现整体归档在
`old/`，不参与构建。

## 布局

```
main.go / state.go     窗口装配、组件激活入口、主题存储
components/            内置组件（目录名按类型前缀，manifest 里的 id 仍是组件 id）
  platform-*×12        平台数据服务（含扫码登录配方与密钥元数据）
  service-api-gateway/ 平台 API 注册中心（namespace ops 路由）
  service-browser/     浏览器载具池与 CDP 桥
  service-credentials/ 登录会话、凭据镜像与密钥存取（平台配方在 platform-*）
  service-jsrunner/    签名 JS 隐藏 WebView 执行面（host.js）
  service-player/      播放服务组件（解析平台流，统一交给 player-h5 页面）
  service-search/      聚合搜索服务（多平台 fan-out + 流式 Channel + 结果缓存）
  service-profile/     个人主页服务组件（tab 打开 + 视频/回看列表渠道路由）
  service-live/        直播发现服务（热门/分区渠道路由与分区 tab 复用）
  page-credentials/    登录态与密钥页
  page-home/           首页（分栏目入口）
  page-search/         聚合搜索页（页面组件，vite 产物 out/page）
  page-{bili,douyu,huya,twitch,youtube}-{hot,category}/
                       支持热门/分区的平台直播页（业务组件在 web/ui/src/live）
  page-player-h5/      H5 播放器页（hls.js/dash.js/flv.js，全部播放路径）
  page-profile/        个人主页页（资料卡 + 直播间 + 视频/回看列表）
platform/              运行时共享层（HTTP/缓存/凭证/WS 弹幕/MPD/搜索契约）
registry/              组件注册表（page:// 与 vendor:// 静态服务、manifest 校验、HTML 重写）
services/              组件装配（Kahn 拓扑激活，编译期工厂清单）
tabs/                  tab 生命周期、原生视图（loading/空态/错误页）与菜单
scripts/               构建编排（build.ts：chrome + 页面自动发现 + go，dev/build 子命令）
web/                   宿主侧 TS 资产（bun workspaces）
  chrome/              tab 条前端（React 19 + @demo/ui，产物 embed 进宿主）
  ui/                  @demo/ui 公共组件库（chrome 与页面组件共用）
  sdk/                 @host/sdk 页面类型
  page-vendor/         renderer 共享层（vendor:// 预构建 + import map + CSP hash）
  platform-icons/      平台图标共享包（simple-icons + 虎牙/斗鱼/抖音 favicon）
docs/                  当前环境说明与平台协议调研
old/                   Electron 时代全部遗留（归档，不参与构建）
```

## 命令

```sh
bun install
bun run dev        # chrome + 页面组件构建后 go run .（dev：独立数据目录 + 复用正式版登录态）
bun run build      # 同上，GUI 子系统单文件产物在 tmp/mygo-host/（含内嵌 native 库）
bun run typecheck  # tsc --noEmit（TS 侧）
bun run lint       # biome
go test ./...      # Go 侧
```

dev 与正式版的数据目录：

- 正式版（安装/便携）：`%APPDATA%\amoeba-go`（`credentials.json`、`subscriptions.json`、
  `provider-cache`、`host-state.json`）、`%LOCALAPPDATA%\amoeba-go`（载具 profile、内嵌资源解包）。
- dev（`bun run dev` / dlv）：`%APPDATA%\amoeba-go-dev`、`%LOCALAPPDATA%\amoeba-go-dev`，
  但**载具 profile、`credentials.json` 与 `subscriptions.json` 都共用正式版**
  （后两者仍是 `%APPDATA%\amoeba-go\credentials.json`、`subscriptions.json`）——
  正式版扫码登录后，dev 实例不用重新登录；订阅也在两边实时同步。
  登录态页也直接显示已登录。`-profile <dir>` 可指定别的载具根；`-anon`
  强制匿名（dev 默认开启，避免平台请求高频带登录凭证触发风控；只影响请求，
  不影响登录态展示）。
  ⚠️ WebView2 user data folder 不能并发：同一平台的载具不要在正式版与 dev 里同时跑。

Windows（WebView2）是当前唯一已验收平台；macOS/Linux 尚未做运行时适配。

## 搜索与直播

聚合搜索只有 `entity` 一种 scope：命中主播/频道/UP 主，直播状态是实体条目的补充字段
（`liveStatus` / `roomId` / `online`），不提供独立的「搜直播间」。

- `bili` / `douyu` / `huya` / `twitch`：搜索结果自带直播状态。
- `youtube`：频道搜索后追加一次直播搜索，按频道 ID 关联在播场；失败只丢直播补充信息。
- `douyin`：抖音号/主页链接直查时用网页版资料接口补 `live_status`；关键词被动搜索
  只读取页面响应里已有的字段，不逐条补请求（避免一次搜索放大成 20 次签名请求）。

## 发布

推送 `v*` tag 触发 GitHub Actions，构建并发布 Windows 单文件与安装程序。构建用
`go build -H=windowsgui`（GUI 子系统，不带 console 窗口）+ `production=1`，并把
sqlite 插件的 `Sqlitecore.dll` 内嵌进 exe、启动时解包到缓存（单文件发布）：

```sh
git tag v0.1
git push origin v0.1
```

产物：

- `amoeba-go-v0.1-windows-amd64.exe`：单文件，页面组件与共享层内嵌，首次启动解包到缓存。
- `amoeba-go-setup-v0.1-windows-amd64.exe`：当前用户安装，含开始菜单快捷方式与卸载项。
