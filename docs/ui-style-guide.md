# Broadcast Studio UI 风格指南与子页面盘点

> 修订记录：2026-12-02 初版盘点（R1/M1）；2026-12-03 M2–M4 全量收敛终版回校（M5）。
> 适用范围：全仓库 19 个 `components/page-*` 受管子页面（7 个非直播功能页 + 12 个直播平台页）、共享组件库 `web/ui`（`@demo/ui`）、平台视觉包 `web/platform-icons`（`platform-icons`）及共享预构建层 `web/page-vendor`。
> 排除边界：顶部宿主 tab 条 `web/chrome`、旧架构归档 `old/`、以及 `components/page-player-h5`（尤其 `src/renderer/src/player/`）的纯黑方角播放舞台与社媒详情中的深色媒体画布（`SocialMediaStage` / `SocialAudioBar`）均**不纳入**主题跟随与卡片化视觉收敛；详情见第 6 节。

## 结论速览

本项目前端页面统一遵循 **Broadcast Studio** 视觉体系：以 `web/ui/src/styles/theme.css` 定义的 neutral `oklch` 语义变量和 `PageShell` 顶部点阵微光画布为基线，通过 `window.hostState` 与共享 `initHostTheme()` / `mountThemedPage()` 实现亮暗主题同步，并借助 `web/page-vendor` 实现全 19 页 `vendor://` 运行时去重。

经 M1 盘点并完成 M2–M4 收敛后，此前存在的 5 类系统性分叉均已收口至共享层与全部 19 个受管子页面：

| 维度 | M1 盘点偏差（已消除） | M2–M4 收敛终态 |
|---|---|---|
| 构建与 `page-vendor` | 仅 6 页接入 `page-vendor`；`page-home` 与 12 个直播页未接入且缺少 CSP `<meta>`；12 个直播页 `scripts/pack.ts` 残留 `"search"` 硬编码 | `@demo/ui/live` 已作为独立 entry 纳入 `web/page-vendor`（`SHARED_SPECIFIERS` 共 7 项）；全部 19 个 `components/page-*` 均已接入 `vendorImportMapPlugin`、`CSP_ANCHOR` 与对应媒体 CSP，并清除 `pack.ts` 残留 |
| 主题桥接与暗色品牌色 | 6 份 `main.tsx` + 12 份 `mount.tsx` 复制 `applyHostTheme`；`douyin`（`#161823`）在暗色下隐形；`subscriptions` 额外使用 DOM 主题观察器维护 `isDark` | 共享 `initHostTheme()` / `mountThemedPage()` 落地于 `web/ui/src/patterns/hostTheme.ts`（并在 `@demo/ui/live` 重导出）；12 份 `mount.tsx` 已删除；`web/platform-icons/src/index.tsx:79-130` 统一提供 `platformThemeColors` / `platformCssColor` / `resolvePlatformColor` |
| 共享 CSS 与 Tailwind 扫描 | `.platform-chip` 50 行 CSS 在 `search` 与 `subscriptions` 重复；`subscriptions` 存在 164 行混合 CSS 与原生 `<dialog>`/`.section-tablist` | `.platform-chip` 收敛至 `web/ui/src/styles/theme.css:264-324`；`search` 与 `subscriptions` 重复 CSS 全部清理，`subscriptions/styles.css` 精简为 68 行（仅保留 `.smosaic` 于 `:15-68`） |
| 原语与组合模式复用 | 手写顶部状态胶囊、`bg-card` vs `bg-card/90` 混用、原生 `<input>`/`<select>`/`<dialog>`、原生 confirm 确认框、手写虚线空态、直接用 `Loader2`、多处头像无回退 | `web/ui/src/patterns/` 补齐并统一了 `StudioCard`、`StatusPill`/`StatusBadge`、`PlatformFilterChips`、`SegmentedControl`/`FilterPillGroup`、`UserAvatar`、`RadioTile`/`PresetRadioCard`、`SocialDetailDialog`、`formatRelativeTime`、`EmptyState(compact)`、`MediaCover(portrait+topLeft)`；修复 `Tabs variant="line"`、`Dialog`/`AlertDialog` 与 `web/ui/src/live/` 8 项缺陷；全业务层无裸 `Loader2` |
| 直播页元数据与命名 | `bili`/`douyu`/`huya` 的 `component.json` `color` 与 `platform-icons` 不一致；`douyin` 两页 `<title>` 与 `name` 偏差；`twitch-hot` `title` 语序倒置 | 12 个直播页 `component.json` `color` 全量对齐 `web/platform-icons`；`douyin` `<title>` 对齐 `抖音热门`/`抖音分区`；`twitch-hot` `title` 对齐 `Twitch 直播热门`；12 页 `package.json` 与 `bun.lock` 补齐 `@tailwindcss/vite` |

---

## 1. 全量资产盘点与现状矩阵（M1 盘点基线 → M2–M4 收敛终态）

### 1.1 共享层与宿主主题基础设施

```text
x:\electron-tabs-demo
├── state.go & tabs/               # Go 宿主主题持久化、WebView 预绘制底色与 window.hostState 注入
├── web/sdk/src/index.ts           # @host/sdk：Theme / HostState / TabApi 类型契约
├── web/platform-icons/src/        # platform-icons：10 个平台视觉定义、品牌色与亮暗对比度工具
├── web/page-vendor/               # vendor:// 运行时 ESM 共享预构建层与 import-map 注入插件
└── web/ui/                        # @demo/ui：theme.css + 61 个 shadcn 原语 + patterns/ + live/
```

#### (a) `web/ui`（`@demo/ui`）包导出与关键原语现状

- **包入口与工具链配置**：
  - `web/ui/package.json:1-11` 导出 `"."`（`./src/index.ts`）、`"./theme.css"`（`./src/styles/theme.css`）、`"./live"`（`./src/live/index.ts`）、`"./components/*"`、`"./lib/*"`、`"./hooks/*"`。
  - `web/ui/components.json:1-21` 声明 shadcn `style: "new-york"`、`baseColor: "neutral"`、`cssVariables: true`、`iconLibrary: "lucide"`、`rsc: false`。
  - `web/ui/src/index.ts:1-63` 全量导出 `src/components/ui/*` 下 **61 个原语文件**（`:2-62`）与 `./patterns`（`:63`）；**不导出 `./live`**（由 `@demo/ui/live` 独立子路径导出）。
  - `biome.json:29-35` 仅排除 `web/ui/src/components/**` 与 `web/ui/src/hooks/**`；`web/ui/src/patterns/**`、`web/ui/src/live/**` 与 `web/ui/src/styles/**` 均受 Biome lint 约束，且受根目录 `tsconfig.json:16-17,31-32` 的 `strict: true` 与 `noUncheckedIndexedAccess: true` 约束。
- **shadcn 原语样式与 Broadcast Studio 基线（M1 偏差 → M2 收敛终态）**：

| 原语组件 | 源文件与行号 | M1 盘点偏差 | M2–M4 收敛终态 |
|---|---|---|---|
| `Button` | `web/ui/src/components/ui/button.tsx:6-63` | 默认 `rounded-md`（`:7,24-26,28`），各页按钮圆角混用（`h-6 rounded-full` / `rounded-lg` / `rounded-xl`） | 保留通用原语 `rounded-md` 默认值；Broadcast Studio 页面内卡片/弹窗操作按钮统一使用 `rounded-xl`（如 `LiveCard.tsx:92`、`LiveList.tsx:118`、`CategoryPage.tsx:177`、`ResultItem.tsx:154`、`KeySection.tsx:82,91`、`LoginDialog.tsx:89,97`） |
| `Card` | `web/ui/src/components/ui/card.tsx:4-91` | 默认 `rounded-xl border bg-card py-6 shadow-sm`（`:9`），页面内 `bg-card` / `bg-card/85` / `bg-card/90` 混用 | 收敛为共享 `StudioCard`（`web/ui/src/patterns/StudioCard.tsx:81-116`，固定 `rounded-2xl border bg-card/90 shadow-xs transition-all`） |
| `Tabs` / `TabsList` / `TabsTrigger` | `web/ui/src/components/ui/tabs.tsx:25-74` | `variant="line"` 缺少底边框、`flex-1` 强制拉伸、`after:bottom-[-5px]` 与 `after:bg-foreground` 导致 `page-profile` 强行内联覆写 | 已在 `tabs.tsx:32,66-68` 修复：`TabsList` `variant="line"` 使用 `w-full justify-start gap-1 overflow-x-auto rounded-none border-b border-border/70 bg-transparent p-0`；`flex-1` 限定于 `variant="default"`；`variant="line"` `TabsTrigger` 设为 `flex-none rounded-none bg-transparent px-3.5 py-2.5` + `after:bottom-0 after:bg-primary`；`page-profile`（`App.tsx:185-189`）与 `page-subscriptions`（`App.tsx:310-343`）零覆写复用 |
| `DialogContent` | `web/ui/src/components/ui/dialog.tsx:48-80` | 原默认 `rounded-lg border`，各弹窗圆角不一致 | `:62` 已统一默认为 `rounded-2xl border border-border/80 bg-background p-6 shadow-lg`；`LoginDialog.tsx:61`、`SocialDetailLayout.tsx:38`、`SubscribeDialog.tsx:73` 均对齐 |
| `AlertDialogContent` | `web/ui/src/components/ui/alert-dialog.tsx:47-68` | 原默认 `rounded-lg border`，且 `page-credentials` 曾用原生确认框 | `:61` 已统一默认为 `rounded-2xl border border-border/80 bg-background p-6 shadow-lg`；`page-credentials/App.tsx:212-244` 已迁入 `AlertDialog` |
| `Empty` / `EmptyState` | `web/ui/src/components/ui/empty.tsx:4-103`, `web/ui/src/patterns/ErrorBanner.tsx:60-104` | `EmptyState` 仅一种 `p-6 md:p-12` 大内边距，列表局部空态被迫手写虚线块 | `EmptyState` 已扩展 `variant?: "default" | "compact"`（`ErrorBanner.tsx:65,72,75-103`），`compact` 渲染 `gap-3 rounded-2xl border border-dashed border-border/80 bg-card/40 px-5 py-6 md:p-6` |
| `Input` / `InputGroup` | `input.tsx:4-20`, `input-group.tsx:11-170` | `page-subscriptions` 残留原生 `<input>` | 搜索与表单页统一采用 `@demo/ui` `Input` / `InputGroup`（`page-home/HeroBento.tsx:170-193`、`page-subscriptions/App.tsx:359-366`、`SubscribeDialog.tsx:216,369,385`、`KeySection.tsx:69`），全仓 19 页已无裸 `<input>`（`player/` 注释说明除外） |
| `Select` / `RadioGroup` / `Switch` | `select.tsx:8-189`, `radio-group.tsx:6-42`, `switch.tsx:5-32` | `page-subscriptions` 残留原生 `<select>`；`page-settings` 3 处重复单选瓷砖 | `SubscribeDialog.tsx:345` 已迁入 `Select`；共享 `RadioTile` / `PresetRadioCard` 收敛至 `web/ui/src/patterns/RadioTile.tsx:14-113` |
| `Spinner` / `Skeleton` / `ScrollArea` / `Badge` | `spinner.tsx:4-15`, `skeleton.tsx:3-13`, `scroll-area.tsx:5-55`, `badge.tsx:6-47` | 业务层多处直接导入 `Loader2` | `Loader2` 仅保留在 `web/ui/src/components/ui/{sonner,spinner}.tsx`；全 `patterns/`、`live/` 与 19 个 `components/page-*` 均统一使用 `Spinner` |

