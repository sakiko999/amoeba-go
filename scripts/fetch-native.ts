/**
 * 把 mygo 插件依赖的 native 库下载到 tmp/native/,供 release 构建 go:embed。
 *
 * `mygo build` 会按 go 依赖里各包的 mygo-plugin.json 下载预编译库并复制到 exe 旁;
 * 本项目保持单文件发布:启动时解包到缓存,再经 MYGO_NATIVE_<NAME> 指给 ffi
 * (native_release.go)。release 构建是 packaged 且砍掉了下载器(mygo_nodownload),
 * 缺库则插件 Load 直接失败。
 *
 * 用法:bun run scripts/fetch-native.ts [输出目录=tmp/native]
 */

import { createHash } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";

interface NativeFile {
  name: string;
  url?: string;
  sha256: string;
}

interface NativeLibrary {
  name: string;
  files?: Record<string, NativeFile>;
}

interface PluginManifest {
  libraries: NativeLibrary[];
}

const root = resolve(import.meta.dir, "..");
const outDir = resolve(root, process.argv[2] ?? "tmp/native");
const target = "windows-amd64";

/** go list -m 取依赖的模块缓存目录。 */
async function moduleDir(module: string): Promise<string> {
  const p = Bun.spawn(["go", "list", "-m", "-f", "{{.Dir}}", module], { cwd: root, stdout: "pipe" });
  const dir = (await new Response(p.stdout).text()).trim();
  if ((await p.exited) !== 0 || dir === "") {
    throw new Error(`找不到模块 ${module} 的目录(go list 失败)`);
  }
  return dir;
}

/** 用户缓存里 mygo 已下载的预编译库(<cache>/mygo/natives/<sha256>/<name>)。 */
function cached(file: NativeFile): string | null {
  const cache = process.env.LOCALAPPDATA;
  if (!cache) return null;
  const path = join(cache, "mygo", "natives", file.sha256, file.name);
  return existsSync(path) ? path : null;
}

async function fetchFile(file: NativeFile): Promise<Buffer> {
  if (!file.url) throw new Error(`${file.name} 没有发布地址`);
  const res = await fetch(file.url);
  if (!res.ok) throw new Error(`下载 ${file.url} 失败: HTTP ${res.status}`);
  return Buffer.from(await res.arrayBuffer());
}

function verify(name: string, data: Buffer, sha256: string): void {
  const got = createHash("sha256").update(data).digest("hex");
  if (got !== sha256.toLowerCase()) {
    throw new Error(`${name} 校验失败: got ${got}, want ${sha256}`);
  }
}

const mygoDir = await moduleDir("github.com/egoist/mygo");
const manifests = [
  join(mygoDir, "plugins", "sqlite", "internal", "sqlitecore", "mygo-plugin.json"),
];

for (const manifestPath of manifests) {
  if (!existsSync(manifestPath)) continue;
  const manifest = JSON.parse(readFileSync(manifestPath, "utf8")) as PluginManifest;
  for (const lib of manifest.libraries) {
    const file = lib.files?.[target];
    if (!file) throw new Error(`${lib.name} 没有 ${target} 的预编译库`);
    const cachedPath = cached(file);
    const data = cachedPath ? readFileSync(cachedPath) : await fetchFile(file);
    verify(file.name, data, file.sha256);
    const out = join(outDir, file.name);
    if (existsSync(out) && readFileSync(out).equals(data)) {
      console.log(`native: ${file.name} 已就位`);
      continue;
    }
    mkdirSync(dirname(out), { recursive: true });
    writeFileSync(out, data);
    console.log(`native: ${file.name} → ${dirname(out)}${cachedPath ? " (缓存)" : " (下载)"}`);
  }
}
