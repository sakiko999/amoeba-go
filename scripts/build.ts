/**
 * 集中构建编排：page-vendor → chrome + 页面组件（有界并发 + 增量缓存）→ go。
 *
 * 页面发现规则与 main.go 的 discoverPages 同源：components 下每个子目录的
 * component.json 里 kind=page 者纳入构建。新增页面组件 = 建目录 + manifest，零登记。
 *
 * 用法：bun run scripts/build.ts [dev|build|fe|chrome|pages|vendor] [options] [page...]
 *   --force / -f          忽略增量缓存强制全量构建（环境变量 BUILD_FORCE=1）
 *   --concurrency=N       并发 worker 数（环境变量 BUILD_CONCURRENCY=N）
 *   --release-data        dev 模式下传递 -release-data 复用正式版全局数据目录
 *   -- [go-flags...]      dev 模式下原样透传参数给 go run .
 *   pages [name...]       仅构建指定页面组件（支持 page-xxx 或简名 xxx）
 */

import { createHash } from "node:crypto";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { copyFile, mkdir } from "node:fs/promises";
import { availableParallelism } from "node:os";
import { join, resolve } from "node:path";

import { type BuildCache, fingerprint, isUpToDate, loadCache, saveCache } from "./build-cache.ts";

type Mode = "dev" | "build" | "fe" | "chrome" | "pages" | "vendor";

interface BuildTask {
  key: string;
  label: string;
  cwd: string;
  env?: Record<string, string | undefined>;
  fp: string;
  outputs: string[];
  postBuild?: () => Promise<void>;
}

const VALID_MODES = new Set<Mode>(["dev", "build", "fe", "chrome", "pages", "vendor"]);
const RELEASE_LDFLAGS = "-s -w -H=windowsgui -X github.com/egoist/mygo.production=1";
const RELEASE_TAGS = "release,mygo_nodownload,mygo_noinspector";

const root = resolve(import.meta.dir, "..");
const cacheFile = join(root, "tmp", "build-cache.json");

function defaultConcurrency(): number {
  const raw = process.env.BUILD_CONCURRENCY;
  if (raw !== undefined) return parseConcurrency(raw);
  return Math.min(Math.max(availableParallelism(), 2), 6);
}

function parseConcurrency(raw: string): number {
  const n = Number.parseInt(raw, 10);
  if (!Number.isFinite(n) || n < 1) {
    throw new Error(`无效并发数: ${raw}（需 >= 1 的整数）`);
  }
  return n;
}

function parseCli(argv: string[]) {
  let force = process.env.BUILD_FORCE === "1";
  let concurrency = defaultConcurrency();
  let releaseData = false;
  const positional: string[] = [];
  const goArgs: string[] = [];

  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === undefined) continue;
    if (arg === "--") {
      goArgs.push(...argv.slice(i + 1));
      break;
    }
    if (arg === "--force" || arg === "-f") {
      force = true;
    } else if (arg === "--release-data" || arg === "-release-data") {
      releaseData = true;
    } else if (arg.startsWith("--concurrency=")) {
      concurrency = parseConcurrency(arg.slice("--concurrency=".length));
    } else if (arg === "--concurrency") {
      const next = argv[++i];
      if (next === undefined) throw new Error("--concurrency 缺少数值参数");
      concurrency = parseConcurrency(next);
    } else if (arg.startsWith("-")) {
      throw new Error(`未知参数: ${arg}`);
    } else {
      positional.push(arg);
    }
  }

  const modeRaw = positional[0] ?? "build";
  if (!VALID_MODES.has(modeRaw as Mode)) {
    throw new Error(`未知子命令: ${modeRaw}（dev|build|fe|chrome|pages|vendor）`);
  }
  const mode = modeRaw as Mode;
  const pageFilters = positional.slice(1);
  if (pageFilters.length > 0 && mode !== "pages") {
    throw new Error(`仅 pages 子命令支持页面过滤参数: ${pageFilters.join(", ")}`);
  }
  if ((releaseData || goArgs.length > 0) && mode !== "dev") {
    throw new Error("仅 dev 子命令支持 --release-data 与 -- 透传参数给 Go 宿主");
  }
  if (releaseData && !goArgs.includes("-release-data")) {
    goArgs.unshift("-release-data");
  }
  return { mode, force, concurrency, pageFilters, goArgs };
}