- **`web/ui/src/live/` 内部现状（`@demo/ui/live`）**：
  - 导出（`web/ui/src/live/index.ts:1-8`）：`CategoryPage`、`LiveCategoryPage`、`LivePage`、`type HostTheme`、`initHostTheme`、`mountThemedPage` 及 `./types`。
  - M1 盘点的 8 项缺陷已全部在 M2 修复落地：
    1. `Spinner` 替换 `Loader2`（`LivePage.tsx:5,67`、`LiveList.tsx:6,124`、`CategoryPage.tsx:7,122`）；
    2. `ErrorBanner` 补全 `onRetry` 重试回调（`LivePage.tsx:75`、`CategoryPage.tsx:130`、`LiveList.tsx:94`）；
    3. `LivePage.tsx:81` 骨架屏数量对齐为 `CardGridSkeleton count={6} columns={2}`（与 `LiveList.tsx:87` 一致）；
    4. `CardGridSkeleton`（`web/ui/src/patterns/LoadingProgress.tsx:72-75`）2 列断点对齐为 `grid gap-3 md:grid-cols-2`（匹配 `LiveList.tsx:101`）；
    5. `CardGridSkeleton`（`LoadingProgress.tsx:75`）3 列间距对齐为 `grid gap-4 sm:grid-cols-2 lg:grid-cols-3`（匹配 `CategoryGrid.tsx:15`）；
    6. `CategoryPage.tsx:139-145` 空分区列表渲染 `<EmptyState icon={<LayoutGrid />} title="暂无直播分区" ... />`；
    7. `CategoryList`（`CategoryPage.tsx:172-183`）补全 `返回全部分区` 按钮；`web/ui/src/live/api.ts:50-57` `onOpenCategory` 返回 `bridge().on(...)` 退订函数并在 `LiveCategoryPage`（`CategoryPage.tsx:45-51`）cleanup 中调用 `off()`；
    8. `LiveCard.tsx:28` 修复为 `item.thumbnail || item.author?.avatar` 空串回退；`LiveCard.tsx:45-50` 与 `CategoryCard.tsx:36-41` 均已迁入 `<StudioCard interactive accentColor={color} glow ...>`（获得 `hover:-translate-y-0.5` 与 `focus-within` 环），且 `LivePage.tsx:29`、`LiveCard.tsx:27`、`CategoryPage.tsx:78,162`、`CategoryCard.tsx:19` 统一使用 `platformCssColor(namespace)`；`LiveList.tsx:118`「加载更多」按钮已对齐 `rounded-xl`。

#### (b) `web/platform-icons`（`platform-icons`）10 平台权威色表与亮暗自适应工具

`web/platform-icons/src/index.tsx:27-40` 为全仓平台名称、图标与品牌主色的唯一权威来源（`FALLBACK_COLOR = "#7aa2f7"` 位于 `:40`），`:79-130` 新增导出 `relativeLuminance`、`platformThemeColors`、`platformCssColor` 与 `resolvePlatformColor`（同步在 `web/page-vendor/entries/platform-icons.ts:3-12` 重导出）：

| `namespace` | `label`（显示名） | `color`（Hex） | 图形来源 | 源码行号 | 亮暗对比度适配（`:95-130`） |
|---|---|---|---|---|---|
| `apple` | `Apple Podcasts` | `#9933CC` | `simple-icons` (`siApplepodcasts`) | `index.tsx:28` | 亮暗均可见 |
| `bili` | `B站` | `#00A1D6` | `simple-icons` (`siBilibili`) | `index.tsx:29` | 亮暗均可见 |
| `douban` | `豆瓣` | `#2D963D` | `simple-icons` (`siDouban`) | `index.tsx:30` | 亮暗均可见 |
| `douyin` | `抖音` | `#161823` | `DOUYIN_PNG` favicon | `index.tsx:31` | **`light: "#161823"` / `dark: "#fe2c55"`**（`platformCssColor` 输出 `light-dark(#161823, #fe2c55)`） |
| `douyu` | `斗鱼` | `#ff5e23` | `DOUYU_PNG` favicon | `index.tsx:32` | 亮暗均可见 |
| `huya` | `虎牙` | `#ff8d28` | `HUYA_PNG` favicon | `index.tsx:33` | 亮暗均可见 |
| `twitch` | `Twitch` | `#9146FF` | `simple-icons` (`siTwitch`) | `index.tsx:34` | 亮暗均可见 |
| `weibo` | `微博` | `#E6162D` | `simple-icons` (`siSinaweibo`) | `index.tsx:35` | 亮暗均可见 |
| `xhs` | `小红书` | `#FF2442` | `simple-icons` (`siXiaohongshu`) | `index.tsx:36` | 亮暗均可见 |
| `youtube` | `YouTube` | `#FF0000` | `simple-icons` (`siYoutube`) | `index.tsx:37` | 亮暗均可见 |

#### (c) `web/page-vendor`、`web/sdk` 与 Go 宿主主题桥接

- `web/page-vendor/scripts/import-map.ts:21-33,69-87`：定义 7 项 `SHARED_SPECIFIERS`（`react`、`react/jsx-runtime`、`react-dom`、`react-dom/client`、`@demo/ui`、`@demo/ui/live`、`platform-icons`）与 `CSP_ANCHOR = "script-src 'self' vendor:"`；构建时在 `<meta http-equiv="Content-Security-Policy">` 后注入 `<script type="importmap">` 并追加 `'sha256-<hash>'`。
- `web/page-vendor/entries/demo-ui-live.ts:1-7` 与 `web/page-vendor/scripts/build.ts:83-93`：`@demo/ui/live` 通过独立 entry `demo-ui-live` 预构建，仅 external `react` 系与 `platform-icons`（相对导入 `../patterns` 与 `../components/ui/*` 按需内联，严禁 external `@demo/ui`）。`web/page-vendor/CLAUDE.md:25` 与 `docs/renderer-shared-layer.md:41` 已同步更新完整消费页清单（含 `home` 与 12 个直播页）。
- `scripts/build.ts:213-299`：先以 `web/page-vendor`、`web/ui`、`web/platform-icons` 等指纹增量构建 `page-vendor`，存在 `manifest.json` 时注入 `PAGE_VENDOR_EXTERNAL="1"` 并并发打包 `web/chrome` 与全部 19 个 `kind === "page"` 子页面。
- Go 宿主主题桥接（`state.go:11-86`、`tabs/manager.go:203-214,548-596`、`tabs/pagebridge.go:10-36`、`web/sdk/src/index.ts:10-23,230-247`）：
  - `state.go:16-27` 定义窗口/chrome 底色（`#171717` / `#fafafa`）与页面 WebView 预绘制底色 `contentBackgrounds`（`dark: "#0a0a0a"`、`light: "#ffffff"`，与 `theme.css` `--background` 对齐）；
  - `tabs/pagebridge.go:28-31` 向页面注入 `window.hostState = { initial: { theme }, onChanged(cb) }`；
  - `tabs/manager.go:569-571` 明确标注 `mygo.Theme.SetSource` 不影响已创建 WebView，已打开页面依赖 `theme.css` 的 `:root` / `.dark` 内 `color-scheme` 跟随 `.dark` 切换。

---

### 1.2 全量 19 个 `components/page-*` 子页面盘点与收敛终态

#### (a) 7 个非直播功能页（M1 盘点不一致项 → M3/M5 收敛终态）

