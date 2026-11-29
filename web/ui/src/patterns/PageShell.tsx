/** 统一页面外壳（内置 Radix ScrollArea 与 Broadcast Studio 画布）、页头与分区标题栏。 */

import type { ReactElement, ReactNode } from "react";
import { cn } from "cn";
import { ScrollArea } from "../components/ui/scroll-area";

function StudioBackdrop({ accentColor }: { accentColor?: string }): ReactElement {
  return (
    <div
      aria-hidden="true"
      className="pointer-events-none absolute inset-0 -z-10 overflow-hidden"
    >
      <div className="studio-dot-grid absolute inset-x-0 top-0 h-96" />
      <div
        className="absolute -top-28 left-1/4 h-72 w-96 -translate-x-1/2 rounded-full blur-3xl"
        style={{
          backgroundColor: accentColor
            ? `color-mix(in oklab, ${accentColor} 16%, transparent)`
            : "color-mix(in oklab, var(--primary) 10%, transparent)",
        }}
      />
      <div className="absolute -top-20 right-1/5 h-64 w-80 rounded-full bg-sky-500/8 blur-3xl" />
    </div>
  );
}

export function PageShell({
  children,
  size = "default",
  accentColor,
  backdrop,
  className,
  innerClassName,
}: {
  children: ReactNode;
  size?: "narrow" | "default";
  accentColor?: string;
  backdrop?: ReactNode;
  className?: string;
  innerClassName?: string;
}): ReactElement {
  return (
    <ScrollArea className={cn("h-dvh w-full", className)}>
      <main className="relative min-h-dvh overflow-x-clip">
        {backdrop ?? <StudioBackdrop accentColor={accentColor} />}
        <div
          className={cn(
            "mx-auto flex w-full flex-col gap-6 px-6 py-6 sm:px-8 sm:py-7",
            size === "narrow" ? "max-w-3xl" : "max-w-5xl",
            innerClassName,
          )}
        >
          {children}
        </div>
      </main>
    </ScrollArea>
  );
}

export function PageHeader({
  icon,
  eyebrow,
  title,
  description,
  badge,
  actions,
  accentColor,
  className,
}: {
  icon?: ReactNode;
  eyebrow?: string;
  title: string;
  description?: string;
  badge?: ReactNode;
  actions?: ReactNode;
  accentColor?: string;
  className?: string;
}): ReactElement {
  const iconStyle = accentColor
    ? {
        backgroundColor: `color-mix(in oklab, ${accentColor} 14%, transparent)`,
        borderColor: `color-mix(in oklab, ${accentColor} 30%, transparent)`,
        color: accentColor,
      }
    : undefined;

  return (
    <header
      className={cn(
        "flex flex-wrap items-center justify-between gap-4 border-b border-border/60 pb-5",
        className,
      )}
    >
      <div className="flex min-w-0 items-center gap-4">
        {icon !== undefined && (
          <span
            style={iconStyle}
            className="flex size-12 shrink-0 items-center justify-center rounded-2xl border border-border/80 bg-card/90 text-primary shadow-xs backdrop-blur-xs"
          >
            {icon}
          </span>
        )}
        <div className="min-w-0 space-y-1">
          {eyebrow !== undefined && eyebrow !== "" && (
            <p className="text-[11px] font-semibold tracking-wider text-primary uppercase">
              {eyebrow}
            </p>
          )}
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="truncate text-2xl font-bold tracking-tight">{title}</h1>
            {badge}
          </div>
          {description !== undefined && description !== "" && (
            <p className="text-xs leading-relaxed text-muted-foreground">
              {description}
            </p>
          )}
        </div>
      </div>
      {actions !== undefined && (
        <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>
      )}
    </header>
  );
}

export function SectionHeader({
  icon,
  eyebrow,
  title,
  description,
  count,
  meta,
  action,
  className,
}: {
  icon?: ReactNode;
  eyebrow?: string;
  title: string;
  description?: string;
  count?: ReactNode;
  meta?: ReactNode;
  action?: ReactNode;
  className?: string;
}): ReactElement {
  return (
    <div className={cn("flex flex-wrap items-end justify-between gap-2", className)}>
      <div className="min-w-0 space-y-0.5">
        {eyebrow !== undefined && eyebrow !== "" && (
          <p className="text-[11px] font-semibold tracking-wider text-primary uppercase">
            {eyebrow}
          </p>
        )}
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          {icon !== undefined && (
            <span className="flex shrink-0 items-center text-muted-foreground">
              {icon}
            </span>
          )}
          <h2 className="text-base font-semibold tracking-tight">{title}</h2>
          {count !== undefined && (
            <span className="inline-flex items-center rounded-full bg-secondary px-2 py-0.5 text-[11px] font-medium text-secondary-foreground tabular-nums">
              {count}
            </span>
          )}
          {description !== undefined && description !== "" && (
            <span className="text-xs text-muted-foreground">{description}</span>
          )}
        </div>
      </div>
      {(meta !== undefined || action !== undefined) && (
        <div className="flex shrink-0 items-center gap-2 text-xs text-muted-foreground tabular-nums">
          {meta}
          {action}
        </div>
      )}
    </div>
  );
}
