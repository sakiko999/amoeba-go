/**
 * 订阅页宿主调用与事件监听层：封装 Subscriptions.*、Search.*、Player.Play 与 Tabs.*。
 */

import { platformColor, platformName } from "platform-icons";

export type LiveStatus = "live" | "offline" | "unknown" | "unsupported" | "";

export interface SubscribedEntity {
  key: string;
  platform: string;
  name: string;
  avatar?: string;
  roomId?: string;
  uid?: string;
  url?: string;
  summary?: string;
  liveTitle?: string;
  liveStatus?: LiveStatus;
  liveOnline?: number;
  liveCover?: string;
  isRecord?: boolean;
  showTime?: string;
  addedAt: number;
  checkedAt?: number;
  lastError?: string;
}

export interface RefreshError {
  platform: string;
  message: string;
}

export interface RefreshResult {
  items: SubscribedEntity[];
  checkedAt: number;
  liveCount: number;
  errors?: RefreshError[];
}

export interface SearchSource {
  namespace: string;
  label?: string;
}

export interface SearchItem {
  id: string;
  sourceId: string;
  kind: string;
  title: string;
  fetchedAt: number;
  url?: string;
  summary?: string;
  thumbnail?: string;
  author?: { name: string; avatar?: string; handle?: string };
  platform?: string;
  roomId?: string;
  liveStatus?: "live" | "offline" | "unknown";
  online?: number;
}

export interface PlatformGroup {
  namespace: string;
  label?: string;
  items: SearchItem[];
  error?: { op?: string; code: string; message: string };
  elapsedMs: number;
}

export interface SocialImage {
  url: string;
  width?: number;
  height?: number;
  liveVideo?: string;
}

export interface SocialItem {
  id: string;
  sourceId: string;
  kind: string;
  title: string;
  fetchedAt: number;
  url?: string;
  summary?: string;
  content?: string;
  thumbnail?: string;
  poster?: string;
  author?: { name: string; avatar?: string; handle?: string };
  publishedAt?: number;
  images?: SocialImage[];
  likes?: number;
  reposts?: number;
  replies?: number;
  video?: string;
  hasVideo?: boolean;
  isLongText?: boolean;
  audio?: string;
  audioTitle?: string;
  xsecToken?: string;
}

export interface SocialEntry {
  entityKey: string;
  entityName: string;
  entityAvatar?: string;
  platform: string;
  item: SocialItem;
}

export interface SocialSource {
  entityKey: string;
  platform: string;
  name: string;
  avatar?: string;
  count: number;
  hasMore: boolean;
  cursor?: string;
  error?: string;
}

export interface SocialFeedResult {
  items: SocialEntry[];
  sources: SocialSource[];
  fetchedAt: number;
  errors?: RefreshError[];
}

export interface SocialMoreResult {
  entityKey: string;
  items: SocialEntry[];
  hasMore: boolean;
  cursor?: string;
}

export const MANUAL_PLATFORMS = [
  { id: "bili", label: "B站", placeholder: "直播间号或 live.bilibili.com / space.bilibili.com 链接" },
  { id: "douyu", label: "斗鱼", placeholder: "房间号或 douyu.com/xxx 链接" },
  { id: "huya", label: "虎牙", placeholder: "房间号或 huya.com/xxx 链接" },
  { id: "douyin", label: "抖音", placeholder: "live.douyin.com 短号、主页链接或 sec_uid" },
  { id: "twitch", label: "Twitch", placeholder: "频道名（login）或 twitch.tv/xxx 链接" },
  { id: "youtube", label: "YouTube", placeholder: "频道 ID（UC...）或直播间 watch?v= 链接" },
  { id: "weibo", label: "微博", placeholder: "微博 UID 或 weibo.com/u/xxx 链接" },
  { id: "xhs", label: "小红书", placeholder: "用户 ID 或主页链接" },
] as const;

const PROFILE_PLATFORMS = new Set([
  "bili",
  "douyu",
  "huya",
  "twitch",
  "youtube",
  "douyin",
  "weibo",
  "xhs",
]);

function bridge(): NonNullable<Window["mygo"]> {
  if (window.mygo === undefined) {
    throw new Error("window.mygo 未注入（页面不是 trusted page？）");
  }
  return window.mygo;
}

export function supportsProfile(namespace: string): boolean {
  return PROFILE_PLATFORMS.has(namespace);
}

const SOCIAL_PLATFORMS = new Set(["bili", "douyin", "weibo", "xhs"]);

export function supportsSocial(entity: SubscribedEntity): boolean {
  return SOCIAL_PLATFORMS.has(entity.platform) && (entity.uid?.trim() ?? "") !== "";
}

export async function playSocialVideo(entry: SocialEntry): Promise<void> {
  const url = entry.item.url ?? "";
  if (url === "") return;
  await bridge().call("Player.Play", {
    namespace: entry.platform,
    url,
    title: entry.item.title,
    kind: "video",
  });
}

/** 瀑布流封面宽高比下限（宽/高），防止超长截图/拼图将单列拉得过长。 */
export const MIN_COVER_RATIO = 0.66;

export function socialRatio(img?: SocialImage): number {
  const ratio =
    img?.width !== undefined && img.width > 0 && img.height !== undefined && img.height > 0
      ? img.width / img.height
      : 4 / 5;
  return Math.max(ratio, MIN_COVER_RATIO);
}

export function socialEntryKey(entry: SocialEntry): string {
  return `${entry.entityKey}:${entry.item.id}`;
}