| 页面目录 | `component.json` (`id` / `name` / `color`) | M1 原盘点不一致项 | M3/M5 收敛终态与边界说明 |
|---|---|---|---|
| `components/page-home` | `home` / `首页` / `#7aa2f7`（`:1-8`） | 未接入 `page-vendor`、缺失 CSP `<meta>`；内联 `applyHostTheme`；`PlatformStageCard` 未处理 `douyin` 暗色对比度；混用 `bg-card`/`bg-card/85`/`bg-card/90`、手写角落光晕/图标盒/`REGION_TABS`/直播徽标 | **已收敛**：`vite.config.ts:16-58` 接入 `SHARED_EXTERNAL` + `vendorImportMapPlugin`；`index.html:6-9` 补全 CSP（`script-src 'self' vendor:; img-src 'self' data: https:`）；`main.tsx:1-5` 改用 `mountThemedPage(<App />)`；`styles.css:2-4` 以 `@import "@demo/ui/theme.css";` + `@source "./";` + `@source "../../../../web/ui/src";` 保留两级目录结构；`App.tsx`/`HeroBento.tsx`/`PlatformStage.tsx` 全面改用 `StudioCard`、`BrandIconBox`、`StatusPill`、`StatusBadge`、`SegmentedControl`、`EmptyState`、`platformCssColor`；保留 `HomeTopRail` + `SpotlightHero`（`HeroBento.tsx:46-208`，`<h1>` 位于 `:161`） |
| `components/page-search` | `search` / `搜索` / `#9ece6a`（`:1-8`） | 内联 `applyHostTheme`；`styles.css` 含 50 行重复 `.platform-chip`；重复 `PlatformChips.tsx`；手写 `GroupErrorNote`/结果分组头/虚线空态；`IdleDiscovery` 与 `ResultItem` 未处理 `douyin` 暗色对比度；存在未使用的 `pageLabels.ts` 与 `platformColor` 重导出 | **已收敛**：`main.tsx:1-5` 改用 `mountThemedPage(<App />)`；`styles.css` 精简为 13 行；`PlatformChips.tsx` 与死文件 `pageLabels.ts` 已删除，`platforms.ts:1` 移除未使用 `platformColor`；`App.tsx`/`ResultGroup.tsx`/`ResultItem.tsx` 改用 `PlatformFilterChips`、`StatusPill`、`SectionHeader`、`BrandIconBox`、`ErrorBanner`、`EmptyState(compact)`、`StudioCard`、`platformCssColor` 与 `rounded-xl` 按钮；保留 Spotlight 顶部状态条与搜索指挥区（`App.tsx:188-251`，`<h1>` 位于 `:206`） |
| `components/page-profile` | `profile` / `个人主页` / `#bb9af7`（`:1-8`） | 内联 `applyHostTheme`；直接用 `platformColor()` 导致抖音暗色隐形；`App.tsx` 长串内联覆写 `TabsList`/`TabsTrigger`；3 处手写头像（2 处缺 `onError`）；`MediaNoteCard` 手写 3:4 封面；`formatPublishedAt` 缺「刚刚」「昨天」「天前」；3 处裸用 `Loader2`；本地 `SocialDetailDialog.tsx` 与 `subscriptions` 同构 | **已收敛**：本地 `SocialDetailDialog.tsx` 已删除，`platforms.ts:1` 移除未使用 `platformColor`；`main.tsx` 改用 `mountThemedPage`；`App.tsx:157` 改用 `platformCssColor`，`:185-189` 零覆写使用 `<TabsList variant="line">`，`:261` 改用 `UserAvatar`；`SocialSection.tsx` 改用 `UserAvatar`、`Spinner`、`formatRelativeTime`、共享 `SocialDetailDialog` 及 `<MediaCover aspect="portrait" topLeft={...} topRight={...} />`（`:177-200`）；保留 `ProfileHero`/`LiveRoomCard`/`MediaNoteCard`/`FeedPostCard` 专属排版壳（对齐 `rounded-2xl border-border/80 bg-card/90`） |
| `components/page-subscriptions` | `subscriptions` / `订阅` / `#f7768e`（`:1-8`） | 内联 `applyHostTheme` + DOM 主题观察器维护 `isDark`；`styles.css` 164 行混合 CSS；顶部状态条独立于 `PageHeader`；自建 `SectionNav` 与 2 份平台芯片；原生 `<input>`/`<select>`/`<dialog>`（弹窗含双 `<h1>`）；3 处筛选胶囊/虚线空态；4 处头像（2 处缺 `onError`）；2 处 `Loader2`；本地 `SocialDetailModal.tsx` 硬编码 `#6366f1` | **已收敛**：本地 `SocialDetailModal.tsx` 已删除；`styles.css` 精简为 68 行（仅 `:15-68` 保留 `.smosaic`）；`main.tsx` 改用 `mountThemedPage`；`App.tsx` 移除主题观察器，将 `StatusPill` 与操作按钮收口至 `PageHeader.actions`（`:231-273`），改用 `Tabs variant="line"`（`:310-343`）、`PlatformFilterChips`（`:349-357`）、`Input`（`:359-366`）；`EntityGrid`/`LiveRoomsSection`/`SocialFeedSection`/`SocialCard` 改用 `StudioCard`、`FilterPillGroup`、`EmptyState(compact)`、`UserAvatar`、`StatusBadge`、`Spinner`、`formatRelativeTime`、共享 `SocialDetailDialog`、`platformCssColor`；`SubscribeDialog.tsx` 迁入 `@demo/ui` `Dialog`（`:73` `bg-background`、`:106` `.ui-scrollbar`）、`Input`、`Select`、`PlatformFilterChips` 并更新 `:2` JSDoc |
| `components/page-credentials` | `credentials` / `登录态与密钥` / `#f5c542`（`:1-8`） | 内联 `applyHostTheme`；未处理抖音暗色品牌色；顶部状态条位于 `PageHeader` 上方；原生确认框退出登录；`KeySection` 手写头部、按钮 `rounded-lg`、错误用 `text-primary`；`LoginDialog` 圆角未对齐 `rounded-2xl`/`rounded-xl`；2 处 `Loader2` | **已收敛**：`main.tsx` 改用 `mountThemedPage`；`App.tsx` 将 `StatusPill` 收口至 `PageHeader.actions`（`:158-169`），改用 `AlertDialog`（`:212-244`）、`StudioCard`、`BrandIconBox`、`StatusBadge`、`Spinner`、`platformCssColor`（`:260`），`PageShell` 保留默认 `max-w-5xl`（`:151`）以容纳 3 列平台卡片网格（`:188`）；`KeySection.tsx` 改用 `SectionHeader`（`:48-52`）、`ErrorBanner`（`:104`）、`StatusBadge`（`:107`）与 `rounded-xl` 控件；`LoginDialog.tsx` 改用 `Spinner`（`:69`）、`rounded-2xl border-border/80`（`:61`）与 `rounded-xl` 按钮（`:89,97`） |
| `components/page-settings` | `settings` / `设置` / `#6366f1`（`:1-8`） | 内联 `applyHostTheme`；`ComponentsSection` 直接用 `platformColor()` 导致抖音暗色隐形；3 处重复 `RadioTile` 与 2 份 `PresetRadioCard`；1 处手写 amber 徽标 | **已收敛**：`main.tsx` 改用 `mountThemedPage`；`GlobalSection.tsx` 复用 `RadioTile`（`:59`）与 `StatusBadge`（`:81`）；`CacheSection.tsx` 复用 `PresetRadioCard`（`:67,76`）；`ComponentsSection.tsx` 复用 `PresetRadioCard`（`:108-143`）、`RadioTile`（`:201`）、`StudioCard`、`BrandIconBox`、`platformCssColor`（`:159`）；`PageShell` 保留默认 `max-w-5xl`（`App.tsx:100`）以容纳 3 列平台方案网格（`ComponentsSection.tsx:74`），`App.tsx:111` 保留内联瞬时操作反馈胶囊 |
| `components/page-player-h5` | `player-h5` / `H5 播放器` / `#7aa2f7`（`:1-8`） | `vite.config.ts` `SHARED_EXTERNAL` 冗余列入未使用的 `"@demo/ui"`；`index.html` 注释滞后 | **合规边界保留**：`vite.config.ts:20-25` 已移除未使用的 `"@demo/ui"`（仅保留 `react`、`react/jsx-runtime`、`react-dom`、`react-dom/client`），`index.html:5` 同步注释；`main.tsx:1-11` 不调用 `initHostTheme`/`mountThemedPage`，`styles.css:1-13` 保留 `@import "tailwindcss";` 与 `body { background: #000; }`，`App.tsx:45-71` 与 `player/` 原契约完整保留 |

#### (b) 12 个直播平台子页面全量矩阵（M1 盘点不一致项 → M4 收敛终态）

**M1 原盘点共性偏差（已全量消除）**：
1. 12 页 `vite.config.ts` 未接入 `SHARED_SPECIFIERS` 与 `vendorImportMapPlugin`；
2. 12 页 `scripts/pack.ts` 残留从 `page-search` 复制的 `"search"` 硬编码文案；
3. 12 页 `src/renderer/index.html` 缺失 CSP `<meta>` 锚点；
4. 12 页存在逐字节重复的 `src/renderer/mount.tsx`（含 `applyHostTheme` + `window.hostState`）；
5. 12 页 `package.json` 缺少显式 `"@tailwindcss/vite": "^4.3.3"`；
6. 元数据偏差：`bili-*`（`#23ade5`→`#00A1D6`）、`douyu-*`（`#ff7a00`→`#ff5e23`）、`huya-*`（`#ff9d2e`→`#ff8d28`）色值不一致；`douyin-hot`/`douyin-category` `<title>` 为 `抖音直播热门`/`抖音直播分区`（偏离 `name`）；`twitch-hot` `title` 为 `Twitch 热门直播`（语序倒置）。

**M4 收敛终态全量核验矩阵**（12 页均已删除 `mount.tsx`、`main.tsx` 改用 `mountThemedPage`、`vite.config.ts` 接入 `SHARED_SPECIFIERS` + `vendorImportMapPlugin`、`index.html` 含 `script-src 'self' vendor:` CSP、`pack.ts` 无 `"search"` 残留、`styles.css` 均为两级 `@source "../../../../web/ui/src";`、`package.json` 与 `bun.lock` 均补齐 `"@tailwindcss/vite": "^4.3.3"`）：

