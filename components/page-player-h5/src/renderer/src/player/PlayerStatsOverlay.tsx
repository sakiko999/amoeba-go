/**
 * PlayerStatsOverlay —— 播放器「详细统计信息」(YouTube Stats for Nerds 风格遥测 HUD)。
 *
 * 数据只来自当前 `<video>` 与当前流 `EngineStats`（不读宿主进程级网络统计）：
 *   - 实时图表（32 点滚动窗口）：缓冲健康度折线图、实时帧率折线图、实时解码吞吐柱图；
 *   - 结构化明细：流与画质、播放与音频；未知项整行省略；
 *   - 顶栏支持一键复制调试信息与关闭；非激活 tab 挂起停止 500ms 轮询并重置采样基线。
 */

import { useEffect, useRef, useState, type ReactElement } from "react"

import {
  bufferedAhead,
  engineLabel,
  type EngineStats,
  formatBitrate,
  formatDropped,
  formatFps,
  formatLevel,
  formatVolume,
} from "./stats.ts"
import {
  MetricChartCard,
  MiniBarChart,
  pushSample,
  SparklineChart,
} from "./StatsCharts.tsx"
import { formatTime } from "./utils/time.ts"

interface LiveInfo {
  resolution?: string
  fpsNum?: number
  fps: string
  bufferAhead: number
  dropped?: string
  droppedRatio?: number
  throughputBps?: number
  audio?: string
  volume: string
  rate: string
  currentTime: number
  duration: number
}

interface PrevSample {
  frames: number
  bytes?: number
  at: number
}

interface ChartHistory {
  buffer: number[]
  fps: number[]
  throughput: number[]
}

const EMPTY_HISTORY: ChartHistory = { buffer: [], fps: [], throughput: [] }

function readAudio(video: HTMLVideoElement): string | undefined {
  const tracks = (video as HTMLVideoElement & { audioTracks?: { length: number } }).audioTracks
  if (tracks && tracks.length) return `${tracks.length} 条`
  const decoded = (video as HTMLVideoElement & { webkitAudioDecodedByteCount?: number }).webkitAudioDecodedByteCount
  return decoded && decoded > 0 ? "有" : undefined
}

function readDecodedBytes(video: HTMLVideoElement): number | undefined {
  const ext = video as HTMLVideoElement & {
    webkitVideoDecodedByteCount?: number
    webkitAudioDecodedByteCount?: number
  }
  if (ext.webkitVideoDecodedByteCount === undefined && ext.webkitAudioDecodedByteCount === undefined) {
    return undefined
  }
  return (ext.webkitVideoDecodedByteCount ?? 0) + (ext.webkitAudioDecodedByteCount ?? 0)
}

function readLive(
  videoRef: React.RefObject<HTMLVideoElement | null>,
  prevRef: React.RefObject<PrevSample | null>,
): LiveInfo | null {
  const v = videoRef.current
  if (!v) return null
  const q = v.getVideoPlaybackQuality?.()
  const bytes = readDecodedBytes(v)
  const now = performance.now()

  let fpsNum: number | undefined
  let throughputBps: number | undefined
  const prev = prevRef.current
  if (prev) {
    const dt = (now - prev.at) / 1000
    if (dt > 0.2) {
      if (q) fpsNum = Math.max(0, (q.totalVideoFrames - prev.frames) / dt)
      if (bytes !== undefined && prev.bytes !== undefined && bytes >= prev.bytes) {
        throughputBps = ((bytes - prev.bytes) * 8) / dt
      }
    }
  }
  if (q || bytes !== undefined) {
    prevRef.current = { frames: q?.totalVideoFrames ?? 0, bytes, at: now }
  }

  const droppedRatio =
    q && q.totalVideoFrames > 0 ? q.droppedVideoFrames / q.totalVideoFrames : undefined

  return {
    resolution: v.videoWidth && v.videoHeight ? `${v.videoWidth}×${v.videoHeight}` : undefined,
    fpsNum,
    fps: formatFps(fpsNum),
    bufferAhead: bufferedAhead(v.buffered, v.currentTime),
    dropped: q ? formatDropped(q.droppedVideoFrames, q.totalVideoFrames) : undefined,
    droppedRatio,
    throughputBps,
    audio: readAudio(v),
    volume: formatVolume(v.volume, v.muted),
    rate: `${v.playbackRate.toFixed(2)}×`,
    currentTime: v.currentTime,
    duration: Number.isFinite(v.duration) ? v.duration : 0,
  }
}

