/** 数据缓存配置与统计分区：管理列表/详情缓存有效期并支持一键清空磁盘缓存。 */

import type { ReactElement } from "react";
import { Button, PresetRadioCard, SectionHeader, type PresetOption } from "@demo/ui";
import { Database, Trash2 } from "lucide-react";
import type { CacheSettings, CacheStats } from "./host";

interface CacheSectionProps {
  cache: CacheSettings;
  cacheStatus: CacheStats;
  busy: boolean;
  onChange: (next: CacheSettings) => void;
  onClearCache: () => void;
}

const FEED_TTL_OPTIONS: PresetOption<number>[] = [
  { value: 0, label: "关闭" },
  { value: 5, label: "5 分钟" },
  { value: 15, label: "15 分钟", isDefault: true },
  { value: 60, label: "60 分钟" },
];

const DETAIL_TTL_OPTIONS: PresetOption<number>[] = [
  { value: 1, label: "1 天" },
  { value: 3, label: "3 天" },
  { value: 7, label: "7 天", isDefault: true },
  { value: 30, label: "30 天" },
];

function formatBytes(bytes: number): string {
  if (bytes <= 0) return "0 KB";
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function CacheSection({
  cache,
  cacheStatus,
  busy,
  onChange,
  onClearCache,
}: CacheSectionProps): ReactElement {
  return (
    <section className="space-y-4">
      <SectionHeader
        eyebrow="Persistent Cache"
        icon={<Database className="size-4" aria-hidden="true" />}
        title="数据缓存（service-cache）"
        count={`${cacheStatus.totalEntries} 条 · ${formatBytes(cacheStatus.sizeBytes)}`}
        meta={`列表 ${cacheStatus.feedEntries} · 详情 ${cacheStatus.detailEntries} · 元数据 ${cacheStatus.kvEntries}`}
        action={
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={busy || cacheStatus.totalEntries === 0}
            onClick={onClearCache}
            className="h-8 gap-1.5 rounded-xl text-xs"
          >
            <Trash2 className="size-3.5" aria-hidden="true" />
            清空缓存
          </Button>
        }
      />

      <div className="grid gap-4 md:grid-cols-2">
        <PresetRadioCard
          idPrefix="cache-feed-ttl"
          legend="列表与动态缓存时长"
          description="缓存订阅社交媒体流与个人主页首页列表，命中期内免请求上游（手动刷新可强制跳过）。"
          value={cache.feedTtlMin}
          options={FEED_TTL_OPTIONS}
          disabled={busy}
          onChange={(v) => onChange({ ...cache, feedTtlMin: v })}
        />
        <PresetRadioCard
          idPrefix="cache-detail-ttl"
          legend="详情全文缓存时长"
          description="持久化保存微博长文与小红书笔记全量图文详情，已读条目不重复触发请求。"
          value={cache.detailTtlDays}
          options={DETAIL_TTL_OPTIONS}
          disabled={busy}
          onChange={(v) => onChange({ ...cache, detailTtlDays: v })}
        />
      </div>
    </section>
  );
}
