/** 设置页宿主桥接（Go 侧 components/service-settings）。 */

export type ThemeMode = "dark" | "light";
export type FetchMode = "http" | "browser";

export interface BrowserSettings {
  maxInstances: number;
  warmTtlSec: number;
  sessionIdleTtlSec: number;
  maxSessions: number;
}

export interface BrowserRuntimeStatus {
  running: number;
  warm: number;
}

export interface CacheSettings {
  feedTtlMin: number;
  detailTtlDays: number;
}

export interface CacheStats {
  totalEntries: number;
  feedEntries: number;
  detailEntries: number;
  kvEntries: number;
  sizeBytes: number;
}

export interface PlatformOption {
  id: string;
  label: string;
  fetchMode: FetchMode;
  supportedModes: FetchMode[];
  scope: string;
  note: string;
}

export interface SettingsSnapshot {
  theme: ThemeMode;
  anonymous: boolean;
  browser: BrowserSettings;
  browserStatus: BrowserRuntimeStatus;
  cache: CacheSettings;
  cacheStatus: CacheStats;
  platforms: PlatformOption[];
}

export interface UpdateSettingsParams {
  theme?: ThemeMode;
  anonymous?: boolean;
  browser?: BrowserSettings;
  cache?: CacheSettings;
  platformModes?: Record<string, FetchMode>;
}

export function errText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

function bridge(): NonNullable<Window["mygo"]> {
  if (window.mygo === undefined) {
    throw new Error("window.mygo 未注入（页面不是 trusted page？）");
  }
  return window.mygo;
}

export async function getSettings(): Promise<SettingsSnapshot> {
  return (await bridge().call("Settings.Get")) as SettingsSnapshot;
}

export async function updateSettings(params: UpdateSettingsParams): Promise<SettingsSnapshot> {
  return (await bridge().call("Settings.Update", params)) as SettingsSnapshot;
}

export async function resetSettings(): Promise<SettingsSnapshot> {
  return (await bridge().call("Settings.Reset")) as SettingsSnapshot;
}

export async function stopBrowsers(): Promise<SettingsSnapshot> {
  return (await bridge().call("Settings.StopBrowsers")) as SettingsSnapshot;
}

export async function clearCache(): Promise<SettingsSnapshot> {
  return (await bridge().call("Settings.ClearCache")) as SettingsSnapshot;
}
