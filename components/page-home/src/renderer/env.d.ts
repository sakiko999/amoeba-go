import type { HostStateBridge } from "@host/sdk";

declare module "*.css";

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