function discoverPages(filters: string[]): { name: string; dir: string }[] {
  const base = join(root, "components");
  const all = readdirSync(base, { withFileTypes: true })
    .filter((e) => e.isDirectory())
    .map((e) => ({ name: e.name, dir: join(base, e.name) }))
    .filter(({ dir }) => {
      const manifest = join(dir, "component.json");
      if (!existsSync(manifest)) return false;
      const kind = (JSON.parse(readFileSync(manifest, "utf8")) as { kind?: string }).kind;
      return kind === "page";
    })
    .sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));

  if (filters.length === 0) return all;
  const selected = new Set<string>();
  for (const filter of filters) {
    const match = all.find((p) => p.name === filter || p.name === `page-${filter}`);
    if (match === undefined) throw new Error(`未找到页面组件: ${filter}`);
    selected.add(match.name);
  }
  return all.filter((p) => selected.has(p.name));
}

async function runInherit(cmd: string[], cwd = root): Promise<void> {
  const proc = Bun.spawn({ cmd, cwd, stdout: "inherit", stderr: "inherit" });
  if ((await proc.exited) !== 0) {
    throw new Error(`构建步骤失败: ${cmd.join(" ")}`);
  }
}

async function runBuffered(
  cmd: string[],
  opts: { cwd?: string; env?: Record<string, string | undefined>; active?: Set<Bun.Subprocess> } = {},
): Promise<{ stdout: string; stderr: string }> {
  const proc = Bun.spawn({
    cmd,
    cwd: opts.cwd ?? root,
    env: opts.env,
    stdout: "pipe",
    stderr: "pipe",
  });
  opts.active?.add(proc);
  try {
    const [exitCode, stdout, stderr] = await Promise.all([
      proc.exited,
      new Response(proc.stdout).text(),
      new Response(proc.stderr).text(),
    ]);
    if (exitCode !== 0) {
      const detail = [stdout.trim(), stderr.trim()].filter(Boolean).join("\n");
      throw new Error(`命令失败 (${exitCode}): ${cmd.join(" ")}${detail ? `\n${detail}` : ""}`);
    }
    return { stdout, stderr };
  } finally {
    opts.active?.delete(proc);
  }
}

async function runPool(
  tasks: BuildTask[],
  concurrency: number,
  force: boolean,
  cache: BuildCache,
): Promise<{ built: number; cached: number }> {
  let cursor = 0;
  let aborted = false;
  let built = 0;
  let cached = 0;
  let firstError: unknown;
  const active = new Set<Bun.Subprocess>();

  const worker = async () => {
    while (!aborted) {
      const idx = cursor++;
      const task = tasks[idx];
      if (task === undefined) return;

      if (!force && isUpToDate(cache, task.key, task.fp, task.outputs)) {
        cached++;
        console.log(`[cache] ${task.label}`);
        continue;
      }

      const start = performance.now();
      try {
        await runBuffered(["bun", "run", "build"], { cwd: task.cwd, env: task.env, active });
        if (aborted) return;
        await task.postBuild?.();
        cache[task.key] = task.fp;
        built++;
        const elapsed = ((performance.now() - start) / 1000).toFixed(2);
        console.log(`[ok]    ${task.label} (${elapsed}s)`);
      } catch (err) {
        if (!aborted) {
          aborted = true;
          firstError = err;
          for (const proc of active) proc.kill();
        }
        return;
      }
    }
  };

  await Promise.all(Array.from({ length: Math.min(concurrency, tasks.length) }, worker));
  if (firstError !== undefined) throw firstError;
  return { built, cached };
}

async function ensureVendor(force: boolean, cache: BuildCache): Promise<void> {
  const vendorDir = join(root, "web", "page-vendor");
  const manifestPath = join(vendorDir, "out", "dist", "manifest.json");
  const fp = await fingerprint(root, [
    vendorDir,
    join(root, "web", "ui"),
    join(root, "web", "platform-icons"),
    join(root, "package.json"),
    join(root, "bun.lock"),
  ]);

  if (!force && isUpToDate(cache, "vendor", fp, [manifestPath])) {
    console.log("[cache] page-vendor");
    return;
  }
  const start = performance.now();
  await runBuffered(["bun", "run", "build"], { cwd: vendorDir });
  cache.vendor = fp;
  const elapsed = ((performance.now() - start) / 1000).toFixed(2);
  console.log(`[ok]    page-vendor (${elapsed}s)`);
}