export function resolveAccent(namespace: string, isDark: boolean): string {
  if (namespace === "douyin" && isDark) return "#fe2c55";
  return platformColor(namespace);
}

export function chipAccents(namespace: string): { light: string; dark: string } {
  const raw = platformColor(namespace);
  if (namespace === "douyin") return { light: "#161823", dark: "#fe2c55" };
  return { light: raw, dark: raw };
}

export function displayPlatform(namespace: string, label?: string): string {
  return platformName(namespace, label);
}

export async function listSubscriptions(): Promise<SubscribedEntity[]> {
  return (await bridge().call("Subscriptions.List")) as SubscribedEntity[];
}

export async function refreshSubscriptions(keys: string[] = []): Promise<RefreshResult> {
  return (await bridge().call("Subscriptions.Refresh", keys)) as RefreshResult;
}

export async function subscribeFromItem(
  namespace: string,
  item: SearchItem,
): Promise<SubscribedEntity> {
  return (await bridge().call("Subscriptions.SubscribeItem", {
    namespace,
    item,
  })) as SubscribedEntity;
}

export async function subscribeManual(
  platform: string,
  input: string,
  name?: string,
): Promise<SubscribedEntity> {
  return (await bridge().call("Subscriptions.SubscribeManual", {
    platform,
    input,
    ...(name ? { name } : {}),
  })) as SubscribedEntity;
}

export async function unsubscribe(key: string): Promise<boolean> {
  return (await bridge().call("Subscriptions.Unsubscribe", key)) as boolean;
}

export async function openEntityProfile(entity: SubscribedEntity): Promise<void> {
  if (supportsProfile(entity.platform)) {
    await bridge().call("Subscriptions.OpenProfile", entity.key);
    return;
  }
  if (entity.url) {
    await bridge().call("Tabs.OpenExternal", entity.url);
  }
}

export async function playLiveRoom(entity: SubscribedEntity): Promise<void> {
  if (!entity.url) {
    throw new Error("该订阅实体暂无可播放的直播间地址");
  }
  await bridge().call("Player.Play", {
    namespace: entity.platform,
    url: entity.url,
    title: entity.liveTitle || entity.name,
    kind: "live",
  });
}

export async function openPage(kind: string): Promise<void> {
  await bridge().call("Tabs.Create", kind);
}

export function onSubscriptionsChanged(
  cb: (list: SubscribedEntity[]) => void,
): () => void {
  return bridge().on("subscriptions.changed", (payload) => {
    if (Array.isArray(payload)) {
      cb(payload as SubscribedEntity[]);
    }
  });
}

export async function searchSources(): Promise<SearchSource[]> {
  return (await bridge().call("Search.Sources", "entity")) as SearchSource[];
}

export function searchEntities(
  keyword: string,
  platforms: string[] | undefined,
  onGroup: (group: PlatformGroup) => void,
): { done: Promise<{ groups: PlatformGroup[] }>; cancel: () => void } {
  const rt = bridge();
  const chan = rt.channel<PlatformGroup>(onGroup);
  const done = rt.call("Search.Query", { keyword, platforms }, chan) as Promise<{
    groups: PlatformGroup[];
  }>;
  return { done, cancel: () => chan.close() };
}

export function matchEntityForSearch(
  entities: SubscribedEntity[],
  namespace: string,
  item: SearchItem,
): SubscribedEntity | undefined {
  const room = item.roomId?.trim().toLowerCase() ?? "";
  const uid = item.author?.handle?.trim() ?? "";
  return entities.find((e) => {
    if (e.platform !== namespace) return false;
    if (room !== "" && e.roomId?.trim().toLowerCase() === room) return true;
    if (uid !== "" && e.uid?.trim() === uid) return true;
    if (item.url && e.url && item.url === e.url) return true;
    return false;
  });
}

export function formatTime(ts?: number): string {
  if (!ts) return "尚未检查";
  return new Date(ts).toLocaleTimeString("zh-CN", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

export function formatRelativeTime(ms?: number): string {
  if (ms === undefined || ms <= 0) return "";
  const diff = Date.now() - ms;
  const min = 60_000;
  const hour = 60 * min;
  const day = 24 * hour;
  if (diff < min) return "刚刚";
  if (diff < hour) return `${Math.max(1, Math.floor(diff / min))} 分钟前`;
  if (diff < day) return `${Math.floor(diff / hour)} 小时前`;
  if (diff < 2 * day) return "昨天";
  if (diff < 30 * day) return `${Math.floor(diff / day)} 天前`;
  const d = new Date(ms);
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const dayNum = String(d.getDate()).padStart(2, "0");
  return y === new Date().getFullYear() ? `${m}-${dayNum}` : `${y}-${m}-${dayNum}`;
}

export async function fetchSocialFeed(force = false, entityKeys?: string[]): Promise<SocialFeedResult> {
  return (await bridge().call("Subscriptions.SocialFeed", {
    force,
    ...(entityKeys && entityKeys.length > 0 ? { entityKeys } : {}),
  })) as SocialFeedResult;
}

export async function fetchSocialMore(entityKey: string, cursor: string): Promise<SocialMoreResult> {
  return (await bridge().call("Subscriptions.SocialMore", {
    entityKey,
    cursor,
  })) as SocialMoreResult;
}

export async function fetchSocialDetail(platform: string, item: SocialItem): Promise<SocialItem> {
  return (await bridge().call("Subscriptions.SocialDetail", {
    platform,
    item,
  })) as SocialItem;
}
