/** 宿主主题桥接初始化：同步 `.dark` 与 `data-theme`，并幂等订阅 `window.hostState`。 */

import { createElement, StrictMode, type ReactElement } from "react";
import { createRoot } from "react-dom/client";

export type HostTheme = "dark" | "light";

interface HostStatePayload {
  theme?: unknown;
}

interface HostStateGlobal {
  initial?: HostStatePayload;
  onChanged?: (cb: (state: HostStatePayload) => void) => void;
}

let subscribed = false;

function applyHostTheme(theme: unknown): void {
  if (typeof document === "undefined") return;
  if (theme !== "dark" && theme !== "light") return;
  document.documentElement.classList.toggle("dark", theme === "dark");
  document.documentElement.dataset.theme = theme;
}

export function initHostTheme(): void {
  if (typeof window === "undefined" || typeof document === "undefined") return;
  const hostState = (window as Window & { hostState?: HostStateGlobal }).hostState;
  applyHostTheme(hostState?.initial?.theme);
  if (!subscribed && hostState?.onChanged !== undefined) {
    subscribed = true;
    hostState.onChanged((next) => applyHostTheme(next.theme));
  }
}

export function mountThemedPage(
  element: ReactElement,
  options?: { rootId?: string; strict?: boolean },
): void {
  initHostTheme();
  const rootId = options?.rootId ?? "root";
  const container = document.getElementById(rootId);
  if (container === null) {
    throw new Error(`#${rootId} missing`);
  }
  const node = (options?.strict ?? true)
    ? createElement(StrictMode, null, element)
    : element;
  createRoot(container).render(node);

  const notifyReady = (): void => {
    const tab = (window as Window & { tab?: { ready?: () => void } }).tab;
    tab?.ready?.();
  };
  if (typeof requestAnimationFrame === "function") {
    requestAnimationFrame(() => {
      requestAnimationFrame(notifyReady);
    });
  } else {
    notifyReady();
  }
}