| 页面目录 | `component.json` (`id` / `name` / `color`) | `index.html:10` `<title>` | `main.tsx` `title` prop | `hotKey` / `categoryKey` | M4 收敛状态 |
|---|---|---|---|---|---|
| `components/page-bili-hot` | `bili-hot` / `B站热门` / `#00A1D6` | `B站热门` | `B站直播热门` | `bili:live:hot` | 已收敛（色值已对齐 `#00A1D6`） |
| `components/page-bili-category` | `bili-category` / `B站分区` / `#00A1D6` | `B站分区` | `B站直播分区` | `bili:live:areas` | 已收敛（色值已对齐 `#00A1D6`） |
| `components/page-douyu-hot` | `douyu-hot` / `斗鱼热门` / `#ff5e23` | `斗鱼热门` | `斗鱼直播热门` | `live:douyu:hot` | 已收敛（色值已对齐 `#ff5e23`） |
| `components/page-douyu-category` | `douyu-category` / `斗鱼分区` / `#ff5e23` | `斗鱼分区` | `斗鱼直播分区` | `live:douyu:categories` | 已收敛（色值已对齐 `#ff5e23`） |
| `components/page-douyin-hot` | `douyin-hot` / `抖音热门` / `#161823` | `抖音热门` | `抖音直播热门` | `live:douyin:hot` | 已收敛（`<title>` 对齐 `抖音热门`；运行时经 `platformCssColor` 输出 `light-dark(#161823, #fe2c55)`） |
| `components/page-douyin-category` | `douyin-category` / `抖音分区` / `#161823` | `抖音分区` | `抖音直播分区` | `live:douyin:categories` | 已收敛（`<title>` 对齐 `抖音分区`；运行时暗色适配 `#fe2c55`） |
| `components/page-huya-hot` | `huya-hot` / `虎牙热门` / `#ff8d28` | `虎牙热门` | `虎牙直播热门` | `live:huya:hot` | 已收敛（色值已对齐 `#ff8d28`） |
| `components/page-huya-category` | `huya-category` / `虎牙分区` / `#ff8d28` | `虎牙分区` | `虎牙直播分区` | `live:huya:categories` | 已收敛（色值已对齐 `#ff8d28`） |
| `components/page-twitch-hot` | `twitch-hot` / `Twitch 热门` / `#9146ff` | `Twitch 热门` | `Twitch 直播热门` | `twitch:hot` | 已收敛（`title` 对齐 `Twitch 直播热门`） |
| `components/page-twitch-category` | `twitch-category` / `Twitch 分区` / `#9146ff` | `Twitch 分区` | `Twitch 直播分区` | `twitch:categories` | 已收敛 |
| `components/page-youtube-hot` | `youtube-hot` / `YouTube 热门` / `#ff0000` | `YouTube 热门` | `YouTube 直播热门` | `youtube:live-hot` | 已收敛 |
| `components/page-youtube-category` | `youtube-category` / `YouTube 分区` / `#ff0000` | `YouTube 分区` | `YouTube 直播分区` | `youtube:live-categories` | 已收敛 |

---

## 2. Design Tokens（设计变量与视觉基线）

所有跟随宿主主题的页面必须以 `web/ui/src/styles/theme.css` 为唯一 Token 来源，禁止在子页面硬编码中性背景/边框十六进制色值。

### 2.1 色彩与圆角变量表（`web/ui/src/styles/theme.css:8-121`）

| CSS 变量 | `:root`（Light，`:11-45`） | `.dark`（Dark，`:49-82`） | `@theme inline` 映射与用途 |
|---|---|---|---|
| `color-scheme` | `light` | `dark` | 控制原生表单控件与滚动条系统配色 |
| `--radius` | `0.625rem` (`10px`) | 继承 | 衍生 `--radius-sm` (`6px`)、`--radius-md` (`8px`)、`--radius-lg` (`10px`)、`--radius-xl` (`14px`)（`:86-89`） |
| `--background` | `oklch(1 0 0)` (`#ffffff`) | `oklch(0.145 0 0)` (`#0a0a0a`) | 页面画布底色，与 `state.go:24-27` 预绘制底色一致 |
| `--foreground` | `oklch(0.145 0 0)` | `oklch(0.985 0 0)` | 主文本色 |
| `--card` / `--card-foreground` | `oklch(1 0 0)` / `oklch(0.145 0 0)` | `oklch(0.205 0 0)` / `oklch(0.985 0 0)` | 卡片表面基准色（Broadcast Studio 卡片叠用 `bg-card/90`） |
| `--popover` / `--popover-foreground` | `oklch(1 0 0)` / `oklch(0.145 0 0)` | `oklch(0.205 0 0)` / `oklch(0.985 0 0)` | 弹窗、下拉菜单底色 |
| `--primary` / `--primary-foreground` | `oklch(0.205 0 0)` / `oklch(0.985 0 0)` | `oklch(0.922 0 0)` / `oklch(0.205 0 0)` | 主行动色、eyebrow 与默认强调色 |
| `--secondary` / `--secondary-foreground` | `oklch(0.97 0 0)` / `oklch(0.205 0 0)` | `oklch(0.269 0 0)` / `oklch(0.985 0 0)` | 次级按钮、计数胶囊（`bg-secondary`） |
| `--muted` / `--muted-foreground` | `oklch(0.97 0 0)` / `oklch(0.556 0 0)` | `oklch(0.269 0 0)` / `oklch(0.708 0 0)` | 弱化填充与辅助说明文字 |
| `--accent` / `--accent-foreground` | `oklch(0.97 0 0)` / `oklch(0.205 0 0)` | `oklch(0.269 0 0)` / `oklch(0.985 0 0)` | 悬浮态与媒体占位底色 |
| `--destructive` | `oklch(0.577 0.245 27.325)` | `oklch(0.704 0.191 22.216)` | 破坏性操作与 `ErrorBanner` 错误提示 |
| `--border` / `--input` / `--ring` | `oklch(0.922 0 0)` / `oklch(0.922 0 0)` / `oklch(0.708 0 0)` | `oklch(1 0 0 / 10%)` / `oklch(1 0 0 / 15%)` / `oklch(0.556 0 0)` | 边框、输入框边框与焦点环 |
| `--chart-1..5` | 暖橙/青绿/蓝灰/明黄/琥珀（`:31-35`） | 蓝紫/翠绿/琥珀/品红/玫红（`:68-72`） | 图表与统计语义色 |
| `--sidebar*` | `0.985` 底 / `0.922` 边（`:36-43`） | `0.205` 底 / `10%` 白边（`:73-80`） | 宿主 chrome 与侧边栏容器 |
| `--scrollbar-thumb` / `--scrollbar-track` | `oklch(0.58 0 0)` / `transparent` | `oklch(0.56 0 0)` / `transparent` | 滚动条滑块与轨道（`:44-45,81-82`） |

### 2.2 排版层级与数字对齐规范

以 `PageShell.tsx`、`MediaCard.tsx`、`LiveCard.tsx`、`CategoryCard.tsx` 为准：

| 语义层级 | Tailwind 类名规范 | 源码依据 | 使用说明 |
|---|---|---|---|
| Eyebrow（眉标） | `text-[11px] font-semibold tracking-wider text-primary uppercase` | `PageShell.tsx:105,150` | 英文短标识（如 `Live Discovery`、`Categories`），配合 `PageHeader`/`SectionHeader` |
| H1（页面主标题） | `truncate text-2xl font-bold tracking-tight` | `PageShell.tsx:110` | 每页仅允许 1 个 `<h1>`；禁止在弹窗内使用 `<h1>` |
| H2（分区标题） | `text-base font-semibold tracking-tight` | `PageShell.tsx:160` | 用于 `SectionHeader` 分区标题 |
| H3 / 卡片标题 | `text-sm font-semibold`（紧凑列表配 `leading-snug`） | `LiveCard.tsx:66`, `CategoryCard.tsx:52` | 卡片主标题，长文本配合 `line-clamp-1` 或 `line-clamp-2` |
| 说明 / 元信息 | `text-xs leading-relaxed text-muted-foreground` | `PageShell.tsx:114,167` | 描述文字、作者与副信息；紧凑角标允许 `text-[10px]` / `text-[11px]` |
| 等宽数字 | `tabular-nums` | `PageShell.tsx:162,172`, `LiveCard.tsx:76-78`, `ProgressBar` | 所有计数、在线人数、耗时、进度百分比、视频时长必须加 `tabular-nums` |

### 2.3 间距、容器宽度与栅格断点

- **页面壳层（`PageShell.tsx:47-50`）**：
  - 宽度：`size="default"` 为 `max-w-5xl`（`1024px`），`size="narrow"` 为 `max-w-3xl`（`768px`）。全仓库 18 个跟随主题的页面（包含 `page-settings` `App.tsx:100` 与 `page-credentials` `App.tsx:151`）均使用 `size="default"`（`max-w-5xl`），以舒适容纳 `md:grid-cols-3` / `lg:grid-cols-3` 三列平台卡片网格；`size="narrow"`（`max-w-3xl`）保留给纯单列窄表单页面；
  - 外边距与垂直节律：`px-6 py-6 sm:px-8 sm:py-7`，纵向区块间距 `gap-6`（直播页、`page-home`、`page-search`、`page-profile`、`page-credentials`、`page-settings` 可按需传入 `innerClassName="gap-7 pb-10"`，`LivePage.tsx:58`）；
  - 根滚动行为：普通页使用 `html, body, #root { min-height: 100%; }`，`PageShell` 自身通过 `ScrollArea className="h-dvh w-full"` 接管视口滚动。
- **页头底部分隔**：`border-b border-border/60 pb-5`（`PageShell.tsx:90`）。
- **网格与卡片间距**：
  - 2 列直播/信息卡：`grid gap-3 md:grid-cols-2`（`LiveList.tsx:101`，`CardGridSkeleton` `columns={2}` 已在 `LoadingProgress.tsx:74` 对齐为 `grid gap-3 md:grid-cols-2`）；
  - 3 列分区/媒体卡：`grid gap-4 sm:grid-cols-2 lg:grid-cols-3`（`CategoryGrid.tsx:15`，`CardGridSkeleton` `columns={3}` 已在 `LoadingProgress.tsx:75` 对齐为 `grid gap-4 sm:grid-cols-2 lg:grid-cols-3`）。

