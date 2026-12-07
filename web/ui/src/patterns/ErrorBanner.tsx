/** 统一错误提示横幅与空态卡片。 */

import type { ReactElement, ReactNode } from "react";
import { cn } from "cn";
import { AlertCircle, RotateCcw } from "lucide-react";
import { Button } from "../components/ui/button";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "../components/ui/empty";

export function ErrorBanner({
  title,
  message,
  onRetry,
  retryLabel = "重试",
  className,
}: {
  title?: string;
  message: string;
  onRetry?: () => void;
  retryLabel?: string;
  className?: string;
}): ReactElement {
  return (
    <div
      role="alert"
      className={cn(
        "flex flex-wrap items-center gap-3 rounded-xl border border-destructive/25 bg-destructive/10 px-4 py-3 text-xs text-destructive",
        className,
      )}
    >
      <AlertCircle className="size-4 shrink-0" />
      <div className="min-w-0 flex-1 space-y-0.5">
        {title !== undefined && title !== "" && (
          <p className="font-semibold">{title}</p>
        )}
        <p className="leading-relaxed opacity-90">{message}</p>
      </div>
      {onRetry !== undefined && (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-7 shrink-0 border-destructive/30 bg-background/60 px-2.5 text-xs text-destructive hover:bg-destructive/15 hover:text-destructive"
          onClick={onRetry}
        >
          <RotateCcw className="size-3" />
          {retryLabel}
        </Button>
      )}
    </div>
  );
}

export function EmptyState({
  icon,
  title,
  description,
  action,
  variant = "default",
  className,
}: {
  icon?: ReactNode;
  title: string;
  description?: string;
  action?: ReactNode;
  variant?: "default" | "compact";
  className?: string;
}): ReactElement {
  const isCompact = variant === "compact";
  return (
    <Empty
      className={cn(
        isCompact
          ? "gap-3 rounded-2xl border border-dashed border-border/80 bg-card/40 px-5 py-6 md:p-6"
          : "border border-border/70 bg-card/40",
        className,
      )}
    >
      <EmptyHeader>
        {icon !== undefined && (
          <EmptyMedia
            variant="icon"
            className={isCompact ? "size-9 rounded-xl" : undefined}
          >
            {icon}
          </EmptyMedia>
        )}
        <EmptyTitle className={isCompact ? "text-sm font-medium" : "text-base"}>
          {title}
        </EmptyTitle>
        {description !== undefined && description !== "" && (
          <EmptyDescription className="text-xs">{description}</EmptyDescription>
        )}
      </EmptyHeader>
      {action !== undefined && <EmptyContent>{action}</EmptyContent>}
    </Empty>
  );
}
