/** 平台选择 chips：「全部」+ Search.Sources 发现的各平台；选中带品牌微底色。 */

import type { CSSProperties, ReactElement } from "react";
import { Check } from "lucide-react";
import { PlatformIcon, platformColor } from "platform-icons";
import type { Source } from "./api";
import { platformName } from "./platforms";

interface PlatformChipsProps {
  sources: Source[];
  selected: string | null; // null = 全部
  onSelect: (namespace: string | null) => void;
}

function relativeLuminance(hex: string): number | null {
  const m = /^#([0-9a-f]{6})$/i.exec(hex.trim());
  const raw = m?.[1];
  if (raw === undefined) return null;
  const n = Number.parseInt(raw, 16);
  const [r = 0, g = 0, b = 0] = [(n >> 16) & 255, (n >> 8) & 255, n & 255].map((v) => {
    const c = v / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function resolveChipAccent(
  namespace: string,
  accentColor?: string,
): { light: string; dark: string } | undefined {
  if (!accentColor) return undefined;
  // 抖音品牌主色 #161823 在深色背景上会隐形，暗色下改用其霓虹洋红视觉色。
  if (namespace === "douyin") {
    return { light: "#161823", dark: "#fe2c55" };
  }
  const lum = relativeLuminance(accentColor);
  if (lum !== null && lum < 0.08) {
    return { light: accentColor, dark: "var(--primary)" };
  }
  if (lum !== null && lum > 0.82) {
    return { light: "var(--primary)", dark: accentColor };
  }
  return { light: accentColor, dark: accentColor };
}

function Chip({
  active,
  namespace,
  label,
  accentColor,
  onClick,
  testId,
}: {
  active: boolean;
  namespace: string;
  label: string;
  accentColor?: string;
  onClick: () => void;
  testId?: string;
}): ReactElement {
  const accent = resolveChipAccent(namespace, accentColor);
  const activeStyle: CSSProperties | undefined =
    active && accent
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
      className={`platform-chip inline-flex cursor-pointer items-center gap-1.5 rounded-full border px-3 py-1 text-xs transition-all select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary ${
        active
          ? "font-semibold text-foreground"
          : "border-border bg-card/85 text-muted-foreground hover:border-foreground/30 hover:bg-accent/80 hover:text-foreground dark:border-white/12 dark:bg-white/[0.04] dark:hover:border-white/25 dark:hover:bg-white/[0.09] dark:hover:text-foreground"
      }`}
    >
      <PlatformIcon namespace={namespace} />
      <span>{label}</span>
      {active ? (
        <Check className="platform-chip-check size-3 shrink-0" strokeWidth={2.5} aria-hidden="true" />
      ) : null}
    </button>
  );
}

export function PlatformChips({
  sources,
  selected,
  onSelect,
}: PlatformChipsProps): ReactElement {
  return (
    <fieldset className="m-0 flex min-w-0 flex-wrap gap-1.5 border-0 p-0" aria-label="平台筛选">
      <Chip
        active={selected === null}
        namespace="all"
        label="全部平台"
        onClick={() => onSelect(null)}
      />
      {sources.map((src) => (
        <Chip
          key={src.namespace}
          testId={`chip-${src.namespace}`}
          active={selected === src.namespace}
          namespace={src.namespace}
          accentColor={platformColor(src.namespace)}
          label={platformName(src.namespace, src.label)}
          onClick={() => onSelect(src.namespace)}
        />
      ))}
    </fieldset>
  );
}