### 2.4 表面、圆角、阴影、点阵光晕与进度条

1. **Broadcast Studio 主卡片表面（`StudioCard.tsx:81-116`）**：
   - 基线类名：`group relative overflow-hidden rounded-2xl border border-border/80 bg-card/90 shadow-xs transition-all`（`StudioCard.tsx:103-104`，`LiveCard.tsx:45-50`、`CategoryCard.tsx:36-41` 均复用）；
   - 可点击卡片悬停与焦点环（`interactive`）：`hover:-translate-y-0.5 hover:border-border hover:shadow-md focus-within:border-primary focus-within:ring-2 focus-within:ring-ring/40`（`StudioCard.tsx:106`）；
   - 页头图标容器与 `BrandIconBox`：`size-12 shrink-0 items-center justify-center rounded-2xl border border-border/80 bg-card/90 shadow-xs backdrop-blur-xs`（`PageShell.tsx:98`、`StudioCard.tsx:19,70-74`）；
   - 次级内嵌按钮：`h-7` 或 `h-8` 配合 `rounded-xl`（`LiveCard.tsx:92`、`LiveList.tsx:118`）。
2. **`.studio-dot-grid` 与 `color-mix` 品牌光晕**：
   - 页面背景由 `StudioBackdrop`（`PageShell.tsx:7-25`）渲染顶部 `h-96` 的 `.studio-dot-grid`（`theme.css:187-194`，22px 间距点阵 + 顶部椭圆渐隐遮罩）、左侧 `color-mix(in oklab, accentColor 16%, transparent)` 光斑（无品牌色时回退 `--primary 10%`）与右侧 `bg-sky-500/8` 冷光斑；
   - 卡片右上角品牌光晕 `BrandGlow`（`StudioCard.tsx:22-44,112`）：`pointer-events-none absolute rounded-full blur-2xl transition-opacity duration-300` 配合 `sm`/`md`/`lg` 尺寸预设，背景为 `radial-gradient(circle, ${accentColor ?? "var(--primary)"}, transparent 70%)`；
   - 品牌图标盒染色 `BrandIconBox`（`StudioCard.tsx:46-79`、`PageShell.tsx:79-85`）：`backgroundColor: color-mix(in oklab, accentColor 14%, transparent)`、`borderColor: color-mix(in oklab, accentColor 30%, transparent)`、`color: accentColor`。
3. **`.ui-progress` 原生进度条（`theme.css:196-262`）**：
   - 高度 `0.375rem`（`6px`），全圆角 `9999px`，`container-type: inline-size`；
   - 通过 `--progress-bar-fill` 注入品牌强调色，轨道自动使用 `color-mix(in oklab, var(--primary) 14%, transparent)`；
   - `::-webkit-progress-value` 与 `::-moz-progress-bar` **必须分开声明**，且 `@media (prefers-reduced-motion: reduce)` 下只将周期放慢至 `10s`，**禁止使用 `animation: none`**（防止 Chromium 不定态进度条宽度塌陷为 0）。

### 2.5 视觉反模式禁令（全项目硬性约束）

1. **永远禁止使用《区块左侧突出色边缘》设计**：
   - 严禁在卡片、Tab、列表项、提示框或拖拽落点中使用单侧粗色条或突出左边框（例如 `border-l-2`、`border-l-4` 或单侧加宽 `BorderWidth(..., 2)` 等左侧竖条高亮）。
   - **替代方案**：状态强调、选中态与拖拽落点统一使用全周柔和表面提亮、等宽 `1px` 细边框、柔和投影或轻量小圆点/微光表达（参考 `tabs/tabbar.go` 与 `StudioCard`）。
2. **避免顶栏与主体的硬线条割裂**：
   - 顶部原生 Tab 栏与主体内容区之间不加生硬的底部分割线，优先通过接近 `--background` 的色阶过渡、Mica 材质透传与激活 Tab 的微弱浮起卡片自然衔接。

---

## 3. 亮暗主题与对比度规则

### 3.1 `window.hostState` 桥接与双属性同步契约

1. **首帧防白屏 / 防黑闪**：Go 宿主在创建 tab WebView 时通过 `tabs/manager.go:203-214` 设置 `BackgroundColor: m.theme.ContentBackground()`（暗 `#0a0a0a` / 亮 `#ffffff`，`state.go:24-27`），并同步注入 `PreloadScript`（`tabs/pagebridge.go:28-31`）：
   ```ts
   window.hostState = {
     initial: { theme: "dark" | "light" },
     onChanged: (cb) => { window.mygo.on("host.state", cb); },
   };
   ```
   注意：`onChanged` 返回 `void`（`web/sdk/src/index.ts:22`、`tabs/pagebridge.go:30` 未返回退订函数），因此共享 `initHostTheme()` / `mountThemedPage()`（`web/ui/src/patterns/hostTheme.ts:26-50`）采用模块级幂等订阅标志 `subscribed` 在挂载 React 前初始化一次，不可作为返回 cleanup 的 React `useEffect` 回调。
2. **HTML 与 DOM 同步**：所有跟随主题的 18 个页面在 `index.html` 预设 `<html lang="zh-CN" class="dark">` 与 `<meta name="color-scheme" content="dark light" />`，并在 `main.tsx` 调用 `mountThemedPage(<App />)`（内部先执行 `initHostTheme()`），同步切换：
   ```ts
   document.documentElement.classList.toggle("dark", theme === "dark");
   document.documentElement.dataset.theme = theme;
   ```
3. **Scrollbars 与高对比度**：
   - `theme.css:11,49` 将 `color-scheme` 绑定在 `:root` 与 `.dark`（而非 `prefers-color-scheme`），确保宿主主题与操作系统主题不一致时原生控件与滚动条仍正确跟随；
   - 普通页内滚动容器使用 `.ui-scrollbar`（`scrollbar-gutter: stable; overscroll-behavior: contain;`，`theme.css:142-147`）；深色媒体区域内可滚动条追加 `.ui-scrollbar-dark`（`:149-152`）；
   - `@media (prefers-contrast: more)`（`:154-164`）与 `@supports not (scrollbar-color: auto)` WebKit 8px 细圆角回退（`:166-185`）已在 `theme.css` 全局托管，子页面禁止重写全局滚动条样式。

### 3.2 品牌色在暗色模式下的对比度规则

- **问题根源**：`web/platform-icons/src/index.tsx:31` 中 `douyin` 的官方品牌主色为 `#161823`。在 `.dark` 背景（`oklch(0.145 0 0)` / `oklch(0.205 0 0)`）下直接将 `#161823` 用于光晕、`color-mix` 图标底色、进度条填充或选中态芯片边框时，视觉几近隐形。
- **已收敛实现（`web/platform-icons/src/index.tsx:79-130` 与 `web/ui/src/styles/theme.css:264-324`）**：
  1. `platformThemeColors(namespace, baseColor?)`（`index.tsx:95-112`）对 `douyin` 固定返回 `{ light: "#161823", dark: "#fe2c55" }`；
  2. 对任意动态/未知平台颜色计算相对亮度 `relativeLuminance(hex)`（`:79-93`）：
     - 亮度 `< 0.08`（过暗）时，暗色态回退为 `"var(--primary)"`（`:105-107`）；
     - 亮度 `> 0.82`（过亮）时，亮色态回退为 `"var(--primary)"`（`:108-110`）；
  3. `platformCssColor(namespace, baseColor?)`（`:114-117`）在双色不同时输出 `light-dark(${light}, ${dark})`，配合 `.platform-chip`（`theme.css:264-324`，以 `--chip-accent-light` / `--chip-accent-dark` 驱动 `light-dark(...)` 及 `.dark` / `forced-colors` 回退），实现纯 CSS 亮暗切换，无需自建 DOM 观察器重渲染。

### 3.3 主题例外边界（显式锁定深色舞台）

1. **`components/page-player-h5`**：始终锁定 `#000` 纯黑背景与白字控件（`styles.css:1-13`、`main.tsx:1-11`、`App.tsx:45-71`），**禁止**调用 `initHostTheme`/`mountThemedPage` 或接入 `theme.css`；
2. **`SocialMediaStage` & `SocialAudioBar`**（`web/ui/src/patterns/SocialMediaStage.tsx`、`SocialAudioBar.tsx`）：在亮暗两种主题下均固定使用 `bg-zinc-950` / `bg-zinc-900/95` 深色媒体舞台与 `.ui-scrollbar-dark`，以保证照片、实况与视频的视觉对比度不受亮色宿主背景干扰。

---

## 4. 共享层与构建集成规范

### 4.1 Tailwind v4 `source(none)` 与 `@source` 路径规范

`web/ui/src/styles/theme.css:3` 声明 `@import "tailwindcss" source(none);`（关闭全仓自动扫描以加速 dev 构建）。任何消费 `@demo/ui` 的子页面 CSS 头部**必须**直接以 `@import "@demo/ui/theme.css";` 开头（禁止再重复写 `@import "tailwindcss";`），并显式声明 `@source` 扫描自身目录与 `web/ui/src`：

- **两级 `src/renderer/` 入口**（12 个直播页与 `page-home` 当前路径）：
  ```css
  @import "@demo/ui/theme.css";
  @source "./";
  @source "../../../../web/ui/src";
  ```
- **三级 `src/renderer/src/` 入口**（`search`、`profile`、`subscriptions`、`credentials`、`settings`，写 `@source ".";` 或 `@source "./";` 均可）：
  ```css
  @import "@demo/ui/theme.css";
  @source ".";
  @source "../../../../../web/ui/src";
  ```
