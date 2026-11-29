/** 直播发现入口的新建 tab 页面清单。 */

export interface QuickDiscoveryEntry {
  kind: string;
  namespace: string;
  label: string;
}

export const QUICK_DISCOVERY_ENTRIES: readonly QuickDiscoveryEntry[] = [
  { kind: "bili-hot", namespace: "bili", label: "B站热门" },
  { kind: "bili-category", namespace: "bili", label: "B站分区" },
  { kind: "douyu-hot", namespace: "douyu", label: "斗鱼热门" },
  { kind: "douyu-category", namespace: "douyu", label: "斗鱼分区" },
  { kind: "huya-hot", namespace: "huya", label: "虎牙热门" },
  { kind: "huya-category", namespace: "huya", label: "虎牙分区" },
  { kind: "douyin-hot", namespace: "douyin", label: "抖音热门" },
  { kind: "douyin-category", namespace: "douyin", label: "抖音分区" },
  { kind: "twitch-hot", namespace: "twitch", label: "Twitch 热门" },
  { kind: "twitch-category", namespace: "twitch", label: "Twitch 分区" },
  { kind: "youtube-hot", namespace: "youtube", label: "YouTube 热门" },
  { kind: "youtube-category", namespace: "youtube", label: "YouTube 分区" },
];
