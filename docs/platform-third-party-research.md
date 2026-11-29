# 各平台第三方实现调研

> 核对日期：2026-11-29。调研方式：阅读本项目 `components/platform-*` 源码，核对公开仓库当前源码、提交记录与归档状态，并对关键接口做少量匿名抽样请求。本文只记录结论、迁移优先级和可复用参考，不替代各平台的协议细节文档。
>
> 仓库状态以 GitHub API 的 `pushed_at`、`archived` 为准；只列仍在维护或虽然有本地适配价值但必须标注风险的仓库。许可证只作迁移参考，直接复制第三方代码前仍需单独确认。

## 结论速览

斗鱼直播取流已在工作树迁移到 `getH5PlayV1`，当前剩余重点是**接入登录 Cookie（可走纯 HTTP 扫码）与静默降档检测**；其次是**抖音旧签名/风控适配**和**Twitch Client-Integrity 兜底**。B站、虎牙、YouTube、Twitch 的主链路整体仍在现代实现范围内，属于“持续跟进”而不是“推倒重写”。

| 平台 | 本项目现状 | 第三方现状 | 判断 |
| --- | --- | --- | --- |
| 斗鱼 | 已新增 `getH5PlayV1` + Cookie 清洗，legacy 链路保留 fallback | 主流采用 V1 + 登录 Cookie；2026-09-21 起顶档需登录 | **已迁移，需接显式 Cookie** |
| B站 | WBI 签名、`getRoomPlayInfo`、DASH、直播/回放弹幕 | 主流仍是 WBI + `getRoomPlayInfo`；接口大全仓库已归档 | **保持，补测试** |
| 虎牙 | `profileRoom` + 多 CDN + HLS `ratio`，Tars 弹幕 | 主流仍是 `profileRoom`；新实现补了 `wup2`、新播放器 UA、antiCode 细节 | **保持，关注 UA/antiCode** |
| 抖音 | `enter` + ABOGUS + `reflow/info` + HTML 兜底；弹幕依赖 WebMSSDK | 仍以 `enter` / `reflow` 为主，签名和 `ttwid` 变化频繁 | **高风险，重测试** |
| Twitch | GraphQL persisted query + usher + 匿名 IRC | 主流仍相同；Client-Integrity token 可能被强制要求 | **中优先级补兜底** |
| YouTube | InnerTube 多客户端 + DASH + 直播栏目 | 仍以 InnerTube 多客户端/poToken 策略为主 | **版本跟进** |
| 小红书 | 浏览器 `CaptureNavigate` 页面搜索接口 | 公开实现仍是 `edith` + `x-s`/`x-t`/`x-s-common` 签名 | **保持浏览器路径** |
| 微博 | 浏览器 `m.weibo.cn/api/container/getIndex` | 公开实现仍以页面内接口为主，直接重放易被风控 | **保持浏览器路径** |
| 豆瓣 | 只有按 ID 刮削，无稳定搜索 API | RSSHub 等仍用 `m.douban.com/rexxar/api/v2` + Referer | **现状合理** |
| Bangumi | 官方 `api.bgm.tv/v0` | 官方 API，社区维护文档与 OpenAPI 文件 | **无需迁移** |
| TMDB | 官方 v3 API + v4 Token | 官方 API | **无需迁移** |
| Apple Podcasts | 官方 iTunes Search / RSS | 官方接口 | **无需迁移** |

## 平台明细

### 斗鱼

**本项目现状**

- 工作树已新增 V1 取流：`websec/getEncryption` → 纯 Go MD5 `auth` → `getH5PlayV1`，见 `components/platform-douyu/v1.go:1`；旧 `homeH5Enc` → JS `ub98484234` → `getH5Play` 保留为 fallback，见 `components/platform-douyu/client.go:240`。
- V1 会读取 `sc.Creds` 中的 `douyu`，清洗 `LTP0`、隔离 `dy_auth` 与 `acf_*`、复用 `dy_did` / `acf_did`，见 `components/platform-douyu/v1.go:122`、`components/platform-douyu/v1.go:312`。
- 播放入口仍未把播放请求的显式 `cookie` 传进来，见 `components/platform-douyu/playback.go:46`；当前也没有斗鱼的 `login.Flow`，因此用户无法从产品内产生这枚 Cookie，V1 只能读到外部预置的 `credentials.json` `douyu` 值。
- 直播弹幕走 `wss://danmuproxy.douyu.com:8506`，见 `components/platform-douyu/danmaku.go:22`。
- 回放取流复用了同一套签名链，见 `components/platform-douyu/replay.go:167`、`components/platform-douyu/replay.go:171`，因此不能直接删除 JS 签名模块。