- **共享组件类名约束**（`AGENTS.md:82`、`web/page-vendor/CLAUDE.md:40-42`）：
  - `web/ui/src/patterns/*` 与 `web/ui/src/live/*` **禁止**使用运行时拼接的动态 Tailwind 类名，必须写完整静态字符串以便消费页面 `@source` 扫描命中；
  - `web/platform-icons` 被打包进 `vendor://` 后源码不被页面扫描，因此 `PlatformIcon`（`web/platform-icons/src/index.tsx:55-68`）仅可使用固定 `width`/`height` 与内联 `style`，不得依赖 Tailwind 类名。

### 4.2 `web/page-vendor`、`CSP` 锚点与媒体代理放行

1. **`vite.config.ts` 与 `scripts/pack.ts` 接入规范**：
   - `PAGE_VENDOR_EXTERNAL=1` 时，18 个主题页的 `vite.config.ts` 均通过 `SHARED_SPECIFIERS`（`web/page-vendor/scripts/import-map.ts:21-29`，含 `react`、`react/jsx-runtime`、`react-dom`、`react-dom/client`、`@demo/ui`、`@demo/ui/live`、`platform-icons`）或对应子集设为 `external`（`page-player-h5/vite.config.ts:20-25` 仅列 `react` 系 4 项），并挂载 `vendorImportMapPlugin`（调用 `injectIntoHtmlText`）；
   - `@demo/ui/live` 已由 `web/page-vendor/entries/demo-ui-live.ts` 与 `web/page-vendor/scripts/build.ts:83-93` 独立预构建，仅 external `react` 系与 `platform-icons`，12 个直播页全面复用 `@demo/ui/live`；`web/page-vendor/CLAUDE.md:25` 与 `docs/renderer-shared-layer.md:41` 已同步列入全部消费页（含 `home`）；
   - 12 个直播页 `scripts/pack.ts` 已清除从 `page-search` 复制带来的 `"search"` 硬编码文案。
2. **`index.html` CSP Meta 规范**：
   - 全部 19 个接入 `page-vendor` 的页面 HTML 均已包含 `<meta http-equiv="Content-Security-Policy" content="..." />` 且内含精确锚点 `script-src 'self' vendor:`（`import-map.ts:32,73-78`）；
   - **本机媒体代理放行**（`AGENTS.md:73`）：加载本机媒体代理 `/i/` 或 `/s/` 资源的页面（`search`、`profile`、`subscriptions`；`page-player-h5` 另设独立媒体 CSP）在 `img-src`（及音视频直出的 `media-src`）放行 `http://127.0.0.1:*`；12 个直播页与 `credentials`、`settings`、`home` 统一使用 `img-src 'self' data: https:`（若未来 `service-live` 接入 `MediaProxy` 再按需追加 `http://127.0.0.1:*`）。
3. **`biome.json` Lint 边界**：
   - `web/ui/src/patterns/`、`web/ui/src/live/`、`web/ui/src/styles/` 与所有 `components/page-*`（`page-player-h5/src/renderer/src/player/**` 除外）均通过 `bun run lint` 与 `bun run typecheck`，不放宽 `biome.json` 排除列表。

---

## 5. 通用布局模式与公共组件使用约定

> 以下所有符号均已为 **【已收敛基线】**，统一自 `@demo/ui`、`@demo/ui/live` 或 `platform-icons` 导入。

### 5.1 主题初始化与平台品牌原语

| 能力 | 现状标注 | 导入与源码位置 |
|---|---|---|
| 宿主主题挂载 `initHostTheme()` / `mountThemedPage()` | **【已收敛基线】** | `@demo/ui` / `@demo/ui/live`（`web/ui/src/patterns/hostTheme.ts:26-50`）；18 个跟随主题页在 `main.tsx` 入口直接调用 `mountThemedPage(<App />)` |
| 平台图标与名 `PlatformIcon` / `platformName` | **【已收敛基线】** | `platform-icons`（`web/platform-icons/src/index.tsx:42-73,132-136`） |
| 平台色暗色自适应 `platformThemeColors` / `platformCssColor` / `resolvePlatformColor` | **【已收敛基线】** | `platform-icons`（`web/platform-icons/src/index.tsx:79-130`）；`douyin` `#161823` → `#fe2c55`，且含相对亮度 `< 0.08` / `> 0.82` 回退 |

### 5.2 页面骨架与标题层级

1. **`PageShell`（【已收敛基线】`web/ui/src/patterns/PageShell.tsx:27-58`）**：
   - 所有 18 个跟随主题的业务页均作为根容器使用；
   - 当前全部 18 页（包含含 3 列平台网格的 `page-settings` `App.tsx:100` 与 `page-credentials` `App.tsx:151`）均使用 `size="default"`（`max-w-5xl`）；`size="narrow"`（`max-w-3xl`）仅保留给纯单列窄表单页面；
   - 传入 `accentColor` 时一律先经 `platformCssColor(...)` 等暗色对比度适配函数。
2. **`PageHeader`（【已收敛基线】`PageShell.tsx:60-125`）**：
   - 统一承担顶部 `icon`（`size-12 rounded-2xl`）、`eyebrow`、`<h1>` `title`、`description`、`badge` 与右侧 `actions`；
   - 标准工具页将状态胶囊与动作按钮收口在 `PageHeader.actions`（`subscriptions/App.tsx:231-273`、`credentials/App.tsx:157-170`、`settings/App.tsx:107-129`，其中 `settings/App.tsx:111` 保留内联 emerald 瞬时反馈胶囊用于 `aria-live` 操作回执）；
   - **架构例外**：`page-home`（`HomeTopRail` + `SpotlightHero`，`HeroBento.tsx:46-208`）与 `page-search`（顶部 `StatusPill` + Spotlight 搜索指挥区，`App.tsx:188-251`）采用居中探索工作台首屏结构，不强行替换为 `PageHeader`，仅统一其 `StatusPill` 与 `<h1>` 层级。
3. **`SectionHeader`（【已收敛基线】`PageShell.tsx:127-179`）**：
   - 页面内二级分区（包括 `search` 的 `ResultGroup.tsx:33-46` 与 pending 骨架头 `App.tsx:284-295`、`credentials` 的 `KeySection.tsx:48-52`、`settings` 各配置块）均已统一使用 `SectionHeader`。

### 5.3 卡片、光晕与状态标识

1. **`StudioCard` / `BrandGlow` / `BrandIconBox`（【已收敛基线】`web/ui/src/patterns/StudioCard.tsx:22-116`）**：
   - 统一 `rounded-2xl border border-border/80 bg-card/90 shadow-xs` 卡片壳（`interactive` 提供悬浮位移与 `focus-within` 环）、右上角径向品牌光晕 `BrandGlow` 及 `color-mix` 品牌图标盒 `BrandIconBox`（`sm`/`md`/`lg`/`xl`）；
   - 已在 `page-home`、`page-search`、`page-subscriptions`、`page-credentials`、`page-settings`、`LiveCard`、`CategoryCard` 统一复用。
2. **`StatusPill` 与 `StatusBadge`（【已收敛基线】`web/ui/src/patterns/StatusIndicator.tsx:18-114`）**：
   - `StatusPill`：统一顶部实时状态脉冲胶囊（`home` / `search` / `subscriptions` / `credentials`）；
   - `StatusBadge`：统一 `success` / `warning` / `neutral` / `live` / `offline` 语义徽标（已替换 `credentials`、`subscriptions`、`home`、`settings/GlobalSection.tsx:81` 手写徽标）。
3. **`LiveStatusBadge` & `MediaCover`（【已收敛基线】`web/ui/src/patterns/MediaCard.tsx:26-168`）**：
   - `LiveStatusBadge`：`overlay` 用于封面左上角，`badge` 用于卡片底栏/列表；
   - `MediaCover`：支持 `aspect="video" | "square" | "portrait"` 与 `topLeft`/`topRight` 插槽；`page-profile` 的 `MediaNoteCard`（`SocialSection.tsx:157-215`）已包装 `<MediaCover aspect="portrait" topLeft={...} topRight={...} />`，统一消除手写 `<img onError>` 逻辑。

### 5.4 导航、筛选与表单控件

1. **`Tabs` (`variant="line"`)（【已收敛基线】`web/ui/src/components/ui/tabs.tsx:25-74`）**：
   - `TabsList variant="line"` 与 `TabsTrigger` 已修复底线位置、主色指示条与 `flex-none` 宽度，`page-profile`（`App.tsx:185-189`）与 `page-subscriptions`（`App.tsx:310-343`）均零覆写直接消费。
2. **`PlatformFilterChips`（【已收敛基线】`web/ui/src/patterns/FilterControls.tsx:36-153` + `.platform-chip` in `theme.css:264-324`）**：
   - 已统一替换 `page-search`（`App.tsx:226-234`）与 `page-subscriptions`（`App.tsx:349-357`、`SubscribeDialog.tsx:231-241`）的平台筛选芯片。
3. **`SegmentedControl` / `FilterPillGroup`（【已收敛基线】`web/ui/src/patterns/FilterControls.tsx:155-253`）**：
   - 已分别收敛 `page-home` 地区分段切换（`PlatformStage.tsx:58-63`）与 `page-subscriptions` 胶囊筛选组（`EntityGrid.tsx:70-80`、`SocialFeedSection.tsx`）。
4. **`Input` / `InputGroup` / `Select` / `RadioTile` / `PresetRadioCard` / `Switch`（【已收敛基线】）**：
   - 表单控件一律使用 `@demo/ui` 原语，全 19 页零裸原生 `<input>` / `<select>`；
   - `RadioTile` 与 `PresetRadioCard`（`web/ui/src/patterns/RadioTile.tsx:14-113`）已收敛 `page-settings` 3 个分区的重复单选卡片；
   - 卡片内紧凑操作按钮统一 `h-7` / `h-8` + `rounded-xl`。

