/**
 * useMediaStream —— hls.js / mpegts.js / dash.js 生命周期 hook。
 *
 * 给 <video> 挂 m3u8(HLS)、http-flv(mpegts.js) 或 DASH 播放:
 *   - HLS:能原生播(Safari/iOS)→ video.src;否则 Hls.js attach。
 *   - FLV:浏览器无原生支持 → mpegts.js(mpegts.isSupported 时),MSE 播放。
 *
 * StrictMode 双挂载安全:effect 始终返回 cleanup(销毁当前实例),
 * 重跑时先销毁旧实例再建新。
 */

import type { MediaStream } from "../types.ts"
// ⚠️ 三个引擎都是**类型导入 + effect 内动态 import**：播放器代码本身在首屏（视频会话
// 常驻宿主），但这些引擎只在真正开始播放某类流时才加载（2026-11-01）。
import type * as dashjs from "dashjs"
import type Hls from "hls.js"
import type mpegts from "mpegts.js"
import { useEffect, useRef } from "react"

import { DashHostLoader } from "../engines/dashHostLoader.ts"
import { log } from "../log/index.ts"
import type { EngineStats } from "../stats.ts"
import { attemptPlayWithMuteFallback } from "../utils/attemptPlay.ts"
// ⚠️ 判据在 `streamKind.ts`(纯函数、不 import 引擎)——本模块 import 了
// hls.js/flv.js/dashjs,加载即要 window,判据留在这里会让 node 侧自检跑不了。
import { isDashStream, isFlvStream, isHlsStream } from "./streamKind.ts"