**最新第三方做法**

- Streamlink 2026-06-20 重写斗鱼插件，2026-08-30 仍在修时间戳：`getEncryption` → 纯 MD5 `auth` → `getH5PlayV1`，不执行 JS。https://github.com/streamlink/streamlink/blob/master/src/streamlink/plugins/douyu.py
- DTV（Go，2026-11-26 活跃）已实现随机 DID、5 分钟签名缓存、多 CDN、登录 Cookie 和 `getH5PlayV1`，与本项目最接近。https://github.com/chen-zeong/DTV/blob/main/internal/platforms/douyu/stream_url.go
- biliup（MIT）2026-10-07 明确写入“自 2026-09-21 起，斗鱼高码率档位只对登录会话开放”，并实现了 `douyu_cookie`、`dy_did`/`acf_did` 对齐、Web Cookie 白名单、V1 → App API → 未知画质回退，见 `e80a286`、`b73c227`、PR `#1811`。https://github.com/biliup/biliup/blob/master/crates/biliup/src/downloader/live/douyu.rs
- biliup PR `#1811`（2026-10-18 合并）进一步加入斗鱼 Web 登录、Cookie 校验和本机登录票据续期；说明生产实现不能只让用户贴一次静态 Cookie。https://github.com/biliup/biliup/pull/1811
- biliLive-tools（2026-09-21）在 changelog 写明“斗鱼 web 接口已经无法获取最高画质，录制流过期时间为五分钟，需要添加 cookie”，并只把 Cookie 用在取流接口；其 issue `#566` 后续确认 3.22.1 支持手填 Cookie、3.22.2 支持扫码登录并自动续期。https://github.com/renmu123/biliLive-tools/releases/tag/3.22.1 、https://github.com/renmu123/biliLive-tools/issues/566
- biliLive-tools 3.22.2 的斗鱼扫码登录是**纯 HTTP 协议，不内嵌浏览器**：`passport.douyu.com/scan/generateCode` 生成二维码 → 轮询 `passport.douyu.com/japi/scan/auth` → 扫码确认后带 passport Cookie 请求 `www.douyu.com/api/passport/login` 换主站 Cookie。它分别保存 passport（含 `LTP0`，只用于续期）和 main（含 `acf_auth`/`acf_uid`，用于取流）两份 Cookie，并用 `www.douyu.com/member/cp/getFansBadgeList` 校验有效性。https://github.com/renmu123/biliLive-tools/blob/master/packages/shared/src/recorder/douyu.ts 、https://github.com/renmu123/biliLive-tools/pull/565
- biliLive-tools 的“4 天”是**续期触发阈值，不是 Cookie 硬过期时间**：应用每天检查一次 `updatedAt`，严格超过 4 天才调用 `passport.douyu.com/lapi/passport/iframe/safeAuth`；成功后只合并主站 Cookie 并更新 `updatedAt`，`createdAt` 不变。应用没运行就不会后台续期，下次启动才补检查。
- 续期失败的处理是**保留原账号和旧 Cookie，仅记 warning，下一次每日检查重试**：网络错误、响应无 `Set-Cookie`、返回 `error != 0` 或 `acf_uid` 不一致都不会覆盖已存数据。若主站 Cookie 已失效但 `LTP0` 仍有效，`safeAuth` 可能救回；两者都失效才必须重新扫码。其过期提醒按 `createdAt + 60 天` 估算，而 PR 描述写的是 90 天，文档只应记录“约两个月/以实际返回为准”，不要写成精确协议。
- PureLive 2026-10-24 的登录故障定位到 `enc_time` 旧上限 16 太小，已放宽到 4096；说明 V1 签名轮数不能写死。https://github.com/wzgrx/PureLive/issues/15
- PureLive 仍使用 8506 WebSocket 弹幕，并有两套弹幕 fixture；AGPL-3.0，只建议作协议参考。https://github.com/wzgrx/PureLive/blob/master/packages/live_core/lib/src/sites/douyu/douyu_api.dart

