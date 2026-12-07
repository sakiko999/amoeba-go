/**
 * 平台视觉共享包：品牌图标 / 主题色 / 名称。
 *
 * 单色品牌图形来自 simple-icons；虎牙/斗鱼/抖音没有可用的开源图形，
 * 使用各站 favicon（生成到 favicons.ts）。图标均为装饰性，可读名称由相邻文字承担。
 */

import type { ReactElement, ReactNode } from "react";
import {
  siApplepodcasts,
  siBilibili,
  siDouban,
  siSinaweibo,
  siTwitch,
  siXiaohongshu,
  siYoutube,
} from "simple-icons";
import { DOUYIN_PNG, DOUYU_PNG, HUYA_PNG } from "./favicons";

export interface PlatformVisual {
  label: string;
  color: string;
  icon?: ReactNode;
  img?: string;
}

const PLATFORMS: Record<string, PlatformVisual> = {
  apple: brand("Apple Podcasts", siApplepodcasts),
  bili: brand("B站", siBilibili),
  douban: brand("豆瓣", siDouban),
  douyin: favicon("抖音", "#161823", DOUYIN_PNG),
  douyu: favicon("斗鱼", "#ff5e23", DOUYU_PNG),
  huya: favicon("虎牙", "#ff8d28", HUYA_PNG),
  twitch: brand("Twitch", siTwitch),
  weibo: brand("微博", siSinaweibo),
  xhs: brand("小红书", siXiaohongshu),
  youtube: brand("YouTube", siYoutube),
};

const FALLBACK_COLOR = "#7aa2f7";

export function PlatformIcon({
  namespace,
}: {
  namespace: string;
}): ReactElement {
  const visual = PLATFORMS[namespace];
  if (visual?.img !== undefined) {
    return (
      <img
        src={visual.img}
        alt=""
        aria-hidden="true"
        draggable={false}
        width={16}
        height={16}
        style={{ objectFit: "contain", flexShrink: 0, borderRadius: 3 }}
      />
    );
  }
  return (
    <svg
      viewBox="0 0 24 24"
      aria-hidden="true"
      focusable="false"
      width={16}
      height={16}
      style={{ flexShrink: 0 }}
    >
      {visual?.icon ?? <circle cx="12" cy="12" r="10" fill="currentColor" />}
    </svg>
  );
}

export function platformColor(namespace: string): string {
  return PLATFORMS[namespace]?.color ?? FALLBACK_COLOR;
}

export function relativeLuminance(hex: string): number | null {
  const trimmed = hex.trim();
  const long = /^#([0-9a-f]{6})$/i.exec(trimmed);
  const short = /^#([0-9a-f]{3})$/i.exec(trimmed);
  const raw =
    long?.[1] ??
    (short?.[1] !== undefined ? short[1].replace(/./g, (c) => `${c}${c}`) : undefined);
  if (raw === undefined) return null;
  const n = Number.parseInt(raw, 16);
  const [r = 0, g = 0, b = 0] = [(n >> 16) & 255, (n >> 8) & 255, n & 255].map((v) => {
    const c = v / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

export function platformThemeColors(
  namespace: string,
  baseColor?: string,
): { light: string; dark: string } {
  if (namespace === "douyin") {
    return { light: "#161823", dark: "#fe2c55" };
  }
  const color =
    baseColor !== undefined && baseColor !== "" ? baseColor : platformColor(namespace);
  const lum = relativeLuminance(color);
  if (lum !== null && lum < 0.08) {
    return { light: color, dark: "var(--primary)" };
  }
  if (lum !== null && lum > 0.82) {
    return { light: "var(--primary)", dark: color };
  }
  return { light: color, dark: color };
}

export function platformCssColor(namespace: string, baseColor?: string): string {
  const { light, dark } = platformThemeColors(namespace, baseColor);
  return light === dark ? light : `light-dark(${light}, ${dark})`;
}

export function resolvePlatformColor(
  namespace: string,
  isDark?: boolean,
  baseColor?: string,
): string {
  const { light, dark } = platformThemeColors(namespace, baseColor);
  const darkMode =
    isDark ??
    (typeof document !== "undefined" &&
      document.documentElement.classList.contains("dark"));
  return darkMode ? dark : light;
}

export function platformName(namespace: string, label?: string): string {
  return label !== undefined && label !== ""
    ? label
    : PLATFORMS[namespace]?.label ?? namespace;
}

function brand(
  label: string,
  icon: { hex: string; path: string; title: string },
): PlatformVisual {
  const color = `#${icon.hex}`;
  return {
    label,
    color,
    icon: <path d={icon.path} fill={color} />,
  };
}

function favicon(label: string, color: string, img: string): PlatformVisual {
  return { label, color, img };
}
