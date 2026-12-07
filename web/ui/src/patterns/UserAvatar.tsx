/** 统一用户头像原语：防盗链策略、图片失败自动回退到首字渐变圆圈。 */

import { useState, type ReactElement } from "react";
import { cn } from "cn";

export type UserAvatarSize = "xs" | "sm" | "md" | "lg" | "xl";
export type UserAvatarRingTone = "default" | "live" | "background";

const SIZE_CLS: Record<UserAvatarSize, string> = {
  xs: "size-5 text-[10px] font-semibold",
  sm: "size-8 text-xs font-semibold",
  md: "size-9 text-xs font-semibold",
  lg: "size-11 text-sm font-bold",
  xl: "size-20 text-2xl font-bold",
};

const RING_CLS: Record<UserAvatarRingTone, string> = {
  default: "ring-1 ring-border/70",
  live: "ring-2 ring-red-500/70",
  background: "ring-2 ring-background shadow-md",
};

export function UserAvatar({
  src,
  name,
  fallbackText,
  accentColor,
  size = "sm",
  ringTone = "default",
  alt = "",
  className,
}: {
  src?: string;
  name?: string;
  fallbackText?: string;
  accentColor?: string;
  size?: UserAvatarSize;
  ringTone?: UserAvatarRingTone;
  alt?: string;
  className?: string;
}): ReactElement {
  const [failedSrc, setFailedSrc] = useState<string | null>(null);
  const showImage = src !== undefined && src !== "" && failedSrc !== src;
  const initialSource = name !== undefined && name !== "" ? name : (fallbackText ?? "?");

  const fallbackBg =
    accentColor !== undefined && accentColor !== ""
      ? `linear-gradient(135deg, ${accentColor}, color-mix(in oklab, ${accentColor} 68%, black))`
      : "var(--muted)";

  return (
    <span
      className={cn(
        "flex shrink-0 items-center justify-center overflow-hidden rounded-full text-white/95 select-none",
        SIZE_CLS[size],
        RING_CLS[ringTone],
        showImage ? "bg-accent" : "",
        className,
      )}
      style={showImage ? undefined : { background: fallbackBg }}
    >
      {showImage ? (
        <img
          src={src}
          alt={alt}
          loading="lazy"
          decoding="async"
          referrerPolicy="no-referrer"
          className="size-full object-cover"
          onError={() => setFailedSrc(src)}
        />
      ) : (
        <span className={accentColor ? "text-white/95" : "text-foreground/80"}>
          {initialSource.slice(0, 1)}
        </span>
      )}
    </span>
  );
}