**核对结果**

- **登录限制成立，但不是“匿名完全无流”**：2026-11-29 匿名实测 `9999`、`5720533`、`1126960`，三个房间都仍能取到 `_4000.flv`（蓝光 4M，`rate=4`）；请求 `rate=0`（原画 1080P60 / 2K60）或 `rate=8`（蓝光 8M）均被服务端静默改成 `rate=4`。匿名顶档被封在蓝光 4M。
- 同一批响应里 `multirates` 仍列出原画和蓝光 8M，并带 `highBit: 1`；因此不能只看档位列表判断可播，必须核对响应 `data.rate` 与直链后缀。服务端降档是静默的，不返回 `error`。
- 三房间实测还显示：`rate=3` → `超清 _2000`，`rate=2` → `高清 _900`；`expire=300` 出现在 `_4000` 直链上，`_2000`/`_900` 为 `expire=0`。这与社区“未登录 5 分钟断流”的报告一致，但本次未做 5 分钟以上连通性测试。
- 2026-11-29 匿名实测：`betard/9999`、`homeH5Enc`、`getEncryption` 均返回 200；`getH5PlayV1` 签名后返回 `error=0`、5 档清晰度和 3 条 CDN。
- `getH5PlayV1` 用 `ver=Douyu_new` 或 `219032101`、`iar=0` 或 `1` 都能成功，不应把某个旧参数值写死为唯一解。
- 旧 `getH5Play` 用新 V1 的签名体请求会 403，但这只说明两套签名不能混用，不能证明旧链路已经不可用。
- 登录后恢复顶档未在本项目实测（没有可用账号 Cookie）；biliup issue `#1783` 有用户反馈“补 `acf_auth` 即可”，biliup 维护者则同时说明 Web 与 App 路径都受登录/短时 token 约束。因此登录是当前最可信的解法，但不能保证仅靠一个 `acf_auth` 就覆盖所有账号，也不能忽略 Cookie 6 天左右过期与 5 分钟播放 token 的区别。
- 8506 弹幕从当前网络仍能完成 WebSocket 升级；DTV 注释说其已失效，可能是地区/网络差异，不能据此直接替换。

**建议动作**

1. 把播放请求的显式 `cookie` 接到 V1：`ResolveLivePlay` 目前忽略 `info.Cookie()`，应先让 `platform-douyu` 暴露登录凭据，再按 `显式 cookie > credentials.douyu > 匿名` 解析；产品内登录建议参照 biliLive-tools 用 `login.Flow.HTTPStart` / `HTTPPoll` 实现纯 HTTP 扫码，避免内嵌浏览器，并补 `safeAuth` 续期。
2. 时间戳优先取响应 `Date` 头；签名描述符按 `did` 缓存 5 分钟并检查 `expire_at` / `enc_time`。
3. 档位按服务端 `multirates` 顺序展示，不按 `rate` 数值排序；`scdn` 线路继续排后。
4. 登录后复用 `dy_did` / `acf_did`；Web 取流优先只白名单 `acf_*` + `dy_did`（biliup 当前做法），不要把浏览器全量 Cookie、`LTP0` 或 `dy_auth`/`acf_*` 混发，否则可能直接 403。
5. 对 `data.rate != 请求 rate` 做显式降档检测；当前 `collectV1Streams` 会把原画档位标成“原画”却附上 `_4000` 直链，UI 会误报画质。至少给出“登录后才能观看原画”的提示，或把该档标记为实际返回档位。
6. 弹幕暂时保留 8506；遇到地区性不可用时再评估 8601/8602 TCP 回退，不要与取流迁移一起重写。
7. 回放先保留现有签名链，验证 V1 签名能否覆盖 `getStreamUrlWeb` 后再统一。

### B站

**本项目现状**

- 直播走 `getRoomPlayInfo`，见 `components/platform-bili/live_play.go:17`；会请求多档并读取服务端实际 `current_qn`，见 `components/platform-bili/live_play.go:1`。
- 视频走 `playurl` 的 DASH 优先、durl 回退，见 `components/platform-bili/playurl.go:1`。
- WBI 与直播签名都在 `components/platform-bili/wbi.go:1`、`components/platform-bili/wbi.go:90`。
- 直播弹幕使用 `getDanmuInfo` 取 host/token 后连接 WebSocket，见 `components/platform-bili/danmaku_live.go:182`。