function bufferColor(sec: number): string {
  if (sec < 1) return "#f87171"
  if (sec < 3) return "#fbbf24"
  return "#34d399"
}

function Line({
  label,
  value,
  tone = "default",
}: {
  label: string
  value?: string
  tone?: "default" | "warn" | "danger"
}): ReactElement | null {
  if (!value || value === "—") return null
  const valueCls =
    tone === "danger"
      ? "text-red-400"
      : tone === "warn"
        ? "text-amber-300"
        : "text-white/90"
  return (
    <div className="flex items-baseline justify-between gap-3 leading-5">
      <span className="shrink-0 text-white/48">{label}</span>
      <span className={`min-w-0 truncate text-right tabular-nums ${valueCls}`}>{value}</span>
    </div>
  )
}

export function PlayerStatsOverlay({
  videoRef,
  stats,
  sessionStartedAt,
  live,
  quality,
  suspended = false,
  onClose,
}: {
  videoRef: React.RefObject<HTMLVideoElement | null>
  stats?: EngineStats | null
  sessionStartedAt?: number
  live?: boolean
  quality?: string
  suspended?: boolean
  onClose?: () => void
}): ReactElement {
  const [info, setInfo] = useState<LiveInfo | null>(null)
  const [history, setHistory] = useState<ChartHistory>(EMPTY_HISTORY)
  const [sessionSec, setSessionSec] = useState(0)
  const [copied, setCopied] = useState(false)
  const prevSample = useRef<PrevSample | null>(null)

  useEffect(() => {
    if (suspended) {
      prevSample.current = null
      return
    }
    const startedAt = sessionStartedAt ?? performance.now()
    const sampleOnce = () => {
      const next = readLive(videoRef, prevSample)
      setInfo(next)
      setSessionSec((performance.now() - startedAt) / 1000)
      if (!next) return
      setHistory((prev) => ({
        buffer: pushSample(prev.buffer, next.bufferAhead),
        fps: next.fpsNum !== undefined ? pushSample(prev.fps, next.fpsNum) : prev.fps,
        throughput:
          next.throughputBps !== undefined
            ? pushSample(prev.throughput, next.throughputBps / 1000)
            : prev.throughput,
      }))
    }
    sampleOnce()
    const timer = window.setInterval(sampleOnce, 500)
    return () => window.clearInterval(timer)
  }, [videoRef, sessionStartedAt, suspended])

  const resolution =
    info?.resolution && stats?.height
      ? `${info.resolution} / ${stats.height}p`
      : info?.resolution
  const isLive = live ?? (info ? info.duration <= 0 : false)
  const position = info
    ? isLive || info.duration <= 0
      ? formatTime(info.currentTime)
      : `${formatTime(info.currentTime)} / ${formatTime(info.duration)}`
    : undefined

  const bufSec = info?.bufferAhead ?? 0
  const bufAccent = bufferColor(bufSec)
  const hasThroughput = history.throughput.length > 0
  const droppedTone =
    info?.droppedRatio !== undefined && info.droppedRatio > 0.03
      ? "danger"
      : info?.droppedRatio !== undefined && info.droppedRatio > 0.005
        ? "warn"
        : "default"

  const handleCopy = (): void => {
    const lines = [
      `Mode: ${isLive ? "LIVE" : "VOD"} | Engine: ${stats ? engineLabel(stats.engine) : "—"}`,
      `Quality: ${quality ?? "—"} | Level: ${stats ? formatLevel(stats) : "—"}`,
      `Host: ${stats?.host ?? "—"} | Codecs: ${stats?.codecs ?? "—"}`,
      `Resolution: ${resolution ?? "—"} | FPS: ${info?.fps ?? "—"} | Dropped: ${info?.dropped ?? "—"}`,
      `Buffer: ${bufSec.toFixed(1)} s | Bitrate: ${formatBitrate(stats?.bitrate)} | Position: ${position ?? "—"}`,
    ]
    void navigator.clipboard?.writeText(lines.join("\n")).then(() => {
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1500)
    }).catch(() => {})
  }

  return (
    <div
      onClick={(e) => e.stopPropagation()}
      onDoubleClick={(e) => e.stopPropagation()}
      onMouseDown={(e) => e.stopPropagation()}
      className="pointer-events-auto absolute top-3 left-3 z-20 w-[min(25rem,calc(100%-1.5rem))] rounded-xl border border-white/12 bg-[#0d0f14]/88 p-3 font-mono text-[11px] text-white/90 shadow-2xl backdrop-blur-md"
    >
      <div className="mb-2.5 flex items-center justify-between gap-2 border-b border-white/10 pb-2">
        <div className="flex min-w-0 items-center gap-1.5">
          <span className="text-xs font-semibold text-white">详细统计</span>
          <span
            className={
              isLive
                ? "rounded bg-red-500/20 px-1.5 py-0.5 text-[9px] font-semibold text-red-400"
                : "rounded bg-sky-500/20 px-1.5 py-0.5 text-[9px] font-semibold text-sky-300"
            }
          >
            {isLive ? "LIVE" : "VOD"}
          </span>
          {stats && (
            <span className="truncate rounded bg-white/8 px-1.5 py-0.5 text-[10px] text-white/70">
              {engineLabel(stats.engine)}
            </span>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          <span className="text-[10px] text-white/45 tabular-nums">
            {formatTime(sessionSec)}
          </span>
          <button
            type="button"
            onClick={handleCopy}
            className="rounded border border-white/12 bg-white/6 px-1.5 py-0.5 text-[10px] text-white/75 transition-colors hover:bg-white/14 hover:text-white"
          >
            {copied ? "已复制" : "复制"}
          </button>
          {onClose && (
            <button
              type="button"
              onClick={onClose}
              aria-label="关闭统计信息"
              className="flex size-5 items-center justify-center rounded border border-white/12 bg-white/6 text-xs text-white/70 transition-colors hover:bg-white/16 hover:text-white"
            >
              ×
            </button>
          )}
        </div>
      </div>

      <div className="mb-2.5 grid grid-cols-2 gap-2">
        <MetricChartCard
          label="缓冲健康"
          value={`${bufSec.toFixed(1)} s`}
          accentColor={bufAccent}
          hint={stats?.liveLatency !== undefined && stats.liveLatency > 0 ? `延迟 ${stats.liveLatency.toFixed(1)} s` : undefined}
        >
          <SparklineChart values={history.buffer} color={bufAccent} minMax={10} />
        </MetricChartCard>

        <MetricChartCard
          label="实时帧率"
          value={info?.fps && info.fps !== "—" ? info.fps : "采样中"}
          accentColor="#38bdf8"
          hint={info?.dropped && info.dropped !== "—" ? `丢帧 ${info.dropped}` : undefined}
        >
          <SparklineChart values={history.fps} color="#38bdf8" minMax={60} />
        </MetricChartCard>

        {hasThroughput && (
          <div className="col-span-2">
            <MetricChartCard
              label="解码吞吐 (近 16 秒)"
              value={formatBitrate(info?.throughputBps ?? stats?.bitrate)}
              accentColor="#a78bfa"
              hint={stats?.bitrate ? `声明码率 ${formatBitrate(stats.bitrate)}` : undefined}
            >
              <MiniBarChart values={history.throughput} color="#a78bfa" minMax={500} height={26} />
            </MetricChartCard>
          </div>
        )}
      </div>

      <div className="grid gap-2 sm:grid-cols-2">
        <div className="space-y-0.5 border-t border-white/10 pt-2">
          <div className="mb-1 text-[9.5px] font-medium tracking-wider text-white/40 uppercase">
            流与画质
          </div>
          <Line label="清晰度" value={quality} />
          <Line label="档位" value={stats ? formatLevel(stats) : undefined} />
          <Line label="分辨率" value={resolution} />
          <Line label="编解码" value={stats?.codecs} />
          <Line label="流主机" value={stats?.host} />
        </div>

        <div className="space-y-0.5 border-t border-white/10 pt-2">
          <div className="mb-1 text-[9.5px] font-medium tracking-wider text-white/40 uppercase">
            播放与音频
          </div>
          <Line label="位置" value={position} />
          <Line label="丢帧" value={info?.dropped} tone={droppedTone} />
          <Line label="码率" value={stats ? formatBitrate(stats.bitrate) : undefined} />
          <Line label="音轨" value={info?.audio} />
          <Line label="音量" value={info?.volume} />
          <Line label="速率" value={info?.rate} />
        </div>
      </div>
    </div>
  )
}
