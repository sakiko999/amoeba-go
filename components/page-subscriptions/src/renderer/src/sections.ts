/**
 * 订阅页板块注册表：集中声明当前板块与切换导航，后续扩展新板块（如视频投稿/文章/播客）
 * 只需在此新增一项 ID 与元数据，并在 App 中挂载对应组件即可。
 */

import type { ComponentType } from "react";
import { Radio, Sparkles, Users } from "lucide-react";
import { supportsSocial, type SubscribedEntity } from "./api";

export type SubscriptionSectionId = "live" | "entities" | "social";

export interface SectionSummaryInput {
  allEntities: SubscribedEntity[];
  liveCount: number;
  socialCapableCount: number;
}

export interface SubscriptionSectionDef {
  id: SubscriptionSectionId;
  label: string;
  eyebrow: string;
  description: string;
  icon: ComponentType<{ className?: string }>;
  badgeValue: (input: SectionSummaryInput) => number;
  /** 为 true 时允许「全部平台」筛选仅展示支持该板块能力的相关平台（可选）。 */
  platformsFor?: (entities: SubscribedEntity[]) => string[];
}

export const SUBSCRIPTION_SECTIONS: readonly SubscriptionSectionDef[] = [
  {
    id: "live",
    label: "直播间",
    eyebrow: "On Air Now",
    description: "按实时人气排序展示正在直播的订阅主播，直达播放",
    icon: Radio,
    badgeValue: (s) => s.liveCount,
  },
  {
    id: "entities",
    label: "订阅实体列表",
    eyebrow: "All Subscriptions",
    description: "维护各平台订阅实体、单条检测状态、主页直达或取消关注",
    icon: Users,
    badgeValue: (s) => s.allEntities.length,
  },
  {
    id: "social",
    label: "社交媒体",
    eyebrow: "Social Stream",
    description: "聚合浏览微博、小红书、抖音与 B 站作品瀑布流，点击播放视频、实况与配乐",
    icon: Sparkles,
    badgeValue: (s) => s.socialCapableCount,
    platformsFor: (entities) => Array.from(new Set(entities.filter(supportsSocial).map((e) => e.platform))),
  },
];

export function isSectionId(raw: string): raw is SubscriptionSectionId {
  return SUBSCRIPTION_SECTIONS.some((s) => s.id === raw);
}