**最新第三方做法**

- `SocialSisterYi/bilibili-API-collect` 已于 2026-01-28 标记 `deprecated` 并归档，**不要再作为“当前协议”的首选出处**。
- `Nemo2011/bilibili-api` 已于 2026-07-06 后归档，同样不能作为新实现的首选。
- `xiaoyaocz/dart_simple_live`（GPL-3.0，2026-08 仍更新）使用 WBI + `getRoomPlayInfo`，本项目直播实现明确参考了它。
- `biliup`（MIT，2026-11 活跃）使用 WBI + `getRoomPlayInfo`，并在直播层解析 master m3u8，按 `BILI-QN`、CDN 去重。
- `renmu123/biliLive-tools` / `StreamGet`（GPL-3.0，2026-11 活跃）同时保留 `playUrl` 与 `getRoomPlayInfo`，可作为参数与响应形态参考。
- Streamlink 与 yt-dlp 都仍在 2026 年修 B站解析，但主要覆盖网页视频和直播基础路径。

**建议动作**

- 主链路不需要重写；补一组真实响应 fixture，覆盖 WBI 失败、访客降档、`accept_qn` 与 `current_qn` 不一致、DASH 无音轨等边界。
- 文档和注释里不要再引用已归档的 API 大全；改为引用仍活跃的 `dart_simple_live`、`biliup`、`yt-dlp`。
- HEVC/HDR 的取舍保持现状（当前明确只取 avc）；若后续要支持，先确认播放器与 DASH 清单能力。

### 虎牙

**本项目现状**

- 主数据源是 `mp.huya.com/cache.php?...profileRoom`，见 `components/platform-huya/client.go:17`。
- 播放使用专用播放器 UA，见 `components/platform-huya/client.go:26`；HLS 通过 `ratio` 切档，见 `components/platform-huya/playback.go:167`。
- 弹幕从移动端房间页取 `lYyid` 等参数，再走 `wss://cdnws.api.huya.com` + Tars，见 `components/platform-huya/danmaku.go`。

**最新第三方做法**

- `dart_simple_live` 2026-01 合入 `huya wup2` 并同步新的虎牙 UA；仍保留 `profileRoom`、antiCode、`ratio` 这套结构。
- `biliup` 的虎牙实现同样走 `mp.huya.com`，但补了 `wup` 取 token、antiCode 重新构造、HLS/FLV 协议选择和多码率上限。
- Streamlink 的虎牙插件仍从页面解析 `gameStreamInfoList`，再自行计算 `wsSecret`，可作为 antiCode 的交叉验证。
- `bililive-go` 使用 `profileRoom` + `sFlvUrl`/`sStreamName`/`sFlvAntiCode`，适合看基础拼 URL 的 minimal 形态。

**建议动作**

- 保持 `profileRoom` 主路径，不必改成抓页面。
- 把播放器 UA 和 antiCode 处理做成显式常量/单测；虎牙这类 CDN 对 UA 很敏感，UA 过期时表现为 403 而不是接口报错。
- 如果现有 `multiLine.url` 开始出现 403，优先参考 biliup 的 antiCode 重建逻辑，而不是再加固定备用 UA。

### 抖音

**本项目现状**

- `enter` API 需要固定 QQBrowser UA、`ttwid`、随机 `msToken` 和 ABOGUS 签名，见 `components/platform-douyin/client.go:18`、`components/platform-douyin/client.go:36`。
- 2026-10 起 `enter` 不再稳定返回 `stream_url`，因此实现了 `reflow/info` 和直播页 HTML 兜底，见 `components/platform-douyin/stream_fallback.go:1`。
- 弹幕需要房间长号 + 主播真实 `id_str`，再执行 WebMSSDK `get_sign`，见 `components/platform-douyin/danmaku.go:1`。

**最新第三方做法**

