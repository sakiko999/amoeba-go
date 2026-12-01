/** 设置子页面：全局偏好与各子组件设置，实时生效并持久化。 */

import { useCallback, useEffect, useState, type ReactElement } from "react";
import { Button, CardGridSkeleton, ErrorBanner, PageHeader, PageShell, ProgressBar } from "@demo/ui";
import { CheckCircle2, RotateCcw, Settings } from "lucide-react";
import { CacheSection } from "./CacheSection";
import { ComponentsSection } from "./ComponentsSection";
import { GlobalSection } from "./GlobalSection";
import {
  clearCache,
  errText,
  getSettings,
  resetSettings,
  stopBrowsers,
  updateSettings,
  type BrowserSettings,
  type CacheSettings,
  type FetchMode,
  type SettingsSnapshot,
  type ThemeMode,
  type UpdateSettingsParams,
} from "./host";

export function App(): ReactElement {
  const [snap, setSnap] = useState<SettingsSnapshot | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [statusMessage, setStatusMessage] = useState<string>("");

  const load = useCallback(async () => {
    try {
      const next = await getSettings();
      setSnap(next);
    } catch (e) {
      setError(errText(e));
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const applyUpdate = async (params: UpdateSettingsParams, notice: string) => {
    setBusy(true);
    setError(null);
    try {
      const next = await updateSettings(params);
      setSnap(next);
      setStatusMessage(notice);
    } catch (e) {
      setError(errText(e));
    } finally {
      setBusy(false);
    }
  };

  const handleStopBrowsers = async () => {
    setBusy(true);
    setError(null);
    try {
      const next = await stopBrowsers();
      setSnap(next);
      setStatusMessage("已停止全部浏览器载具进程");
    } catch (e) {
      setError(errText(e));
    } finally {
      setBusy(false);
    }
  };

  const handleClearCache = async () => {
    setBusy(true);
    setError(null);
    try {
      const next = await clearCache();
      setSnap(next);
      setStatusMessage("已清空 SQLite 内容缓存（保留登录态与订阅）");
    } catch (e) {
      setError(errText(e));
    } finally {
      setBusy(false);
    }
  };

  const handleReset = async () => {
    setBusy(true);
    setError(null);
    try {
      const next = await resetSettings();
      setSnap(next);
      setStatusMessage("已恢复默认设置");
    } catch (e) {
      setError(errText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <PageShell accentColor="#6366f1" innerClassName="gap-7 pb-10">
      <PageHeader
        eyebrow="Preferences & Components"
        accentColor="#6366f1"
        icon={<Settings className="size-5" aria-hidden="true" />}
        title="设置"
        description="管理宿主全局偏好、平台抓取策略与浏览器载具参数，改动即时保存并热生效。"
        actions={
          <div className="flex flex-wrap items-center gap-2.5">
            <div role="status" aria-live="polite" className="contents">
              {statusMessage !== "" && (
                <span className="inline-flex items-center gap-1.5 rounded-full border border-emerald-500/25 bg-emerald-500/10 px-2.5 py-1 text-xs font-medium text-emerald-600 dark:text-emerald-400">
                  <CheckCircle2 className="size-3.5 shrink-0" aria-hidden="true" />
                  {statusMessage}
                </span>
              )}
            </div>
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={busy || snap === null}
              onClick={() => void handleReset()}
              className="h-8 gap-1.5 rounded-xl text-xs"
            >
              <RotateCcw className="size-3.5" aria-hidden="true" />
              恢复默认设置
            </Button>
          </div>
        }
      />

      {error !== null && <ErrorBanner title="设置更新失败" message={error} />}

      {snap === null ? (
        <div className="space-y-4">
          <ProgressBar label="正在读取配置" accentColor="#6366f1" />
          <CardGridSkeleton count={4} columns={2} itemHeightClass="h-36" />
        </div>
      ) : (
        <>
          <GlobalSection
            theme={snap.theme}
            anonymous={snap.anonymous}
            busy={busy}
            onThemeChange={(theme: ThemeMode) => void applyUpdate({ theme }, `已切换为${theme === "dark" ? "深色" : "浅色"}主题`)}
            onAnonymousChange={(anonymous: boolean) =>
              void applyUpdate({ anonymous }, anonymous ? "已开启强制匿名模式" : "已关闭强制匿名模式")
            }
          />
          <ComponentsSection
            platforms={snap.platforms}
            browser={snap.browser}
            browserStatus={snap.browserStatus}
            busy={busy}
            onPlatformModeChange={(id: string, mode: FetchMode) =>
              void applyUpdate(
                { platformModes: { [id]: mode } },
                `已将 ${id} 抓取方案切换为 ${mode === "http" ? "HTTP 直连" : "浏览器载具"}`,
              )
            }
            onBrowserChange={(browser: BrowserSettings) =>
              void applyUpdate({ browser }, "已更新浏览器载具生命周期配置")
            }
            onStopBrowsers={() => void handleStopBrowsers()}
          />
          <CacheSection
            cache={snap.cache}
            cacheStatus={snap.cacheStatus}
            busy={busy}
            onChange={(cache: CacheSettings) =>
              void applyUpdate({ cache }, "已更新数据缓存配置")
            }
            onClearCache={() => void handleClearCache()}
          />
        </>
      )}
    </PageShell>
  );
}
