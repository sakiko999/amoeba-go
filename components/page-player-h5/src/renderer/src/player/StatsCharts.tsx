/**
 * StatsCharts —— 播放器遥测迷你图表（零外部依赖 SVG）。
 * 提供固定长度滚动采样窗口、面积折线图（SparklineChart）与柱状直方图（MiniBarChart）。
 */

import { useId, type ReactElement, type ReactNode } from "react"

export const SAMPLE_LIMIT = 32

/** 追加采样点并截断到定长窗口，过滤非有限数值。 */
export function pushSample(prev: number[], value: number, limit = SAMPLE_LIMIT): number[] {
  const safe = Number.isFinite(value) ? Math.max(0, value) : 0
  if (prev.length < limit) return [...prev, safe]
  return [...prev.slice(prev.length - limit + 1), safe]
}

export function SparklineChart({
  values,
  color,
  minMax = 1,
  height = 30,
}: {
  values: number[]
  color: string
  /** 纵轴最小上限，防止平缓或接近 0 的曲线铺满振幅制造假波动。 */
  minMax?: number
  height?: number
}): ReactElement {
  const gradId = useId()
  const w = 128
  const padY = 3
  const maxVal = Math.max(minMax, ...values)
  const count = Math.max(2, SAMPLE_LIMIT)
  const startSlot = count - values.length

  const coords = values.map((v, idx) => {
    const slot = startSlot + idx
    const x = (slot / (count - 1)) * w
    const ratio = Math.max(0, Math.min(1, v / maxVal))
    const y = height - padY - ratio * (height - padY * 2)
    return { x, y }
  })

  const first = coords[0]
  const last = coords[coords.length - 1]
  const linePath = coords
    .map((p, idx) => `${idx === 0 ? "M" : "L"}${p.x.toFixed(1)},${p.y.toFixed(1)}`)
    .join(" ")
  const areaPath =
    first && last
      ? `${linePath} L${last.x.toFixed(1)},${height} L${first.x.toFixed(1)},${height} Z`
      : ""

  return (
    <svg
      viewBox={`0 0 ${w} ${height}`}
      preserveAspectRatio="none"
      className="block w-full overflow-visible"
      style={{ height }}
      aria-hidden="true"
    >
      <defs>
        <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={color} stopOpacity={0.35} />
          <stop offset="100%" stopColor={color} stopOpacity={0.02} />
        </linearGradient>
      </defs>
      <line
        x1={0}
        y1={height / 2}
        x2={w}
        y2={height / 2}
        stroke="rgba(255,255,255,0.08)"
        strokeDasharray="2 3"
        strokeWidth={1}
      />
      {coords.length >= 2 && <path d={areaPath} fill={`url(#${gradId})`} />}
      {coords.length >= 2 && (
        <path
          d={linePath}
          fill="none"
          stroke={color}
          strokeWidth={1.6}
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      )}
      {last && (
        <circle
          cx={last.x}
          cy={last.y}
          r={2.4}
          fill={color}
          stroke="#0d0f14"
          strokeWidth={1}
        />
      )}
    </svg>
  )
}

export function MiniBarChart({
  values,
  color,
  minMax = 1,
  height = 30,
}: {
  values: number[]
  color: string
  minMax?: number
  height?: number
}): ReactElement {
  const w = 128
  const slots = SAMPLE_LIMIT
  const step = w / slots
  const barW = Math.max(1.5, step * 0.62)
  const maxVal = Math.max(minMax, ...values)
  const offset = slots - values.length

  return (
    <svg
      viewBox={`0 0 ${w} ${height}`}
      preserveAspectRatio="none"
      className="block w-full"
      style={{ height }}
      aria-hidden="true"
    >
      <line
        x1={0}
        y1={height - 0.5}
        x2={w}
        y2={height - 0.5}
        stroke="rgba(255,255,255,0.1)"
        strokeWidth={1}
      />
      {values.map((v, idx) => {
        const slot = offset + idx
        const x = slot * step + (step - barW) / 2
        const ratio = Math.max(0, Math.min(1, v / maxVal))
        const h = Math.max(v > 0 ? 2 : 1, ratio * (height - 2))
        const isLatest = idx === values.length - 1
        return (
          <rect
            key={slot}
            x={x}
            y={height - h}
            width={barW}
            height={h}
            rx={1}
            fill={color}
            fillOpacity={isLatest ? 0.95 : 0.45 + ratio * 0.35}
          />
        )
      })}
    </svg>
  )
}

export function MetricChartCard({
  label,
  value,
  hint,
  accentColor,
  children,
}: {
  label: string
  value: string
  hint?: string
  accentColor: string
  children: ReactNode
}): ReactElement {
  return (
    <div className="flex flex-col gap-1.5 rounded-lg border border-white/10 bg-white/[0.04] px-2.5 py-2">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-[10px] font-medium tracking-wide text-white/55">
          {label}
        </span>
        <span
          className="text-[11px] font-semibold tabular-nums"
          style={{ color: accentColor }}
        >
          {value}
        </span>
      </div>
      {children}
      {hint !== undefined && hint !== "" && (
        <span className="truncate text-[10px] text-white/45 tabular-nums">
          {hint}
        </span>
      )}
    </div>
  )
}
