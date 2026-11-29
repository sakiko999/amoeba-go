/**
 * 集中构建编排：chrome → 页面组件（自动发现）→ go。
 *
 * 页面发现规则与 main.go 的 discoverPages 同源：components 下每个子目录的
 * component.json 里 kind=page 者各自 pack。新增页面组件 = 建目录 + manifest，零登记。
 *
 * 用法：bun run scripts/build.ts [dev|build|fe|chrome|pages]（默认 build）
 *   dev    构建前端后 go run .
 *   build  构建前端后 go build → tmp/mygo-host/mygo-host.exe
 *   fe     只构建前端（dlv 调试的 preLaunchTask：Go 侧由调试器自己编译启动）
 *   chrome / pages  只跑对应阶段
 */

import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";

const root = resolve(import.meta.dir, "..");

function discoverPages(): { name: string; dir: string }[] {
  const base = join(root, "components");
  return readdirSync(base, { withFileTypes: true })
    .filter((e) => e.isDirectory())
    .map((e) => ({ name: e.name, dir: join(base, e.name) }))
    .filter(({ dir }) => {
      const manifest = join(dir, "component.json");
      if (!existsSync(manifest)) return false;
      const kind = (JSON.parse(readFileSync(manifest, "utf8")) as { kind?: string }).kind;
      return kind === "page";
    });
}

async function run(cmd: string[], cwd = root): Promise<void> {
  const p = Bun.spawn({ cmd, cwd, stdout: "inherit", stderr: "inherit" });
  if ((await p.exited) !== 0) {
    throw new Error(`构建步骤失败: ${cmd.join(" ")}`);
  }
}

const mode = process.argv[2] ?? "build";
const pages = discoverPages();
console.log(`页面组件(${pages.length}): ${pages.map((p) => p.name).join(", ") || "无"}`);

// 正式版链接参数与 mygo build 对齐:production=1 关掉 dev 行为(inspector 默认开、
// MYGO_DEV 标记),-H=windowsgui 让 exe 成为 GUI 子系统(否则双击带 console 黑框,
// 所有 log.Printf 都打到那个黑框里),tags 砍掉下载器与原生 UI inspector。
const RELEASE_LDFLAGS =
  "-s -w -H=windowsgui -X github.com/egoist/mygo.production=1";
const RELEASE_TAGS = "release,mygo_nodownload,mygo_noinspector";

if (mode === "chrome" || mode === "fe" || mode === "dev" || mode === "build") {
  await run(["bun", "run", "--cwd", "web/chrome", "build"]);
}
if (mode === "pages" || mode === "fe" || mode === "dev" || mode === "build") {
  for (const { dir } of pages) {
    await run(["bun", "run", "--cwd", dir, "pack"]);
  }
}
if (mode === "dev") {
  await run(["go", "run", "."]);
} else if (mode === "build") {
  await run(["bun", "run", "scripts/release-assets.ts"]);
  // sqlite 插件的 native 库:下载到 tmp/native 供 go:embed(单文件发布,启动时解包)。
  await run(["bun", "run", "scripts/fetch-native.ts"]);
  await run([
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
} else if (mode !== "chrome" && mode !== "pages" && mode !== "fe") {
  throw new Error(`未知子命令: ${mode}（dev|build|fe|chrome|pages）`);
}
