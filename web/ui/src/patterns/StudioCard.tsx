/** Broadcast Studio 卡片容器、右上角径向品牌光晕与半透明品牌图标盒。 */

import type { HTMLAttributes, ReactElement, ReactNode } from "react";
import { cn } from "cn";

export type BrandGlowSize = "sm" | "md" | "lg";
export type BrandIconBoxSize = "sm" | "md" | "lg" | "xl";

const GLOW_SIZE_CLS: Record<BrandGlowSize, string> = {
  sm: "-top-10 -right-10 size-24 opacity-15 group-hover:opacity-30",
  md: "-top-12 -right-12 size-32 opacity-15 group-hover:opacity-35",
  lg: "-top-14 -right-14 size-40 opacity-20 group-hover:opacity-35",
};

const ICON_BOX_SIZE_CLS: Record<BrandIconBoxSize, string> = {
  sm: "size-8 rounded-xl",
  md: "size-9 rounded-xl",
  lg: "size-11 rounded-2xl shadow-2xs",
  xl: "size-12 rounded-2xl shadow-xs backdrop-blur-xs",
};

export function BrandGlow({
  accentColor,
  size = "md",
  className,
}: {
  accentColor?: string;
  size?: BrandGlowSize;
  className?: string;
}): ReactElement {
  return (
    <div
      aria-hidden="true"
      className={cn(
        "pointer-events-none absolute rounded-full blur-2xl transition-opacity duration-300",
        GLOW_SIZE_CLS[size],
        className,
      )}
      style={{
        background: `radial-gradient(circle, ${accentColor ?? "var(--primary)"}, transparent 70%)`,
      }}
    />
  );
}

export function BrandIconBox({
  children,
  accentColor,
  size = "md",
  className,
}: {
  children: ReactNode;
  accentColor?: string;
  size?: BrandIconBoxSize;
  className?: string;
}): ReactElement {
  const style =
    accentColor !== undefined && accentColor !== ""
      ? {
          backgroundColor: `color-mix(in oklab, ${accentColor} 14%, transparent)`,
          borderColor: `color-mix(in oklab, ${accentColor} 30%, transparent)`,
          color: accentColor,
        }
      : undefined;

  return (
    <span
      style={style}
      className={cn(
        "flex shrink-0 items-center justify-center border",
        ICON_BOX_SIZE_CLS[size],
        style === undefined ? "border-border/80 bg-card/90 text-primary" : "",
        className,
      )}
    >
      {children}
    </span>
  );
}

export function StudioCard({
  as = "article",
  children,
  accentColor,
  glow = false,
  glowSize = "md",
  interactive = false,
  tone = "default",
  className,
  ...props
}: HTMLAttributes<HTMLElement> & {
  as?: "article" | "div";
  accentColor?: string;
  glow?: boolean;
  glowSize?: BrandGlowSize;
  interactive?: boolean;
  tone?: "default" | "live";
}): ReactElement {
  const Tag = as;
  return (
    <Tag
      className={cn(
        "group relative overflow-hidden rounded-2xl border bg-card/90 shadow-xs transition-all",
        tone === "live" ? "border-red-500/35" : "border-border/80",
        interactive
          ? "hover:-translate-y-0.5 hover:border-border hover:shadow-md focus-within:border-primary focus-within:ring-2 focus-within:ring-ring/40"
          : "",
        className,
      )}
      {...props}
    >
      {glow && <BrandGlow accentColor={accentColor} size={glowSize} />}
      {children}
    </Tag>
  );
}
