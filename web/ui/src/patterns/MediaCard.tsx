/** 媒体卡片通用原语：封面回退、悬浮播放、直播状态徽标与计数/时长格式化。 */

import { useState, type ReactElement, type ReactNode } from "react";
import { cn } from "cn";
import { Play } from "lucide-react";
import { Badge } from "../components/ui/badge";

export function formatCompactCount(value: number): string {
  if (!Number.isFinite(value) || value < 0) return "0";
  if (value >= 10000) {
    return `${(value / 10000).toFixed(1).replace(/\.0$/, "")}万`;
  }
  return String(Math.round(value));
}

export function formatDuration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return "";
  const total = Math.floor(seconds);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (n: number): string => String(n).padStart(2, "0");
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`;
}

export function LiveStatusBadge({
  status,
  variant = "badge",
  className,
}: {
  status?: string;
  variant?: "badge" | "overlay";
  className?: string;
}): ReactElement | null {
  if (status !== "live" && status !== "offline") return null;
  if (variant === "overlay") {
    if (status !== "live") return null;
    return (
      <span
        className={cn(
          "inline-flex items-center gap-1 rounded-full bg-black/75 px-2 py-0.5 text-[10px] font-medium text-white backdrop-blur-xs",
          className,
        )}
      >
        <span className="size-1.5 animate-pulse rounded-full bg-red-500" />
        直播中
      </span>
    );
  }
  return status === "live" ? (
    <Badge
      className={cn(
        "gap-1 border-red-500/20 bg-red-500/15 text-red-600 hover:bg-red-500/15 dark:text-red-400",
        className,
      )}
    >
      <span className="size-1.5 animate-pulse rounded-full bg-current" />
      直播中
    </Badge>
  ) : (
    <Badge
      variant="outline"
      className={cn("text-muted-foreground", className)}
    >
      未开播
    </Badge>
  );
}

export function MediaCover({
  src,
  alt = "",
  fallbackText,
  accentColor,
  aspect = "video",
  liveStatus,
  durationSec,
  topLeft,
  topRight,
  showPlayOverlay = false,
  className,
}: {
  src?: string;
  alt?: string;
  fallbackText: string;
  accentColor?: string;
  aspect?: "video" | "square" | "portrait";
  liveStatus?: string;
  durationSec?: number;
  topLeft?: ReactNode;
  topRight?: ReactNode;
  showPlayOverlay?: boolean;
  className?: string;
}): ReactElement {
  const [failedSrc, setFailedSrc] = useState<string | null>(null);

  const showImage = src !== undefined && src !== "" && failedSrc !== src;
  const durationLabel =
    durationSec !== undefined ? formatDuration(durationSec) : "";
  const aspectCls =
    aspect === "video"
      ? "aspect-video"
      : aspect === "portrait"
        ? "aspect-[3/4]"
        : "aspect-square";

  return (
    <div
      className={cn(
        "relative overflow-hidden rounded-lg bg-accent ring-1 ring-border/50",
        aspectCls,
        className,
      )}
    >
      {showImage ? (
        <img
          src={src}
          alt={alt}
          loading="lazy"
          decoding="async"
          referrerPolicy="no-referrer"
          className="size-full object-cover transition-transform duration-300 group-hover:scale-[1.03]"
          onError={() => setFailedSrc(src)}
        />
      ) : (
        <div
          className="flex size-full items-center justify-center text-xl font-bold text-white/90"
          style={{
            background: accentColor
              ? `linear-gradient(135deg, ${accentColor}, color-mix(in oklab, ${accentColor} 65%, black))`
              : "var(--muted)",
          }}
        >
          {fallbackText.slice(0, 1)}
        </div>
      )}
      {liveStatus === "live" && topLeft !== undefined ? (
        <div className="absolute top-1.5 left-1.5 flex items-center gap-1.5">
          <LiveStatusBadge status="live" variant="overlay" />
          {topLeft}
        </div>
      ) : liveStatus === "live" ? (
        <LiveStatusBadge
          status="live"
          variant="overlay"
          className="absolute top-1.5 left-1.5"
        />
      ) : topLeft !== undefined ? (
        <div className="absolute top-1.5 left-1.5">{topLeft}</div>
      ) : null}
      {topRight !== undefined && (
        <div className="absolute top-1.5 right-1.5">{topRight}</div>
      )}
      {durationLabel !== "" && (
        <span className="absolute right-1.5 bottom-1.5 rounded bg-black/75 px-1.5 py-0.5 text-[10px] font-medium text-white tabular-nums backdrop-blur-xs">
          {durationLabel}
        </span>
      )}
      {showPlayOverlay && (
        <div className="pointer-events-none absolute inset-0 flex items-center justify-center bg-black/0 opacity-0 transition-all duration-200 group-hover:bg-black/25 group-hover:opacity-100">
          <span className="flex size-9 items-center justify-center rounded-full bg-black/70 text-white shadow-sm backdrop-blur-xs">
            <Play className="size-4 translate-x-0.5 fill-current" />
          </span>
        </div>
      )}
    </div>
  );
}
