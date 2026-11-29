import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  root: "src",
  base: "./",
  build: {
    outDir: "../out/page",
    emptyOutDir: true,
    rollupOptions: { input: "src/renderer/index.html" },
  },
  plugins: [react(), tailwindcss()],
});
