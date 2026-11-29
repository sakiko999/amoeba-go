/**
 * 增量构建指纹缓存（tmp/build-cache.json）。
 *
 * 按输入目录/文件的内容 SHA-256 结合关键构建参数生成指纹；命中缓存且目标产物
 * 完整存在时跳过重复构建。
 */

import { createHash } from "node:crypto";
import { existsSync } from "node:fs";
import { mkdir, readdir, readFile, stat, writeFile } from "node:fs/promises";
import { join, relative } from "node:path";

export type BuildCache = Record<string, string>;

const IGNORED_DIRS = new Set(["node_modules", "out", "dist", ".vite", "tmp"]);

async function collectFiles(targetPath: string, out: string[]): Promise<void> {
  if (!existsSync(targetPath)) return;
  const info = await stat(targetPath);
  if (info.isFile()) {
    out.push(targetPath);
    return;
  }
  if (!info.isDirectory()) return;
  const entries = await readdir(targetPath, { withFileTypes: true });
  for (const entry of entries) {
    if (entry.isDirectory() && IGNORED_DIRS.has(entry.name)) continue;
    await collectFiles(join(targetPath, entry.name), out);
  }
}

export async function fingerprint(
  root: string,
  paths: string[],
  extraInputs: string[] = [],
): Promise<string> {
  const files: string[] = [];
  for (const p of paths) await collectFiles(p, files);

  const uniqueSorted = [...new Set(files)].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0));
  const hash = createHash("sha256");

  for (const file of uniqueSorted) {
    const rel = relative(root, file).replaceAll("\\", "/");
    hash.update(rel);
    hash.update("\0");
    hash.update(await readFile(file));
    hash.update("\0");
  }
  for (const extra of extraInputs) {
    hash.update("extra:");
    hash.update(extra);
    hash.update("\0");
  }
  return hash.digest("hex");
}

export async function loadCache(cacheFile: string): Promise<BuildCache> {
  if (!existsSync(cacheFile)) return {};
  try {
    const raw = JSON.parse(await readFile(cacheFile, "utf8")) as unknown;
    if (typeof raw !== "object" || raw === null || Array.isArray(raw)) return {};
    const cache: BuildCache = {};
    for (const [k, v] of Object.entries(raw)) {
      if (typeof v === "string") cache[k] = v;
    }
    return cache;
  } catch {
    return {};
  }
}

export async function saveCache(cacheFile: string, cache: BuildCache): Promise<void> {
  await mkdir(join(cacheFile, ".."), { recursive: true });
  const sorted = Object.fromEntries(
    Object.entries(cache).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0)),
  );
  await writeFile(cacheFile, `${JSON.stringify(sorted, null, 2)}\n`);
}

export function isUpToDate(
  cache: BuildCache,
  key: string,
  fp: string,
  requiredOutputs: string[],
): boolean {
  if (cache[key] !== fp) return false;
  return requiredOutputs.every((output) => existsSync(output));
}
