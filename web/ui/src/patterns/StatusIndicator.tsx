/** 统一顶部脉冲状态胶囊与语义化状态徽标。 */

import type { ReactElement, ReactNode } from "react";
import { cn } from "cn";
import { Badge } from "../components/ui/badge";
import { LiveStatusBadge } from "./MediaCard";

export type StatusPillTone = "online" | "live" | "warning" | "idle";
export type StatusBadgeTone = "success" | "warning" | "neutral" | "live" | "offline";

const PILL_DOT_CLS: Record<StatusPillTone, string> = {
  online: "bg-emerald-500",
  live: "bg-red-500",
  warning: "bg-amber-500",
  idle: "bg-muted-foreground/50",
};

export function StatusPill({
  tone = "online",
  pulse = true,
  children,
  className,
}: {
  tone?: StatusPillTone;
  pulse?: boolean;
  children: ReactNode;
  className?: string;
}): ReactElement {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-2 rounded-full border border-border/70 bg-card/80 px-3 py-1 text-xs font-medium text-foreground shadow-2xs backdrop-blur-xs",
        className,
      )}
    >
      <span
        className={cn(
          "size-2 shrink-0 rounded-full",
          PILL_DOT_CLS[tone],
          pulse && tone !== "idle" ? "animate-pulse" : "",
        )}
      />
      {children}
    </span>
  );
}

export function StatusBadge({
  tone = "neutral",
  label,
  pulse = false,
  className,
}: {
  tone?: StatusBadgeTone;
  label?: string;
  pulse?: boolean;
  className?: string;
}): ReactElement {
  if (tone === "live" || tone === "offline") {
    if (label === undefined) {
      return <LiveStatusBadge status={tone} className={className} />;
    }
    return tone === "live" ? (
      <Badge
        className={cn(
          "gap-1 border-red-500/20 bg-red-500/15 text-red-600 hover:bg-red-500/15 dark:text-red-400",
          className,
        )}
      >
        <span className="size-1.5 animate-pulse rounded-full bg-current" />
        {label}
      </Badge>
    ) : (
      <Badge variant="outline" className={cn("text-muted-foreground", className)}>
        {label}
      </Badge>
    );
  }

  if (tone === "success") {
    return (
      <Badge
        className={cn(
          "gap-1 border-emerald-500/20 bg-emerald-500/15 text-emerald-600 hover:bg-emerald-500/15 dark:text-emerald-400",
          className,
        )}
      >
        <span
          className={cn("size-1.5 rounded-full bg-current", pulse ? "animate-pulse" : "")}
        />
        {label ?? "已就绪"}
      </Badge>
    );
  }

  if (tone === "warning") {
    return (
      <Badge
        className={cn(
          "gap-1 border-amber-500/25 bg-amber-500/15 text-amber-600 hover:bg-amber-500/15 dark:text-amber-400",
          className,
        )}
      >
        {label ?? "注意"}
      </Badge>
    );
  }

  return (
    <Badge variant="outline" className={cn("text-muted-foreground", className)}>
      {label ?? "默认"}
    </Badge>
  );
}
