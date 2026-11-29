import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import type { HostState } from "@host/sdk";
import { App } from "./App";
import "./styles.css";

function applyHostTheme(theme: HostState["theme"]): void {
  document.documentElement.classList.toggle("dark", theme === "dark");
  document.documentElement.dataset.theme = theme;
}

const hostState = window.hostState;
if (hostState !== undefined) {
  applyHostTheme(hostState.initial.theme);
  hostState.onChanged((state) => applyHostTheme(state.theme));
}

const container = document.getElementById("root");
if (container === null) throw new Error("#root missing");
createRoot(container).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