async function prepareStage2Tasks(
  mode: Mode,
  pages: { name: string; dir: string }[],
): Promise<BuildTask[]> {
  const vendorManifest = join(root, "web", "page-vendor", "out", "dist", "manifest.json");
  const vendorExternal = existsSync(vendorManifest) ? "1" : "0";
  const vendorDigest =
    vendorExternal === "1"
      ? createHash("sha256").update(readFileSync(vendorManifest)).digest("hex")
      : "";

  const needChrome = mode === "chrome" || mode === "fe" || mode === "dev" || mode === "build";
  const needPages = mode === "pages" || mode === "fe" || mode === "dev" || mode === "build";

  const [sharedUiHash, sharedPageHash] = await Promise.all([
    needChrome
      ? fingerprint(root, [join(root, "web", "ui"), join(root, "package.json"), join(root, "bun.lock")])
      : "",
    needPages
      ? fingerprint(root, [
          join(root, "web", "ui"),
          join(root, "web", "platform-icons"),
          join(root, "web", "page-vendor", "scripts", "import-map.ts"),
          join(root, "package.json"),
          join(root, "bun.lock"),
        ])
      : "",
  ]);

  const tasks: BuildTask[] = [];
  if (needChrome) {
    const chromeDir = join(root, "web", "chrome");
    tasks.push({
      key: "chrome",
      label: "web/chrome",
      cwd: chromeDir,
      fp: await fingerprint(root, [chromeDir], [sharedUiHash]),
      outputs: [join(chromeDir, "dist", "index.html")],
    });
  }

  if (needPages) {
    const pageEnv = { ...process.env, PAGE_VENDOR_EXTERNAL: vendorExternal };
    const pageTasks = await Promise.all(
      pages.map(async ({ name, dir }): Promise<BuildTask> => {
        const pageOut = join(dir, "out", "page");
        const fp = await fingerprint(root, [dir], [sharedPageHash, `vendor=${vendorExternal}`, vendorDigest]);
        return {
          key: `page:${name}`,
          label: name,
          cwd: dir,
          env: pageEnv,
          fp,
          outputs: [join(pageOut, "component.json"), join(pageOut, "renderer", "index.html")],
          postBuild: async () => {
            await mkdir(pageOut, { recursive: true });
            await copyFile(join(dir, "component.json"), join(pageOut, "component.json"));
          },
        };
      }),
    );
    tasks.push(...pageTasks);
  }
  return tasks;
}

const { mode, force, concurrency, pageFilters, goArgs } = parseCli(process.argv.slice(2));
const needVendor = mode === "vendor" || mode === "pages" || mode === "fe" || mode === "dev" || mode === "build";
const pages =
  mode === "pages" || mode === "fe" || mode === "dev" || mode === "build"
    ? discoverPages(pageFilters)
    : [];

if (pages.length > 0) {
  console.log(`页面组件(${pages.length}, 并发=${concurrency}): ${pages.map((p) => p.name).join(", ")}`);
}

const cache = await loadCache(cacheFile);
try {
  if (needVendor) await ensureVendor(force, cache);
  const tasks = await prepareStage2Tasks(mode, pages);
  if (tasks.length > 0) {
    const { built, cached } = await runPool(tasks, concurrency, force, cache);
    console.log(`构建完成: 新编 ${built}，命中缓存 ${cached}`);
  }
} finally {
  await saveCache(cacheFile, cache);
}

if (mode === "dev") {
  await runInherit(["go", "run", ".", ...goArgs]);
} else if (mode === "build") {
  const [assets, native] = await Promise.all([
    runBuffered(["bun", "run", "scripts/release-assets.ts"]),
    runBuffered(["bun", "run", "scripts/fetch-native.ts"]),
  ]);
  for (const out of [assets.stdout.trim(), native.stdout.trim()]) {
    if (out) console.log(out);
  }
  await runInherit([
    "go",
    "build",
    "-tags",
    RELEASE_TAGS,
    "-ldflags",
    RELEASE_LDFLAGS,
    "-o",
    "tmp/mygo-host/mygo-host.exe",
    ".",
  ]);
}
