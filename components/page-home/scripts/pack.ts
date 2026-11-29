import { spawn } from "node:child_process";
import { copyFile, mkdir } from "node:fs/promises";
import { join, resolve } from "node:path";

const root = resolve(import.meta.dir, "..");
const build = spawn("bun", ["run", "build"], { cwd: root, stdio: "inherit" });
const ok = await new Promise<boolean>((resolve) => build.on("exit", (code) => resolve(code === 0)));
if (!ok) throw new Error("vite build failed (home)");

const dist = join(root, "out", "page");
await mkdir(dist, { recursive: true });
await copyFile(join(root, "component.json"), join(dist, "component.json"));
