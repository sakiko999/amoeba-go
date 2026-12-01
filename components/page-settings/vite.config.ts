/**
 * vite 配置：React 19 + Tailwind 4 + @demo/ui。
 * 共享层由 PAGE_VENDOR_EXTERNAL=1 注入 import map（vendor://）。
 */

import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { resolve } from "node:path";
import {
  injectIntoHtmlText,
  readVendorManifest,
  type VendorManifest,
} from "../../web/page-vendor/scripts/import-map.ts";

const SHARED_EXTERNAL = [
  "react",
  "react/jsx-runtime",
  "react-dom",
  "react-dom/client",
  "@demo/ui",
  "platform-icons",
];

const vendorManifest =
  process.env.PAGE_VENDOR_EXTERNAL === "1"
    ? readVendorManifest(
        resolve(import.meta.dirname, "..", "..", "web", "page-vendor", "out", "dist", "manifest.json"),
      )
    : undefined;

function vendorImportMapPlugin(manifest: VendorManifest) {
  return {
    name: "vendor-import-map",
    apply: "build" as const,
    transformIndexHtml(html: string): string {
      return injectIntoHtmlText(html, manifest);
    },
  };
}

export default defineConfig({
  root: "src/renderer",
  base: "./",
  build: {
    outDir: resolve(import.meta.dirname, "out/page/renderer"),
    emptyOutDir: true,
    rollupOptions: {
      input: resolve(import.meta.dirname, "src/renderer/index.html"),
      ...(vendorManifest !== undefined ? { external: SHARED_EXTERNAL } : {}),
    },
  },
  plugins: [
    react(),
    tailwindcss(),
    ...(vendorManifest !== undefined ? [vendorImportMapPlugin(vendorManifest)] : []),
  ],
});