- `biliup`（MIT，2026-11 活跃）同样采用 `enter` + `reflow/info`，并补了 `ttwid` 缓存、`a_bogus`、`odin_ttid`、`msToken`，还会拒绝带 `rtm_expr_tag=reflow_room_info` 的下播回放流。
- `renmu123/biliLive-tools` 的 `StreamGet` 和 `DouYinRecorder` 都以 `webcast/room/reflow/info` 为主，属于当前 TS 侧最直接可对照的实现。
- `ihmily/DouyinLiveRecorder` 仍是 MIT，但主分支最后一次业务提交在 2025-10，2026-04 只有 `uv` 支持；可以看历史兼容逻辑，不要把它当作最新协议唯一依据。
- `xiaoyaocz/dart_simple_live` 的抖音实现仍活跃到 2026 年，可作为 Dart 侧参数对照。

**风险**

- 抖音的变化不是“某次接口升级”，而是持续的风控与签名变化；固定 UA、固定 `ttwid`、随机 `msToken` 都有寿命。
- `enter` 只用来拿房间元信息、`reflow` 用来拿流，是目前更稳的分工；不要把 `enter` 的旧 `stream_url` 当作唯一来源。
- 弹幕的 `webmssdk.js` 如果被替换，当前代码需要重新取脚本并验证；这不是可以靠单元测试完全覆盖的部分。

**建议动作**

- 保持 `enter` → `reflow` → HTML 三级链，但把每级失败原因、命中级、响应时间打点，便于区分“房间没开播”和“签名失效”。
- 为 `ttwid` / `msToken` / `a_bogus` 增加过期与重试语义：签名失效可以重试一次，但不要在高频循环里反复换设备号。
- 定期用 `biliup` 与 `StreamGet` 的抖音实现做交叉核对，重点关注 `reflow` 参数和 `stream_url` 结构。

### Twitch

**本项目现状**

- GraphQL 使用网页 Client-ID；游标翻页使用移动端 Client-ID，见 `components/platform-twitch/client.go:18`。
- 播放走 `PlaybackAccessToken` persisted query + usher，见 `components/platform-twitch/playback.go:20`。
- 弹幕是匿名 IRC `justinfan`，见 `components/platform-twitch/live_danmaku.go:16`。

**最新第三方做法**

- Streamlink 2026-11-09 新增 `--twitch-auth-token`，2026-09-04 新增竖屏流支持；其文档明确说明 **Client-Integrity token** 在部分情况下是必需参数。
- Streamlink 在需要 CI token 时会启动 Chromium，通过 CDP 在 Twitch 页面里执行官方 JS，再缓存 token；这不是可以简单用纯 HTTP 复刻的部分。
- yt-dlp 仍在 2026 年修 Twitch clips 和 playlist，说明 Twitch 的页面结构与小接口仍会变。

**建议动作**

- 当前匿名直播/VOD 主路径先保持。
- 增加“播放 token 请求返回 401/403 或 GraphQL 提示需要完整性校验”的明确错误类型，避免玩家侧只看到空流。
- 如果实际遇到 CI token 强制要求，首选复用宿主现有 WebView/浏览器能力执行 Twitch 页面脚本；不要尝试用 Go 重写混淆 JS。
- 可选支持用户提供 OAuth token，但必须按敏感数据处理，不能进入日志或错误文案。

### YouTube

**本项目现状**

- InnerTube 客户端常量和四套 client（VISIONOS / ANDROID_VR / WEB / IOS）在 `components/platform-youtube/client.go:19`、`components/platform-youtube/player.go:1`。
- DASH 组装在 `components/platform-youtube/dash.go`；直播栏目走 InnerTube browse。

**最新第三方做法**

- yt-dlp 2025-2026 仍持续维护 YouTube InnerTube client 定义，并明确区分 poToken 策略（WEB/Android/iOS/VisionOS 各不相同）。
- Streamlink 2026-03 仍在 bump YouTube API clientVersion，说明客户端版本是持续变化的。
- biliup 的 YouTube 路径已改为调用 `yt-dlp`，而不是自己维护 InnerTube 解析；这是“把不稳定协议外包给专用工具”的典型选择。

**建议动作**

- 现有四客户端 fallback 是合理的，不要为了“统一”砍成一套 WEB client。
- 把各 client 的版本号集中到一处并加注释说明来源；升级时优先参考 yt-dlp 的 `INNERTUBE_CLIENTS`，不要只改一个版本号。
- 把 `playabilityStatus` 的失败原因分层记录（地区、登录、年龄、会员、poToken），避免全部变成“不可播”。