### 5.5 弹窗、反馈、加载与社媒详情

1. **`Dialog` & `AlertDialog`（【已收敛基线】`dialog.tsx:62`、`alert-dialog.tsx:61`）**：
   - 默认圆角边框即为 `rounded-2xl border border-border/80 bg-background`；
   - `page-subscriptions` `SubscribeDialog` 已迁至 `@demo/ui` `Dialog`（无双 `<h1>`）；`page-credentials` 退出登录确认已迁至 `AlertDialog`（`App.tsx:212-244`）。
2. **`ErrorBanner` & `EmptyState`（【已收敛基线】`web/ui/src/patterns/ErrorBanner.tsx:16-104`）**：
   - 所有接口/操作失败提示统一使用 `ErrorBanner`（`rounded-xl`、`role="alert"`、支持 `onRetry`）；
   - `EmptyState` 支持 `variant="default" | "compact"`，已覆盖 `search`、`subscriptions`、`profile`、`home`、`LiveList` 与 `CategoryPage`。
3. **`ProgressBar` / `CardGridSkeleton` / `Spinner`（【已收敛基线】`web/ui/src/patterns/LoadingProgress.tsx:7-89`、`spinner.tsx:4-15`）**：
   - `CardGridSkeleton` 2 列对齐 `md:grid-cols-2`、3 列对齐 `gap-4 sm:grid-cols-2 lg:grid-cols-3`；
   - 全业务层与共享组合层行内加载统一使用 `Spinner`，禁止直接导入 `Loader2`。
4. **`UserAvatar`、`SocialDetailDialog` & `formatRelativeTime`（【已收敛基线】）**：
   - `UserAvatar`（`web/ui/src/patterns/UserAvatar.tsx:23-79`）：统一 `referrerPolicy="no-referrer"`、`onError` 失效记录与首字渐变圆圈回退；
   - `formatRelativeTime`（`web/ui/src/patterns/format.ts:3-19`）：统一「刚刚 / 分钟前 / 小时前 / 昨天 / 天前 / 日期」格式；
   - `SocialDetailDialog`（`web/ui/src/patterns/SocialDetailDialog.tsx:70-242`）：统一详情拉取、键盘切图、媒体舞台与作者/外链/播放器入口，`page-profile` 与 `page-subscriptions` 共用。

---

## 6. 收敛方案 vs 不收敛边界依据

### 6.1 已收敛共享层资产汇总

| 收敛项 | 实际落地位置 | 已消除的重复/缺陷来源 |
|---|---|---|
| `.platform-chip` CSS | `web/ui/src/styles/theme.css:264-324` | `page-search` + `page-subscriptions` 各 50 行重复样式 |
| 双态平台色与相对亮度适配 | `web/platform-icons/src/index.tsx:79-130` | `search` 局部映射、`subscriptions` DOM 主题观察器、`home`/`profile`/`settings`/`credentials`/`live` 暗色对比度缺失 |
| `initHostTheme()` / `mountThemedPage()` | `web/ui/src/patterns/hostTheme.ts:26-50`（`@demo/ui` & `@demo/ui/live`） | 6 份 `main.tsx` + 12 份 `mount.tsx`（共 18 处复制） |
| `StudioCard` / `BrandGlow` / `BrandIconBox` | `web/ui/src/patterns/StudioCard.tsx:22-116` | `home`、`search`、`credentials`、`LiveCard`、`CategoryCard` 手写光晕与图标盒 |
| `StatusPill` / `StatusBadge` | `web/ui/src/patterns/StatusIndicator.tsx:18-114` | `home`、`search`、`subscriptions`、`credentials`、`settings` 手写脉冲胶囊与语义徽标 |
| `PlatformFilterChips` / `SegmentedControl` / `FilterPillGroup` | `web/ui/src/patterns/FilterControls.tsx:36-253` | `search` + `subscriptions`（3 份平台芯片）、`home` `REGION_TABS`、`subscriptions` 筛选胶囊 |
| `Tabs variant="line"` 与 `Dialog` / `AlertDialog` 默认圆角 | `web/ui/src/components/ui/{tabs,dialog,alert-dialog}.tsx` | `page-profile` 长串内联覆写、`page-subscriptions` `SectionNav` + `.section-tablist` + 原生 `<dialog>`、`page-credentials` 原生 confirm |
| `MediaCover` (`portrait` + `topLeft`)、`UserAvatar`、`EmptyState` (`compact`) | `web/ui/src/patterns/{MediaCard,UserAvatar,ErrorBanner}.tsx` | `profile` `MediaNoteCard` 手写封面、7 处手写头像、4 处手写虚线空态 |
| `RadioTile`、`PresetRadioCard`、`SocialDetailDialog`、`formatRelativeTime` | `web/ui/src/patterns/{RadioTile,SocialDetailDialog,format}.ts(x)` | `settings` 3 处 Radio 重复、`profile` 与 `subscriptions` 详情弹窗与时间格式化分叉 |
| `web/ui/src/live/` 8 项修复 + `@demo/ui/live` 预构建 | `web/ui/src/live/*` & `web/page-vendor/entries/demo-ui-live.ts` | `Loader2`→`Spinner`、`ErrorBanner` `onRetry`、骨架断点/间距对齐、`EmptyState`、返回分区按钮、退订清理、空封面回退、12 页 vendor 去重 |

### 6.2 保留在各页面内的专属实现（不纳入抽象与依据）

- **`page-subscriptions` 的 `.smosaic` 与 `MasonryWaterfall`**：`components/page-subscriptions/src/renderer/src/styles.css:15-68` 的 1–4 图自适应宫格（`data-count` / `data-orient`）与 `MasonryWaterfall.tsx` 属于订阅瀑布流专属排版算法，其余 18 页无同类需求，保留在 `page-subscriptions` 本地；`SocialCard.tsx:53` 亦因内嵌拉伸主热区与独立作者跳转按钮的 `has-[button.card-main-btn:focus-visible]` 布局保留本地壳（对齐 `rounded-2xl border-border/80 bg-card/90`）。
- **`page-home` Bento 排版栅格与 `SpotlightHero` / `HomeTopRail`**：首页特有的顶部快捷跳转胶囊与 12 列非对称 Bento 展示结构（`HeroBento.tsx:46-208`）属于入口工作台专属信息架构，M3 已收敛其卡片表面、光晕、状态胶囊、分段控件与平台色，保留 `HomeTopRail` + `SpotlightHero` 结构与两级 `src/renderer/` 目录组织。
- **`page-search` 聚合检索并发进度与 `IdleDiscovery`**：跨源流式搜索状态机与空闲发现布局（`App.tsx:188-251,312-403`）保留在 `page-search`，仅统一使用共享卡片、芯片、错误横幅、空态与分组头。
- **`page-credentials` & `page-settings` 使用 `PageShell` 默认 `max-w-5xl`**：两页均包含 3 列平台网格（`page-credentials/App.tsx:188`、`page-settings/ComponentsSection.tsx:74`），刻意保留 `size="default"`（`max-w-5xl`）而不采用 `size="narrow"`（`max-w-3xl`）；`KeySection.tsx:44-113` 保留密码表单卡壳（对齐 `SectionHeader`、`ErrorBanner`、`StatusBadge`、`rounded-xl`），`page-settings/App.tsx:111` 保留内联 `aria-live` 操作反馈胶囊。
- **`page-profile` 专属创作者卡片与 `MediaNoteCard`**：`ProfileHero`、`LiveRoomCard`（`App.tsx:221-398`）、`MediaNoteCard`（包装 `MediaCover`，`SocialSection.tsx:157-215`）与 `FeedPostCard`（`:217-326`）属于创作者主页专属布局，均已对齐 `rounded-2xl border-border/80 bg-card/90`、暗色品牌色、`UserAvatar` 与 `formatRelativeTime`，不强制抽象成通用模板。

### 6.3 明确排除收敛的系统边界（禁止改动）

| 排除对象 | 证据位置 | 排除依据 |
|---|---|---|
| **`web/chrome`** | `web/chrome/index.html:1-31`, `web/chrome/src/styles.css:10-39`, `web/chrome/src/main.tsx:12,18,21,135-174` | 宿主 44px 窗口标题栏与多 tab 拖拽条，按子路径导入 `@demo/ui/components/ui/button` 并使用 `hostApi()` 与 `--mygo-titlebar-inset-right`，仅维持 `theme.css` token 与 `.dark` 同步，不属于 `components/page-*` |
| **`components/page-player-h5`**（及 `components/page-player-h5/src/renderer/src/player/`） | `components/page-player-h5/vite.config.ts:20-25`, `src/renderer/src/styles.css:1-13`, `src/renderer/src/main.tsx:1-11`, `src/renderer/src/player/PlayerControls.tsx:4-18`, `biome.json:15` | 严格遵循 B 站网页端 35px 方角（`⚠️ 本组件不自带圆角`）黑底 `#000` 播放舞台、`#00AEEC` 进度条与独立媒体 CSP/Stats HUD 契约；不跟随亮色主题、不引入 `theme.css` 或 `PageShell` |
| **`SocialMediaStage` & `SocialAudioBar`** | `web/ui/src/patterns/SocialMediaStage.tsx`, `SocialAudioBar.tsx` | 社媒详情弹窗左栏固定 `bg-zinc-950` / `bg-zinc-900/95` 深色媒体画布与 `.ui-scrollbar-dark`，用于保证图文/视频观感独立于页面亮暗主题 |
| **`old/`** | `AGENTS.md:3` | 旧 Electron 时代归档代码，不参与构建、lint 与运行时，严禁修改或恢复 |

---

## 7. 终态逐页审查核验清单（M5 Executable Verification Checklist）

以下清单供 M5 独立审查员与终态门禁逐条核验；全部条目已对应 M2–M4 收敛落地点与可观测断言。

