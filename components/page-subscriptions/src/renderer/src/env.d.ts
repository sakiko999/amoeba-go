/** vite 的 css side-effect import 需要 TS 模块声明；页面 bridge 的全局类型也在此。 */

import type { HostStateBridge } from "@host/sdk";

declare module "*.css";

/**
 * mygo 注入的运行时。⚠️ 多个页面组件在同一 tsconfig 下编译，各 env.d.ts 的
 * `window.mygo` 会合并——成员集合必须全页一致。
 */
interface MygoGlobal {
  call(method: string, ...args: unknown[]): Promise<unknown>;
  channel<T>(onmessage?: (value: T) => void): { close(): void };
  on(name: string, listener: (payload: unknown) => void): () => void;
}

declare global {
  interface Window {
    mygo?: MygoGlobal;
    hostState?: HostStateBridge;
  }
}