### 小红书

**本项目现状**

- 没有直接 HTTP 搜索，而是用载具 `CaptureNavigate` 捕获页面自己的搜索接口，见 `components/platform-xhs/browser.go:21`、`components/platform-xhs/browser.go:56`。
- 登录同样在浏览器路径里完成，见 `components/platform-xhs/login.go:18`。

**最新第三方做法**

- `ReaJason/xhs`（MIT，2025-07 最后推送）仍以 `edith.xiaohongshu.com` + `x-s` / `x-t` / `x-s-common` 签名为核心；主分支活跃度已下降。
- `cv-cat/Spider_XHS`（2026-10 仍更新，未声明宽松许可证）覆盖 PC 端签名与直播，可作为接口形态参考，不建议直接复制。
- `NanmiCoder/MediaCrawler`（2026-11 活跃，许可证非标准宽松）包含小红书、微博、抖音等爬虫，但更偏数据采集，不是播放/搜索 SDK。
- `biliLive-tools` / `StreamGet` 2026-03 新增小红书直播支持，说明直播流解析在 2026 年仍有实际需求。

**建议动作**

- 保持浏览器捕获路径；小红书页面签名与 `xsec_token` 变化频繁，纯 Go 重写签名收益低、维护成本高。
- 如果后续要支持直播，优先参考 `StreamGet` 的 `xhs` 实现，并单独建立 cookie/uid 过期处理。
- 不要依赖第三方付费 API 作为产品主路径，除非明确接受外部可用性与合规风险。

### 微博

**本项目现状**

- 搜索走载具加载 `m.weibo.cn/search`，捕获页面自己发出的 `/api/container/getIndex`，见 `components/platform-weibo/search.go:21`、`components/platform-weibo/search.go:55`。
- 代码注释已经指出：直接重放应用请求会被 `ok:-100` 风控。

**最新第三方做法**

- `RSSHub`（AGPL-3.0，2026-11 活跃）仍维护微博用户、关键词、热搜等路由；这是当前最稳定的“第三方公开实现”参考。
- `dataabc/weibo-crawler`（2026-11 活跃）和 `dataabc/weibo-search`（2026-06 活跃）仍以 `m.weibo.cn` 接口为主，适合看 cookie/分页/风控处理。
- `cv-cat/WeiboApis`（2026-11 活跃）是微博算法逆向，更新频繁但许可证与合规风险需单独评估。

**建议动作**

- 保持浏览器路径，不要改成直接 HTTP 重放。
- 如果要扩展微博搜索/用户主页，优先复用现有载具捕获模型，而不是引入新的签名模块。

### 豆瓣

**本项目现状**

- 只支持按 ID 刮削，搜索明确报“豆瓣没有稳定的搜索 API”，见 `components/platform-douban/provider.go:29`。
- 详情使用 `m.douban.com/rexxar/api/v2` + Referer，见 `components/platform-douban/provider.go:14`。

**最新第三方做法**

- RSSHub 2026-11 仍在用 `m.douban.com/rexxar/api/v2/movie/coming_soon` + Referer，与现有实现同源。
- `haigeek/douban-api-go` 与 `Kito-Yang/douban-api` 在 2026-04 仍有提交，但体量和维护度都不足以替代现状。
- 多个付费第三方 API 只是把同一套非官方接口包装成服务，不建议作为主依赖。

**建议动作**

- 维持“按 ID 刮削 + 无搜索”的产品决策。
- 如果确实需要搜索，先评估直连豆瓣网页搜索或使用明确的第三方服务；不要把“没有稳定 API”误写成“接口失效”。

### Bangumi / TMDB / Apple Podcasts

- Bangumi 使用官方 `api.bgm.tv/v0`，见 `components/platform-bangumi/provider.go:18`；社区维护的文档与 OpenAPI（`open-api/v0.yaml`，同步自 `bangumi/server`）在 https://github.com/bangumi/api ，无需第三方逆向。
- TMDB 使用官方 v3 API + v4 Read Access Token，见 `components/platform-tmdb/provider.go:20`，只需关注密钥管理与语言/缓存策略。
- Apple Podcasts 使用官方 iTunes Search/Lookup 与 RSS，见 `components/platform-apple/catalog.go:16`，没有明显第三方替代需求。

