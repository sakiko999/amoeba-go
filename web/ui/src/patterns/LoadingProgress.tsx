/** 语义化原生进度条（支持确定态/不定态与礼貌状态播报）与骨架网格。 */

import { useId, type CSSProperties, type ReactElement } from "react";
import { cn } from "cn";
import { Skeleton } from "../components/ui/skeleton";

export function ProgressBar({
  label,
  value,
  max = 100,
  detail,
  statusText,
  accentColor,
  className,
}: {
  label: string;
  value?: number;
  max?: number;
  detail?: string;
  statusText?: string;
  accentColor?: string;
  className?: string;
}): ReactElement {
  const labelId = useId();
  const isDeterminate = value !== undefined && Number.isFinite(value);
  const safeMax = max > 0 ? max : 100;
  const clampedValue = isDeterminate
    ? Math.max(0, Math.min(safeMax, value))
    : undefined;

  const style = accentColor
    ? ({ "--progress-bar-fill": accentColor } as CSSProperties)
    : undefined;

  return (
    <div className={cn("flex flex-col gap-1.5", className)}>
      <div className="flex items-center justify-between gap-2 text-xs">
        <span id={labelId} className="font-medium text-foreground">
          {label}
        </span>
        {detail !== undefined && detail !== "" && (
          <span className="text-muted-foreground tabular-nums">{detail}</span>
        )}
      </div>
      <progress
        aria-labelledby={labelId}
        max={safeMax}
        value={clampedValue}
        style={style}
        className="ui-progress"
      />
      {statusText !== undefined && statusText !== "" && (
        <p role="status" aria-live="polite" className="sr-only">
          {statusText}
        </p>
      )}
    </div>
  );
}

export function CardGridSkeleton({
  count = 6,
  columns = 3,
  itemHeightClass = "h-28",
  className,
}: {
  count?: number;
  columns?: 2 | 3;
  itemHeightClass?: string;
  className?: string;
}): ReactElement {
  const gridCls =
    columns === 2
      ? "grid gap-3 md:grid-cols-2"
      : "grid gap-4 sm:grid-cols-2 lg:grid-cols-3";

  const keys = Array.from({ length: count }, (_, i) => `skel-${count}-${i}`);

  return (
    <div className={cn(gridCls, className)} aria-hidden="true">
      {keys.map((key) => (
        <Skeleton
          key={key}
          className={cn("w-full rounded-xl", itemHeightClass)}
        />
      ))}
    </div>
  );
}