export function useMediaStream({
  stream,
  videoRef,
  onError,
  onStats,
  autoPlay = true,
  retryKey = 0,
}: {
  /** 当前要播的 m3u8/flv 流;null / 非流媒体时 no-op。 */
  stream: MediaStream | null
  /**
   * 挂引擎的媒体元素。类型放宽到 HTMLMediaElement:听视频(audio-only DASH)挂
   * `<audio>`,dash.js 的 attachView 本就收 HTMLMediaElement(hls/flv 仍只喂 video)。
   */
  videoRef: React.RefObject<HTMLMediaElement | null>
  onError?: (err: unknown) => void
  /** 引擎/档位上报(播放器「统计信息」面板);切流/重建时先报 null。 */
  onStats?: (stats: EngineStats | null) => void
  /** 是否自动播放:true 带声起播(需 unlockAudioPlayback 已解锁),被拦降级静音。 */
  autoPlay?: boolean
  /** 变化时强制销毁旧实例重建(错误重试)。 */
  retryKey?: number
}): void {
  const hlsRef = useRef<Hls | null>(null)
  const flvRef = useRef<mpegts.Player | null>(null)
  const dashRef = useRef<dashjs.MediaPlayerClass | null>(null)
  const dashUrlRef = useRef<string | null>(null)
  // onError 用 ref 持有:调用方每次渲染传新函数,但 effect 不该因它重跑
  // (否则 hls.js/flv.js 反复 destroy/重建,直播流被中断)。
  const onErrorRef = useRef(onError)
  onErrorRef.current = onError
  // 同款 ref:父组件每次渲染传新函数,不能因此重建播放实例。
  const onStatsRef = useRef(onStats)
  onStatsRef.current = onStats

  useEffect(() => {
    if (!stream) return
    const video = videoRef.current
    if (!video) return
    const report = onErrorRef.current
    const reportStats = (s: EngineStats | null) => onStatsRef.current?.(s)
    // 换流/重试:先清掉上一条流的档位,避免统计面板显示旧值。
    reportStats(null)
    // ⚠️ 切流/切档(stream 变化 → effect 重跑)**保留用户当前静音态**。`video` 元素跨
    // effect 复用(useRef),cleaned 前 el.muted 反映用户偏好(点静音键 / 静音降级后)。
    // 无条件写 muted=!autoPlay(=false,因 autoPlay 恒 true)会把切档/下一条视频的声音
    // 强行打开。冷挂载:新元素 muted 默认 false → 与旧行为一致(带声起播)。
    const prevMuted = video.muted

    let disposed = false
    let teardown: (() => void) | undefined

    const cleanup = () => {
      flvRef.current?.destroy()
      flvRef.current = null
      hlsRef.current?.destroy()
      hlsRef.current = null
      dashRef.current?.reset()
      dashRef.current = null
      // blob URL 不在 effect cleanup revoke——dash.js 播放中会 refresh MPD(manifest
      // refresh / load-error 重试),过早 revoke 会 GET blob 404。只在组件卸载兜底 effect revoke。
    }

    const start = async (): Promise<void> => {
      // HLS 分支
      if (isHlsStream(stream)) {
        // 桌面 Chromium/WebView2 的 canPlayType 对 m3u8 也返回非空,但实际不支持原生
        // HLS(只有 iOS Safari 支持)。所以 **hls.js 优先**,canPlayType 仅作 iOS 兜底。
        // ⚠️ HlsHostLoader 与 hls.js 一起动态加载：loader 继承 hls.js 的类，静态导入
        // 会把 574KB 的 hls.js 钉回首屏（Vite 会报 INEFFECTIVE_DYNAMIC_IMPORT）。
        const [{ default: Hls }, { HlsHostLoader }] = await Promise.all([
          import("hls.js"),
          import("../engines/hlsHostLoader.ts"),
        ])
        if (disposed) return
        if (!Hls.isSupported()) {
          if (video.canPlayType("application/vnd.apple.mpegurl")) {
            video.src = stream.url
          } else {
            report?.(new Error("当前环境不支持 HLS 播放"))
          }
          teardown = cleanup
          return
        }
        // 标准模式:bilibili 直播本身已是 LL-HLS(EXT-X-VERSION:7 + fMP4),
        // 再开 hls.js 的 lowLatencyMode 双重低延迟可能不兼容。
        const hls = new Hls()
        hlsRef.current = hls
        reportStats({ engine: "hls" })
        // 档位策略:video/live 都锁最高档起播,不走 ABR 自动降档。
        // 原因:宿主隧道(Go fetch + base64 IPC)的固定开销让 ABR 带宽估算严重失真
        // ——1080p 4561kbps 的流测得明显偏低,ABR 会骤降低清且难回升。
        // `currentLevel = max` 是手动档位模式,ABR 完全关闭,恒定最高清晰度。
        // 档位选择后续在播放器开放,用户手动选(当前默认最高档)。
        hls.on(Hls.Events.MANIFEST_PARSED, () => {
          const max = hls.levels.length - 1
          if (max < 0) return
          hls.currentLevel = max
        })
        // 全部请求走 HlsHostLoader(宿主 fetch 插件,请求从 Go 发出):manifest 与分片
        // 一律无 CORS 限制,Referer/UA/Origin 由 hostFetch.ts 按 URL 规则 + stream.headers
        // 合成(原项目这部分在 Rust 网络层做,见 ../mediaReferrer.ts)。
        hls.config.loader = HlsHostLoader
        hls.on(Hls.Events.ERROR, (_evt, data) => {
          log.engineError({ engine: "hls", err: data, fatal: !!data.fatal })
          // ⚠️ 上报**Error**而不是 hls.js 的 ErrorData 对象:后者 `String(obj)` 是
          // `[object Object]`,PlayableMedia 的错误块会把「哪个 URL、哪个 HTTP 码」
          // 全丢掉(曾因此只看到「播放失败 [object Object]」)。
          if (data.fatal) {
            const code = (data as { response?: { code?: number } }).response?.code
            const where = (data as { context?: { url?: string } }).context?.url
            report?.(
              new Error(
                `hls ${data.type}: ${data.details}` +
                  (code ? ` (HTTP ${code})` : "") +
                  (where ? ` — ${where.slice(0, 160)}` : ""),
              ),
            )
          }
        })
        // 流信息:LEVEL_LOADED 打印实际播放档位(高度/码率),排查清晰度来源。
        // ⚠️ 直播 LL-HLS 持续重载 playlist,每次 LEVEL_LOADED 都打会刷屏;且 B站直播
        // 的 level 元数据常缺 height/bitrate(0)。只在**档位变化**时打(锁最高档后恒定,
        // 只首帧打一次),0 高度显示档位 index。
        let lastLevelKey = ""
        hls.on(Hls.Events.LEVEL_LOADED, (_e, d) => {
          const lvl = hls.levels[d.level]
          const key = `${d.level}:${lvl?.height ?? 0}:${lvl?.bitrate ?? 0}`
          if (key === lastLevelKey) return
          lastLevelKey = key
          reportStats({
            engine: "hls",
            levelIndex: d.level,
            levelCount: hls.levels.length,
            height: lvl?.height,
            bitrate: lvl?.bitrate,
            codecs: (lvl?.attrs as { CODECS?: string } | undefined)?.CODECS,
            // hls.js 的实时延迟(仅直播有意义;点播接近 0 时也照实显示)。
            liveLatency: (hls as unknown as { latency?: number }).latency,
          })
          log.hlsLevelLoaded({
            live: !!d.details?.live,
            level: d.level,
            height: lvl?.height,
            bitrate: lvl?.bitrate,
          })
        })
        // 起播:autoPlay=true 带声(PlayableMedia 点击时 unlockAudioPlayback 已解除
        // autoplay policy),被拦降级静音重试。统一等 video 的 canplay(浏览器权威
        // 「可播」信号,库级 MANIFEST_PARSED 只是 manifest 就绪、不保证能播)——
        // canplay 到达时数据已在 buffer,play() 才稳定。`{once:true}` 天然幂等。
        video.muted = autoPlay ? prevMuted : true
        const attemptPlay = () => {
          if (!video.isConnected) return
          attemptPlayWithMuteFallback(video, () => video.play(), { autoPlay, onFail: report })
        }
        video.addEventListener("canplay", attemptPlay, { once: true })
        hls.loadSource(stream.url)
        hls.attachMedia(video)
        // 清理:hls.destroy() 移除 hls 事件;video 上的 canplay 需手动移除。
        teardown = () => {
          video.removeEventListener("canplay", attemptPlay)
          cleanup()
        }
        return
      }

      // FLV 分支(仅 http-flv;rtmp:// 播不了)。
      if (isFlvStream(stream)) {
        const mod = await import("mpegts.js")
        if (disposed) return
        const mpegtsjs = mod.default ?? mod
        if (!mpegtsjs.isSupported()) {
          report?.(new Error("当前环境不支持 FLV 播放"))
          teardown = cleanup
          return
        }
        // 关闭 stash 缓冲与静音帧填充，避免首包音视频时间戳错位导致开播后前几秒无声，
        // 同时开启直播自动追帧与 SourceBuffer 自动清理防止长播延迟累积。
        const flv = mpegtsjs.createPlayer(
          { type: "flv", url: stream.url, isLive: true },
          {
            enableWorker: false,
            enableStashBuffer: false,
            fixAudioTimestampGap: false,
            autoCleanupSourceBuffer: true,
            autoCleanupMaxBackwardDuration: 60,
            autoCleanupMinBackwardDuration: 30,
            liveBufferLatencyChasing: true,
            liveBufferLatencyMaxLatency: 3.0,
            liveBufferLatencyMinRemain: 0.8,
          },
        )
        flvRef.current = flv
        reportStats({ engine: "flv" })
        flv.on(mpegtsjs.Events.MEDIA_INFO, (info: mpegts.MSEPlayerMediaInfo) => {
          const codecs = [info.videoCodec, info.audioCodec].filter(Boolean).join(" / ") || undefined
          const kbps = (info.videoDataRate ?? 0) + (info.audioDataRate ?? 0)
          reportStats({
            engine: "flv",
            height: info.height || undefined,
            bitrate: kbps > 0 ? kbps * 1000 : undefined,
            codecs,
          })
        })
        flv.on(mpegtsjs.Events.ERROR, (errorType: string, errorDetail: string, info?: { code?: number; msg?: string }) => {
          log.engineError({ engine: "flv", err: info ?? errorDetail })
          const suffix = info?.msg ? `: ${info.msg}` : info?.code ? ` (code ${info.code})` : ""
          report?.(new Error(`mpegts ${errorType}: ${errorDetail}${suffix}`))
        })
        flv.attachMediaElement(video)
        flv.load()
        // 起播:autoPlay=true 带声(已 unlock),被拦降级静音。统一等 video 的 canplay;
        // 若首包音频/视频起始位置晚于 0 点，先对齐到 buffered.start(0) 再起播。
        video.muted = autoPlay ? prevMuted : true
        const attemptPlay = () => {
          if (!video.isConnected) return
          if (video.buffered.length > 0 && video.currentTime < video.buffered.start(0)) {
            try {
              video.currentTime = video.buffered.start(0)
            } catch {
              // ignore
            }
          }
          attemptPlayWithMuteFallback(video, () => flv.play(), { autoPlay, onFail: report })
        }
        video.addEventListener("canplay", attemptPlay, { once: true })
        // 清理:flv.destroy() 移除 mpegts 事件;video 上的 canplay 需手动移除。
        teardown = () => {
          video.removeEventListener("canplay", attemptPlay)
          cleanup()
        }
        return
      }

      // DASH 分支(B站视频:音视频分离,MPD 由 crawler 拼好存 dashManifest)。
      // MPD 生成 blob URL 喂 attachSource——dash.js 走 fetch 解析 XML,分片 BaseURL
      // 是绝对直链,直接请求真实 CDN。dash.js 双 SourceBuffer 同步音视频(等价 B 站官方)。
      if (isDashStream(stream) && stream.dashManifest) {
        const dashjs = await import("dashjs")
        if (disposed) return
        log.dashManifestReady({ len: stream.dashManifest.length, autoPlay })
        // 新实例创建前 revoke 旧 blob:旧 dash.js 实例已随上一次 cleanup destroy,
        // 不会再 refresh 旧 MPD,revoke 安全。避免 DASH 切档/重试逐次泄漏 blob URL。
        if (dashUrlRef.current) URL.revokeObjectURL(dashUrlRef.current)
        const blob = new Blob([stream.dashManifest], { type: "application/dash+xml" })
        const mpdUrl = URL.createObjectURL(blob)
        dashUrlRef.current = mpdUrl
        const player = dashjs.MediaPlayer().create()
        dashRef.current = player
        reportStats({ engine: "dash" })
        // 初始化完成后补档位/码率(单 Representation,锁最高档)。
        player.on(dashjs.MediaPlayer.events.STREAM_INITIALIZED, () => {
          try {
            // dashjs 的运行时 API 在类型包里没声明全(MediaPlayerClass 缺这两个方法)。
            const p = player as unknown as {
              getBitrateInfoListFor(type: "video"): Array<{ height?: number; bitrate?: number }>
              getQualityFor(type: "video"): number
              getTracksFor(type: "video" | "audio"): Array<{ codec?: string }>
              getCurrentLiveLatency(): number
            }
            const infos = p.getBitrateInfoListFor("video")
            const idx = p.getQualityFor("video")
            const info = infos[idx]
            const codecs = (["video", "audio"] as const)
              .flatMap((t) => p.getTracksFor(t).map((x) => x?.codec))
              .filter(Boolean)
              .join(" / ")
            reportStats({
              engine: "dash",
              levelIndex: idx,
              levelCount: infos.length,
              height: info?.height,
              bitrate: info?.bitrate,
              codecs: codecs || undefined,
              liveLatency: p.getCurrentLiveLatency?.() || undefined,
            })
          } catch {
            // 无 video 轨/未初始化完:保留基础 engine 信息即可。
          }
        })
        player.on(dashjs.MediaPlayer.events.ERROR, (e: unknown) => {
          const msg = (e as { message?: string })?.message
          log.engineError({ engine: "dash", err: msg ?? e })
          report?.(msg ? new Error(`dash: ${msg}`) : new Error(`dash 播放错误: ${String(e)}`))
        })
        // 起播成功的权威信号在 useVideoElement 的 playing 事件,这里不重复打。
        player.initialize()
        // B 站分片(mcdn)/ YouTube 分片(googlevideo)无 CORS 头 → 替换 HTTPLoader
        // 走宿主 fetch 插件(无 CORS)。blob MPD 由 DashHostLoader 内部 fetch 原样拉;
        // 分片经 Go 发出,stream.headers 与 URL 规则(referer/UA)在 hostFetch.ts 合成。
        player.extend("HTTPLoader", () => DashHostLoader({ headers: stream.headers }), true)
        // 锁最高档:MPD 已按档单 Representation,关 ABR 防止带宽估算降档(走隧道估算失真)。
        player.updateSettings({
          streaming: {
            buffer: { fastSwitchEnabled: true },
            abr: { autoSwitchBitrate: { video: false, audio: false } },
          },
        })
        player.attachView(video)
        player.attachSource(mpdUrl)
        video.muted = autoPlay ? prevMuted : true
        // 起播:autoPlay=true 带声(已 unlock),被拦降级静音。统一等 video 的 canplay
        // (浏览器权威「可播」信号;dash.js 的 CAN_PLAY 就是它的转发,直接等原生更可靠)。
        const attemptPlay = () => {
          if (!video.isConnected) return
          attemptPlayWithMuteFallback(video, () => video.play(), { autoPlay, onFail: report })
        }
        video.addEventListener("canplay", attemptPlay, { once: true })
        // 清理:player.reset() 移除 dash.js 事件;video 上的 canplay 需手动移除。
        teardown = () => {
          video.removeEventListener("canplay", attemptPlay)
          cleanup()
        }
        return
      }

      teardown = cleanup
    }

    void start().catch((e) => {
      if (!disposed) onErrorRef.current?.(e)
    })
    return () => {
      disposed = true
      teardown?.()
      teardown = undefined
    }
  }, [stream, videoRef, retryKey])

  // 组件卸载时兜底销毁(独立 effect,不依赖 stream 状态)。
  useEffect(() => {
    return () => {
      hlsRef.current?.destroy()
      flvRef.current?.destroy()
      dashRef.current?.reset()
      hlsRef.current = null
      flvRef.current = null
      dashRef.current = null
      if (dashUrlRef.current) {
        URL.revokeObjectURL(dashUrlRef.current)
        dashUrlRef.current = null
      }
    }
  }, [])
}