## 参考项目清单

| 仓库 | 语言 | 最近推送 | 许可证 | 适合参考的部分 |
| --- | --- | --- | --- | --- |
| https://github.com/streamlink/streamlink | Python | 2026-11-28 | BSD-2-Clause | 斗鱼、虎牙、Twitch、YouTube 的协议与参数 |
| https://github.com/yt-dlp/yt-dlp | Python | 2026-11-24 | Unlicense | YouTube InnerTube client、B站/Twitch 提取器 |
| https://github.com/biliup/biliup | Rust | 2026-11-27 | MIT | 斗鱼/虎牙/抖音/B站/YouTube 的工程化处理 |
| https://github.com/renmu123/biliLive-tools | TS | 2026-11-28 | GPL-3.0 | StreamGet 的斗鱼/抖音/小红书/B站参数 |
| https://github.com/chen-zeong/DTV | Go | 2026-11-26 | 未声明 | 斗鱼、虎牙、抖音的 Go 侧实现 |
| https://github.com/wzgrx/PureLive | Dart | 2026-11-26 | AGPL-3.0 | 斗鱼弹幕 fixture、斗鱼/虎牙协议细节 |
| https://github.com/xiaoyaocz/dart_simple_live | Dart | 2026-08-27 | GPL-3.0 | B站 WBI、虎牙 wup2、抖音参数 |
| https://github.com/ihmily/streamget | Python | 2026-11-01 | MIT | 斗鱼 getH5PlayV1、小红书直播 |
| https://github.com/ihmily/DouyinLiveRecorder | Python | 2026-04-01 | MIT | 抖音历史兼容逻辑（非最新协议唯一依据） |
| https://github.com/NanmiCoder/MediaCrawler | Python | 2026-11-26 | 非标准 | 小红书/微博/抖音数据采集形态 |
| https://github.com/cv-cat/Spider_XHS | Python | 2026-10-22 | 未声明 | 小红书 PC 端签名与直播（仅形态参考） |
| https://github.com/DIYgod/RSSHub | TS | 2026-11-29 | AGPL-3.0 | 豆瓣、微博公开路由 |
| https://github.com/bangumi/api | - | 2026-09-13 | - | Bangumi API 文档与 OpenAPI（社区维护） |

**不要作为首选参考**

- `SocialSisterYi/bilibili-API-collect`：已归档。
- `Nemo2011/bilibili-api`：已归档。
- `xiaoyaocz/AllLive`：2025-09 后无更新，只适合看旧实现。
- 各类“小红书/微博/豆瓣 API”付费仓库：多数是同一套非官方接口的转售包装，不能作为协议来源。

## 统一迁移顺序

1. **斗鱼**：V1 主体已在工作树，下一步接显式 Cookie / 登录凭据、补静默降档检测；先不动回放和 8506 弹幕。
2. **抖音**：不重写主路径，补签名失效分层、`ttwid`/`msToken` 生命周期和真实响应回归。
3. **Twitch**：补 Client-Integrity 错误识别与浏览器兜底设计，避免 token 变化变成静默失败。
4. **虎牙**：把 UA/antiCode 固化为可测试常量，出现 403 时优先按 biliup 的 antiCode 逻辑排查。
5. **YouTube**：集中客户端版本号，按 yt-dlp 的 `INNERTUBE_CLIENTS` 定期对齐。
6. **B站**：保持主链路，清理已归档参考来源，补访客降档/DASH 边界测试。
7. **小红书/微博**：继续浏览器捕获，不引入纯 HTTP 签名重写。
8. **豆瓣/Bangumi/TMDB/Apple**：不动。

## 判定原则

- “接口还能返回 200”不等于“实现没过时”：斗鱼旧签名目前仍可用，但复杂度、登录画质和多 CDN 能力都落后于新链路。
- “仓库有更新”不等于“协议已变”：很多提交只是 README、CI 或重构，必须看具体平台文件的提交。
- 优先参考**同一语言、同一年限、仍在维护**的实现；Go 侧优先 DTV，工程细节优先 biliup/StreamLink，UI 参数优先 dart_simple_live。
- 任何签名脚本、Cookie、`LTP0`、`ttwid`、CI token 都按敏感数据处理，不写日志、不落文档、不持久化到不必要的文件。
