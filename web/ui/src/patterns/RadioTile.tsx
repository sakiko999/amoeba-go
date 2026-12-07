/** 统一单选卡片瓷砖与预设配置卡片，消除设置类分区的重复样板代码。 */

import type { ReactElement, ReactNode } from "react";
import { cn } from "cn";
import { Label } from "../components/ui/label";
import { RadioGroup, RadioGroupItem } from "../components/ui/radio-group";

export interface PresetOption<T extends string | number = number> {
  value: T;
  label: string;
  isDefault?: boolean;
}

export function RadioTile({
  id,
  value,
  label,
  icon,
  isDefault,
  className,
}: {
  id: string;
  value: string;
  label: ReactNode;
  icon?: ReactNode;
  isDefault?: boolean;
  className?: string;
}): ReactElement {
  return (
    <Label
      htmlFor={id}
      className={cn(
        "flex cursor-pointer items-center justify-between gap-2 rounded-xl border border-border/70 bg-background/60 px-3 py-2 text-xs font-medium text-muted-foreground transition-colors hover:border-border hover:bg-background/90 has-[[data-state=checked]]:border-primary/50 has-[[data-state=checked]]:bg-primary/10 has-[[data-state=checked]]:text-foreground has-[[data-disabled]]:cursor-not-allowed has-[[data-disabled]]:opacity-65",
        className,
      )}
    >
      <span className="flex min-w-0 items-center gap-2">
        <RadioGroupItem id={id} value={value} />
        {icon}
        <span className="truncate tabular-nums">{label}</span>
      </span>
      {isDefault === true && (
        <span className="shrink-0 text-[11px] font-normal text-muted-foreground/80">
          默认
        </span>
      )}
    </Label>
  );
}

export function PresetRadioCard<T extends string | number>({
  idPrefix,
  legend,
  description,
  value,
  options,
  disabled = false,
  columns = 2,
  onChange,
  className,
}: {
  idPrefix: string;
  legend: string;
  description: string;
  value: T;
  options: readonly PresetOption<T>[];
  disabled?: boolean;
  columns?: 1 | 2;
  onChange: (value: T) => void;
  className?: string;
}): ReactElement {
  const descId = `${idPrefix}-desc`;
  const effectiveValue = options.some((o) => o.value === value) ? String(value) : "";

  return (
    <div
      className={cn(
        "flex flex-col rounded-2xl border border-border/80 bg-card/90 p-5 shadow-xs",
        className,
      )}
    >
      <fieldset className="m-0 min-w-0 flex-1 border-0 p-0">
        <legend className="text-sm font-semibold text-foreground">{legend}</legend>
        <p id={descId} className="mt-1 text-xs leading-relaxed text-muted-foreground">
          {description}
        </p>
        <RadioGroup
          value={effectiveValue}
          disabled={disabled}
          aria-describedby={descId}
          onValueChange={(next) => {
            const matched = options.find((o) => String(o.value) === next);
            if (matched !== undefined) onChange(matched.value);
          }}
          className={cn(
            "mt-3.5 gap-2.5",
            columns === 1 ? "grid-cols-1" : "grid-cols-2",
          )}
        >
          {options.map((opt) => (
            <RadioTile
              key={String(opt.value)}
              id={`${idPrefix}-${String(opt.value)}`}
              value={String(opt.value)}
              label={opt.label}
              isDefault={opt.isDefault}
            />
          ))}
        </RadioGroup>
      </fieldset>
    </div>
  );
}
