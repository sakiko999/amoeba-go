/** 平台筛选芯片、分段切换器与胶囊筛选组。 */

import type { CSSProperties, ReactElement, ReactNode } from "react";
import { cn } from "cn";
import { Check } from "lucide-react";
import {
  PlatformIcon,
  platformName,
  platformThemeColors,
} from "platform-icons";

export interface PlatformFilterItem {
  namespace: string;
  label?: string;
  accentColor?: string;
}

export interface SegmentedOption<T extends string = string> {
  id: T;
  label: ReactNode;
  count?: ReactNode;
}

export interface FilterPillOption<T extends string = string> {
  id: T;
  label: ReactNode;
  icon?: ReactNode;
  count?: ReactNode;
  hasError?: boolean;
  title?: string;
}

const CHIP_INACTIVE_CLS =
  "border-border bg-card/85 text-muted-foreground hover:border-foreground/30 hover:bg-accent/80 hover:text-foreground dark:border-white/12 dark:bg-white/[0.04] dark:hover:border-white/25 dark:hover:bg-white/[0.09] dark:hover:text-foreground";

export function PlatformFilterChips({
  items,
  value,
  onChange,
  allLabel = "全部平台",
  showAll = true,
  showCheck = true,
  size = "default",
  ariaLabel = "平台筛选",
  testIdPrefix,
  className,
}: {
  items: readonly PlatformFilterItem[];
  value: string | null;
  onChange: (namespace: string | null) => void;
  allLabel?: string;
  showAll?: boolean;
  showCheck?: boolean;
  size?: "default" | "sm";
  ariaLabel?: string;
  testIdPrefix?: string;
  className?: string;
}): ReactElement {
  const padCls = size === "sm" ? "px-2.5 py-1" : "px-3 py-1";

  return (
    <fieldset
      aria-label={ariaLabel}
      className={cn("m-0 flex min-w-0 flex-wrap gap-1.5 border-0 p-0", className)}
    >
      {showAll && (
        <PlatformChipButton
          active={value === null}
          namespace="all"
          label={allLabel}
          showIcon={false}
          showCheck={showCheck}
          padCls={padCls}
          testId={testIdPrefix !== undefined ? `${testIdPrefix}-all` : undefined}
          onClick={() => onChange(null)}
        />
      )}
      {items.map((item) => (
        <PlatformChipButton
          key={item.namespace}
          active={value === item.namespace}
          namespace={item.namespace}
          label={platformName(item.namespace, item.label)}
          accentColor={item.accentColor}
          showIcon
          showCheck={showCheck}
          padCls={padCls}
          testId={
            testIdPrefix !== undefined ? `${testIdPrefix}-${item.namespace}` : undefined
          }
          onClick={() => onChange(item.namespace)}
        />
      ))}
    </fieldset>
  );
}

function PlatformChipButton({
  active,
  namespace,
  label,
  accentColor,
  showIcon,
  showCheck,
  padCls,
  testId,
  onClick,
}: {
  active: boolean;
  namespace: string;
  label: string;
  accentColor?: string;
  showIcon: boolean;
  showCheck: boolean;
  padCls: string;
  testId?: string;
  onClick: () => void;
}): ReactElement {
  const accent =
    namespace !== "all" ? platformThemeColors(namespace, accentColor) : undefined;
  const activeStyle: CSSProperties | undefined =
    active && accent !== undefined
      ? ({
          "--chip-accent-light": accent.light,
          "--chip-accent-dark": accent.dark,
        } as CSSProperties)
      : undefined;

  return (
    <button
      type="button"
      data-testid={testId}
      aria-pressed={active}
      style={activeStyle}
      onClick={onClick}
      className={cn(
        "platform-chip inline-flex cursor-pointer items-center gap-1.5 rounded-full border text-xs transition-all select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary",
        padCls,
        active ? "font-semibold text-foreground" : CHIP_INACTIVE_CLS,
      )}
    >
      {showIcon && <PlatformIcon namespace={namespace} />}
      <span>{label}</span>
      {showCheck && active ? (
        <Check
          className="platform-chip-check size-3 shrink-0"
          strokeWidth={2.5}
          aria-hidden="true"
        />
      ) : null}
    </button>
  );
}

export function SegmentedControl<T extends string>({
  options,
  value,
  onChange,
  ariaLabel,
  className,
}: {
  options: readonly SegmentedOption<T>[];
  value: T;
  onChange: (value: T) => void;
  ariaLabel: string;
  className?: string;
}): ReactElement {
  return (
    <fieldset
      aria-label={ariaLabel}
      className={cn(
        "m-0 inline-flex items-center gap-1 rounded-xl border border-border/80 bg-card/80 p-1 shadow-2xs",
        className,
      )}
    >
      {options.map((opt) => {
        const active = value === opt.id;
        return (
          <button
            key={opt.id}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(opt.id)}
            className={cn(
              "inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3 py-1 text-xs font-medium transition-all focus-visible:outline-2 focus-visible:outline-primary",
              active
                ? "bg-primary text-primary-foreground shadow-xs"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            <span>{opt.label}</span>
            {opt.count !== undefined && (
              <span className="text-[11px] opacity-75 tabular-nums">{opt.count}</span>
            )}
          </button>
        );
      })}
    </fieldset>
  );
}

export function FilterPillGroup<T extends string>({
  options,
  value,
  onChange,
  ariaLabel,
  size = "default",
  className,
}: {
  options: readonly FilterPillOption<T>[];
  value: T;
  onChange: (value: T) => void;
  ariaLabel: string;
  size?: "default" | "sm";
  className?: string;
}): ReactElement {
  const padCls = size === "sm" ? "px-2.5 py-1" : "px-3 py-1";

  return (
    <fieldset
      aria-label={ariaLabel}
      className={cn("m-0 flex flex-wrap items-center gap-1.5 border-0 p-0", className)}
    >
      {options.map((opt) => {
        const active = value === opt.id;
        return (
          <button
            key={opt.id}
            type="button"
            aria-pressed={active}
            title={opt.title}
            onClick={() => onChange(opt.id)}
            className={cn(
              "inline-flex cursor-pointer items-center gap-1 rounded-full border text-xs transition-colors focus-visible:outline-2 focus-visible:outline-primary",
              padCls,
              active
                ? "border-primary/50 bg-primary/12 font-semibold text-foreground"
                : "border-border/80 bg-card/80 text-muted-foreground hover:text-foreground",
            )}
          >
            {opt.icon}
            <span className="max-w-28 truncate">{opt.label}</span>
            {opt.hasError ? (
              <span className="size-1.5 rounded-full bg-destructive" aria-hidden="true" />
            ) : opt.count !== undefined ? (
              <span className="text-[11px] opacity-75 tabular-nums">{opt.count}</span>
            ) : null}
          </button>
        );
      })}
    </fieldset>
  );
}
