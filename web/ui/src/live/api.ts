/** 直播页对宿主 mygo 桥的通用调用层。 */

import type { ChannelMeta, FeedItem, FetchPage, LiveListProps } from "./types";

export type FetchParams = Omit<LiveListProps, "label"> & {
  cursor?: string;
  existing?: number;
};

export type OpenCategoryParams = {
  namespace: string;
  channel: string;
  info: Record<string, string>;
  title: string;
  instanceId?: string;
};

interface MygoBridge {
  call(method: string, ...args: unknown[]): Promise<unknown>;
  on(name: string, listener: (payload: unknown) => void): () => void;
}

function bridge(): MygoBridge {
  if (window.mygo === undefined) {
    throw new Error("window.mygo 未注入（页面不是 trusted page？）");
  }
  return window.mygo;
}

export async function fetchPage(params: FetchParams): Promise<FetchPage> {
  return (await bridge().call("Live.Fetch", params)) as FetchPage;
}

export async function channels(namespace: string): Promise<ChannelMeta[]> {
  return (await bridge().call("Live.Channels", namespace)) as ChannelMeta[];
}

export async function openCategory(params: OpenCategoryParams): Promise<void> {
  await bridge().call("Live.OpenCategory", params);
}

export async function liveTarget(): Promise<OpenCategoryParams | null> {
  const id = window.tab?.instanceId;
  if (id === undefined) {
    throw new Error("window.tab 未注入（pageBridge 缺失）");
  }
  return (await bridge().call("Live.Target", id)) as OpenCategoryParams | null;
}

export function onOpenCategory(callback: (target: OpenCategoryParams) => void): () => void {
  const id = window.tab?.instanceId;
  if (id === undefined) return () => {};
  return bridge().on("live.open", (payload) => {
    const target = payload as OpenCategoryParams;
    if (target.instanceId === id) callback(target);
  });
}

export async function play(item: FeedItem, namespace: string): Promise<void> {
  if (item.url === undefined || item.url === "") {
    throw new Error("该条目没有可播放链接");
  }
  await bridge().call("Player.Play", {
    namespace,
    url: item.url,
    title: item.title,
    kind: item.kind,
  });
}

export async function openProfile(item: FeedItem, namespace: string): Promise<void> {
  await bridge().call("Profile.Open", { namespace, item });
}

