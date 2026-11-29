/**
 * useStreamSelection —— 选流 + 档位切换。
 *
 * 输入懒解析出的 MediaStream[]（带 url/format/headers），输出：
 *   - stream: 当前应播放的流（默认选流 或 用户切档后的目标流）；
 *   - qualityOptions: 多档位列表（按 key 去重）；
 *   - activeQualityKey / activeQualityLabel: 当前活跃档位标识与名称；
 *   - switchQuality: 切档（已有全档位流，直接换，不重发 resolve）。
 *
 * 选流策略：**取 `streams[0]`**（契约保证最高清晰度排最前）。
 * 切档态在 streams 内容变化时自动重置。
 */

import type { MediaStream } from "../types.ts"
import { useCallback, useEffect, useMemo, useState } from "react"

// ⚠️ 判据统一放 `streamKind.ts`（纯函数、不 import 引擎），本模块与自检共用一份。
export { isProgressiveAudio, isProgressiveVideo, isRtmp, isStreamingStream } from "./streamKind.ts"
import { pickDefaultStream } from "./streamKind.ts"

export interface QualityOption {
  key: string
  quality: string
  rate?: number
}

/** 档位唯一键：优先 `rate:<n>`，无 rate 时按 `quality:<name>`。 */
export function streamOptionKey(stream: MediaStream): string | undefined {
  if (stream.rate !== undefined) return `rate:${stream.rate}`
  if (stream.quality) return `quality:${stream.quality}`
  return undefined
}

/**
 * 默认选流 —— **取 `streams[0]`**。
 * 契约保证最高清晰度排最前（douyu 保留服务端 multirates 顺序），不做二次排序。
 */
export function useStreamSelection(streams: MediaStream[]): {
  stream: MediaStream | undefined
  qualityOptions: QualityOption[]
  activeQualityKey: string | undefined
  activeQualityLabel: string | undefined
  switchQuality: (key: string) => void
} {
  const [activeStream, setActiveStream] = useState<MediaStream | null>(null)
  const streamSig = streams
    .map((s) => `${s.url}|${s.dashManifest ?? ""}|${s.rate ?? ""}|${s.quality ?? ""}`)
    .join("\n")
  useEffect(() => setActiveStream(null), [streamSig])

  const stream = activeStream ?? pickDefaultStream(streams)

  const qualityOptions = useMemo(() => {
    const byKey = new Map<string, QualityOption>()
    for (const s of streams) {
      if (!s.quality) continue
      const key = streamOptionKey(s)
      if (!key || byKey.has(key)) continue
      byKey.set(key, { key, quality: s.quality, rate: s.rate })
    }
    return [...byKey.values()]
  }, [streams])

  const activeQualityKey = stream ? streamOptionKey(stream) : undefined
  const activeQualityLabel =
    stream?.quality ?? qualityOptions.find((q) => q.key === activeQualityKey)?.quality

  const switchQuality = useCallback(
    (key: string) => {
      const target = streams.find((s) => streamOptionKey(s) === key)
      if (!target) return
      setActiveStream(target)
    },
    [streams],
  )

  return { stream, qualityOptions, activeQualityKey, activeQualityLabel, switchQuality }
}
