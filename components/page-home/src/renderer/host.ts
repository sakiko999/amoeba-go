/** 首页宿主桥接、平台元数据与快捷筛选辅助逻辑。 */

import { platformName } from "platform-icons";

export type PageKind = {
  id: string;
  title: string;
  color: string;
};

export type PlatformRegion = "cn" | "global";

export type PlatformHub = {
  namespace: string;
  region: PlatformRegion;
  tagline: string;
  hot?: PageKind;
  category?: PageKind;
};

export type PlatformCredential = {
  id: string;
  label: string;
  loggedIn: boolean;
  user?: string;
};

export type SubscribedPreview = {
  key: string;
  platform: string;
  name: string;
  liveStatus?: string;
  liveOnline?: number;
};

type PlatformMeta = {
  region: PlatformRegion;
  tagline: string;
  aliases: string[];
};

const PLATFORM_META: Record<string, PlatformMeta> = {
  bili: {
    region: "cn",
    tagline: "二次元、游戏赛事与虚拟主播聚合",
    aliases: ["bilibili", "b站", "哔哩哔哩"],
  },
  douyu: {
    region: "cn",
    tagline: "热门电竞赛事、主机游戏与户外直播",
    aliases: ["douyu", "斗鱼"],
  },
  huya: {
    region: "cn",
    tagline: "网游竞技、蓝光高码率直播频道",
    aliases: ["huya", "虎牙"],
  },
  douyin: {
    region: "cn",
    tagline: "热门才艺、游戏与实时达人直播",
    aliases: ["douyin", "抖音"],
  },
  twitch: {
    region: "global",
    tagline: "全球电子竞技、速通与游戏直播社区",
    aliases: ["twitch", "老鼠台"],
  },
  youtube: {
    region: "global",
    tagline: "全球创作者直播流、发布会与音乐现场",
    aliases: ["youtube", "yt", "油管"],
  },
};

function bridge(): NonNullable<Window["mygo"]> {
  if (window.mygo === undefined) {
    throw new Error("window.mygo 未注入（页面不是 trusted page？）");
  }
  return window.mygo;
}

export async function listKinds(): Promise<PageKind[]> {
  return (await bridge().call("Tabs.Kinds")) as PageKind[];
}

export async function openPage(id: string): Promise<void> {
  await bridge().call("Tabs.Create", id);
}

export async function readCredentials(): Promise<PlatformCredential[] | null> {
  try {
    const raw = (await bridge().call("Credentials.Status")) as {
      platforms?: PlatformCredential[];
    };
    return Array.isArray(raw.platforms) ? raw.platforms : null;
  } catch {
    return null;
  }
}

export async function readSubscriptions(): Promise<SubscribedPreview[] | null> {
  try {
    const raw = (await bridge().call("Subscriptions.List")) as SubscribedPreview[];
    return Array.isArray(raw) ? raw : null;
  } catch {
    return null;
  }
}

export function onSubscriptionsChanged(
  cb: (list: SubscribedPreview[]) => void,
): () => void {
  if (window.mygo === undefined) return () => {};
  return window.mygo.on("subscriptions.changed", (payload) => {
    if (Array.isArray(payload)) {
      cb(payload as SubscribedPreview[]);
    }
  });
}

export function groupKinds(kinds: PageKind[]): {
  tools: PageKind[];
  hubs: PlatformHub[];
  others: PageKind[];
} {
  const tools: PageKind[] = [];
  const hubMap = new Map<string, PlatformHub>();
  const others: PageKind[] = [];

  for (const kind of kinds) {
    if (kind.id === "home" || kind.id === "settings") continue;
    if (
      kind.id === "search" ||
      kind.id === "subscriptions" ||
      kind.id === "credentials" ||
      kind.id === "profile"
    ) {
      tools.push(kind);
    } else if (kind.id.endsWith("-hot") || kind.id.endsWith("-category")) {
      const ns = kind.id.replace(/-(hot|category)$/, "");
      const meta = PLATFORM_META[ns];
      const existing = hubMap.get(ns) ?? {
        namespace: ns,
        region: meta?.region ?? "cn",
        tagline: meta?.tagline ?? "查看平台热门直播与分区分栏",
      };
      if (kind.id.endsWith("-hot")) existing.hot = kind;
      else existing.category = kind;
      hubMap.set(ns, existing);
    } else {
      others.push(kind);
    }
  }
  return { tools, hubs: [...hubMap.values()], others };
}

export function filterKinds(kinds: PageKind[], rawQuery: string): PageKind[] {
  const q = rawQuery.trim().toLowerCase();
  if (q === "") return [];
  return kinds.filter((kind) => {
    if (kind.id === "home") return false;
    const ns = kind.id.replace(/-(hot|category)$/, "");
    const meta = PLATFORM_META[ns];
    const extraAliases =
      kind.id === "settings" ? ["设置", "settings", "配置", "载具", "http", "匿名"] : [];
    const haystack = [
      kind.id,
      kind.title,
      platformName(ns),
      descriptionOf(kind.id),
      ...(meta?.aliases ?? []),
      ...extraAliases,
    ]
      .join(" ")
      .toLowerCase();
    return haystack.includes(q);
  });
}

export function descriptionOf(kind: string): string {
  if (kind.endsWith("-hot")) return "查看当前正在热播的人气直播间";
  if (kind.endsWith("-category")) return "按细分频道和游戏分区发现直播间";
  switch (kind) {
    case "search":
      return "并行检索十余个平台的主播、UP 主与播客";
    case "subscriptions":
      return "统一管理关注实体与正在直播的实体直播间";
    case "credentials":
      return "扫码同步登录态与管理平台 API 密钥";
    case "settings":
      return "管理全局外观、匿名模式、载具池参数与各平台抓取方案";
    case "profile":
      return "查看主播资料、直播状态与历史回看视频";
    case "player-h5":
      return "内置 H5 多清晰度流播放器";
    default:
      return "打开内置页面";
  }
}

export function greetingOf(now = new Date()): string {
  const hour = now.getHours();
  if (hour < 6) return "夜深了";
  if (hour < 12) return "上午好";
  if (hour < 18) return "下午好";
  return "晚上好";
}