### 7.1 共享层核验清单（`web/ui`、`web/platform-icons`、`web/page-vendor`）

- [x] `web/ui/src/styles/theme.css`：保留 `@import "tailwindcss" source(none);`（`:3`）、`:root`/`.dark`/`@theme inline`/`.ui-scrollbar`/`.studio-dot-grid`/`.ui-progress`，完整收口 `.platform-chip`（`:264-324`）。
- [x] `web/platform-icons/src/index.tsx`：导出 `relativeLuminance`、`platformThemeColors`、`platformCssColor`、`resolvePlatformColor`（`:79-130`）；`douyin` 双态 `{ light: "#161823", dark: "#fe2c55" }` 且含 `< 0.08` / `> 0.82` 回退；`PlatformIcon` 纯内联样式无 Tailwind 类名。
- [x] `web/ui/src/patterns/hostTheme.ts`（`:26-50`）：导出 `initHostTheme` 与 `mountThemedPage`，同步切换 `.dark` class 与 `dataset.theme` 并幂等订阅 `window.hostState.onChanged`。
- [x] `web/ui/src/components/ui/{tabs,dialog,alert-dialog}.tsx`：`TabsList variant="line"` + `TabsTrigger`（`tabs.tsx:25-74`）支持底边框、主色指示条与 `flex-none`；`DialogContent`（`dialog.tsx:62`）与 `AlertDialogContent`（`alert-dialog.tsx:61`）默认 `rounded-2xl border border-border/80 bg-background`。
- [x] `web/ui/src/patterns/`：全部静态 Tailwind 类名、无裸 `Loader2`，完整导出 `StudioCard`/`BrandGlow`/`BrandIconBox`、`StatusPill`/`StatusBadge`、`PlatformFilterChips`/`SegmentedControl`/`FilterPillGroup`、`UserAvatar`、`EmptyState`（含 `compact`）、`MediaCover`（含 `portrait` + `topLeft`）、`RadioTile`/`PresetRadioCard`、`SocialDetailDialog` 与 `formatRelativeTime`；`CardGridSkeleton` 对齐 `md:grid-cols-2` 与 `gap-4 sm:grid-cols-2 lg:grid-cols-3`（`LoadingProgress.tsx:72-75`）。
- [x] `web/ui/src/live/`：全量改用 `Spinner`、`platformCssColor`、`StudioCard`、`onRetry`、`EmptyState`、返回全部分区按钮、`onOpenCategory` 退订函数、`item.thumbnail || item.author?.avatar` 空串回退与 `LiveList.tsx:118` `rounded-xl`。
- [x] `web/page-vendor/`：`entries/demo-ui-live.ts`、`scripts/build.ts:83-93`（仅 external `react` 系与 `platform-icons`）、`scripts/import-map.ts:21-29`（7 项 `SHARED_SPECIFIERS`）、`entries/platform-icons.ts:3-12`、`web/page-vendor/CLAUDE.md:25` 与 `docs/renderer-shared-layer.md:41` 全量同步。

### 7.2 非直播 7 页逐页核验清单

- [x] **`components/page-home`**：`vite.config.ts` 接入 `page-vendor`，`index.html:6-9` 含 CSP（`script-src 'self' vendor:; img-src 'self' data: https:`），`styles.css:2-4` 使用 `@import "@demo/ui/theme.css";` + `@source "../../../../web/ui/src";`，`main.tsx` 调用 `mountThemedPage`，页面使用 `StudioCard`/`BrandIconBox`/`StatusPill`/`StatusBadge`/`SegmentedControl`/`EmptyState`/`platformCssColor`，保留 `HomeTopRail` + `SpotlightHero`。
- [x] **`components/page-search`**：`PlatformChips.tsx` 与 `pageLabels.ts` 已删除，`platforms.ts:1` 无多余 `platformColor`，`styles.css` 为 13 行，`main.tsx` 调用 `mountThemedPage`，使用 `PlatformFilterChips`/`StatusPill`/`SectionHeader`/`BrandIconBox`/`ErrorBanner`/`EmptyState(compact)`/`StudioCard`/`platformCssColor` 与 `rounded-xl` 按钮。
- [x] **`components/page-profile`**：本地 `SocialDetailDialog.tsx` 已删除，`platforms.ts:1` 无多余 `platformColor`，`main.tsx` 调用 `mountThemedPage`，`App.tsx:157` 用 `platformCssColor`、`:185-189` 零覆写使用 `Tabs variant="line"`，`SocialSection.tsx` 复用 `MediaCover(portrait+topLeft)`/`UserAvatar`/`Spinner`/`formatRelativeTime`/共享 `SocialDetailDialog`。
- [x] **`components/page-subscriptions`**：本地 `SocialDetailModal.tsx` 已删除，`styles.css` 精简为 68 行（`:15-68` 保留 `.smosaic`），`main.tsx` 调用 `mountThemedPage`，`App.tsx` 无 DOM 主题观察器、`PageHeader.actions` 收口 `StatusPill` 与操作按钮、使用 `Tabs variant="line"`/`PlatformFilterChips`/`Input`，子组件使用 `FilterPillGroup`/`EmptyState(compact)`/`UserAvatar`/`StatusBadge`/`Spinner`/`platformCssColor`/共享 `SocialDetailDialog`，`SubscribeDialog.tsx` 使用 `Dialog`（`:73` `bg-background`、`:106` `.ui-scrollbar`）/`Input`/`Select`（无双 `<h1>`）。
- [x] **`components/page-credentials`**：`main.tsx` 调用 `mountThemedPage`，`App.tsx` 保留 `max-w-5xl` 适配 3 列网格、将 `StatusPill` 合入 `PageHeader.actions`、用 `AlertDialog` 替换原生 confirm、使用 `StudioCard`/`BrandIconBox`/`StatusBadge`/`Spinner`/`platformCssColor`；`KeySection` 用 `SectionHeader`/`ErrorBanner`/`StatusBadge`/`rounded-xl`；`LoginDialog` 用 `rounded-2xl border-border/80`、`Spinner` 与 `rounded-xl` 按钮。
- [x] **`components/page-settings`**：`main.tsx` 调用 `mountThemedPage`，`App.tsx:100` 保留 `max-w-5xl` 适配 3 列网格，复用 `RadioTile`/`PresetRadioCard`/`StatusBadge`/`StudioCard`/`BrandIconBox`/`platformCssColor`。
- [x] **`components/page-player-h5`（边界核验项）**：`vite.config.ts:20-25` 已移除未使用的 `"@demo/ui"`；未引入 `theme.css`/`initHostTheme`/`PageShell`；`styles.css:1-13` 保留 `#000`；`player/` 与 `biome.json:15` 完整保留。

### 7.3 直播 12 页逐页核验清单

全部 12 页均满足：`vite.config.ts` 接入 `SHARED_SPECIFIERS` + `vendorImportMapPlugin`、`index.html` 含 `script-src 'self' vendor:` CSP、`scripts/pack.ts` 无 `"search"` 残留、`mount.tsx` 已删除、`main.tsx` 调用 `mountThemedPage`、`styles.css` 使用 `@import "@demo/ui/theme.css";` + `@source "../../../../web/ui/src";`、`package.json` 含 `"@tailwindcss/vite": "^4.3.3"`：
- [x] `components/page-bili-hot`（`color: "#00A1D6"`、`<title>` `B站热门`、`title` `B站直播热门`）
- [x] `components/page-bili-category`（`color: "#00A1D6"`、`<title>` `B站分区`、`title` `B站直播分区`）
- [x] `components/page-douyu-hot`（`color: "#ff5e23"`、`<title>` `斗鱼热门`、`title` `斗鱼直播热门`）
- [x] `components/page-douyu-category`（`color: "#ff5e23"`、`<title>` `斗鱼分区`、`title` `斗鱼直播分区`）
- [x] `components/page-douyin-hot`（`color: "#161823"`、`<title>` `抖音热门`、`title` `抖音直播热门`，运行时暗色适配 `#fe2c55`）
- [x] `components/page-douyin-category`（`color: "#161823"`、`<title>` `抖音分区`、`title` `抖音直播分区`，运行时暗色适配 `#fe2c55`）
- [x] `components/page-huya-hot`（`color: "#ff8d28"`、`<title>` `虎牙热门`、`title` `虎牙直播热门`）
- [x] `components/page-huya-category`（`color: "#ff8d28"`、`<title>` `虎牙分区`、`title` `虎牙直播分区`）
- [x] `components/page-twitch-hot`（`color: "#9146ff"`、`<title>` `Twitch 热门`、`title` `Twitch 直播热门`）
- [x] `components/page-twitch-category`（`color: "#9146ff"`、`<title>` `Twitch 分区`、`title` `Twitch 直播分区`）
- [x] `components/page-youtube-hot`（`color: "#ff0000"`、`<title>` `YouTube 热门`、`title` `YouTube 直播热门`）
- [x] `components/page-youtube-category`（`color: "#ff0000"`、`<title>` `YouTube 分区`、`title` `YouTube 直播分区`）

### 7.4 M5 终态工程门禁与边界复核

- [x] **文档终态回校（AC1）**：`docs/ui-style-guide.md`、`docs/renderer-shared-layer.md`、`web/page-vendor/CLAUDE.md` 与 `AGENTS.md` 均已对齐终态代码，完整记录 19 页 M1 盘点不一致项、已收敛项与不收敛边界依据。
- [x] **边界未越界**：`web/chrome`、`old/`、`biome.json` 未被改动；`page-player-h5` `#000` 舞台与 `player/`、`SocialMediaStage` / `SocialAudioBar` `bg-zinc-950` 保持原样。
- [x] **全量工程门禁全部退出码 0**：
  - `bun run typecheck`
  - `bun run lint`
  - `bun run scripts/build.ts fe`
  - `go test -count=1 ./... -skip TestTidyHidesTargetWindow`
