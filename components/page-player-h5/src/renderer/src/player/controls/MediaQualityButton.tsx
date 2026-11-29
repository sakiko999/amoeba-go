/**
 * MediaQualityButton —— 清晰度档位菜单(MediaChrome `<media-settings-menu>` 的轻量 React 版)。
 *
 * 消费多档位列表(rate + quality),选中调 `onQuality`。少于 2 档不渲染。
 * 菜单用播放器浮层原语（全屏时需传 container）。
 */

import { useState } from "react"

import type { QualityOption } from "../hooks/useStreamSelection.ts"
import { PlayerMenu, PlayerMenuItem } from "../ui/Menu.tsx"
import { usePlayerContainer } from "../ui/PlayerContainer.tsx"

export function MediaQualityButton({
  qualityOptions,
  activeQuality,
  activeQualityLabel,
  fallbackQuality,
  onQuality,
  container,
  className = "flex h-[22px] items-center px-2.5 text-[14px] text-white/80 hover:text-white data-[state=open]:text-white",
}: {
  /** 多档位列表；< 2 档时展示只读当前清晰度（若已知）。 */
  qualityOptions: QualityOption[]
  activeQuality?: string
  activeQualityLabel?: string
  fallbackQuality?: string
  onQuality: (key: string) => void
  /** 全屏/小窗时浮层挂载点。 */
  container?: HTMLElement | null
  className?: string
}) {
  const [open, setOpen] = useState(false)
  // 显式 container 优先;否则用播放器容器上下文(全屏内菜单可见,见 PlayerContainer.tsx)。
  const ctxContainer = usePlayerContainer()
  const displayLabel =
    activeQualityLabel ??
    qualityOptions.find((q) => q.key === activeQuality)?.quality ??
    qualityOptions[0]?.quality ??
    fallbackQuality

  if (qualityOptions.length < 2) {
    if (!displayLabel) return null
    return (
      <span
        className="flex h-[22px] select-none items-center px-2 text-xs text-white/70"
        title="当前清晰度"
      >
        {displayLabel}
      </span>
    )
  }

  return (
    <PlayerMenu
      open={open}
      onOpenChange={setOpen}
      container={container ?? ctxContainer}
      contentClassName="min-w-20 max-w-60"
      trigger={
        <button type="button" aria-label="清晰度" className={className}>
          {displayLabel ?? "清晰度"}
        </button>
      }
    >
      {qualityOptions.map(({ key, quality }) => (
        <PlayerMenuItem
          key={key}
          size="sm"
          align="start"
          active={key === activeQuality}
          onSelect={() => {
            onQuality(key)
            setOpen(false)
          }}
        >
          {quality}
        </PlayerMenuItem>
      ))}
    </PlayerMenu>
  )
}
