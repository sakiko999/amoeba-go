/** 数据缓存配置与统计分区：管理列表/详情缓存有效期并支持一键清空磁盘缓存。 */

import type { ReactElement } from "react";
import { Button, Label, RadioGroup, RadioGroupItem, SectionHeader } from "@demo/ui";
import { Database, Trash2 } from "lucide-react";
import type { CacheSettings, CacheStats } from "./host";

interface CacheSectionProps {
  cache: CacheSettings;
  cacheStatus: CacheStats;
  busy: boolean;
  onChange: (next: CacheSettings) => void;
  onClearCache: () => void;
}

interface PresetOption {
  value: number;
  label: string;
  isDefault?: boolean;
}

const FEED_TTL_OPTIONS: PresetOption[] = [
  { value: 0, label: "关闭" },
  { value: 5, label: "5 分钟" },
  { value: 15, label: "15 分钟", isDefault: true },
  { value: 60, label: "60 分钟" },
];

const DETAIL_TTL_OPTIONS: PresetOption[] = [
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
        <CachePresetCard
          idPrefix="cache-feed-ttl"
          legend="列表与动态缓存时长"
          description="缓存订阅社交媒体流与个人主页首页列表，命中期内免请求上游（手动刷新可强制跳过）。"
          value={cache.feedTtlMin}
          options={FEED_TTL_OPTIONS}
          disabled={busy}
          onChange={(v) => onChange({ ...cache, feedTtlMin: v })}
        />
        <CachePresetCard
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

function CachePresetCard({
  idPrefix,
  legend,
  description,
  value,
  options,
  disabled,
  onChange,
}: {
  idPrefix: string;
  legend: string;
  description: string;
  value: number;
  options: PresetOption[];
  disabled: boolean;
  onChange: (value: number) => void;
}): ReactElement {
  const descId = `${idPrefix}-desc`;
  const effectiveValue = options.some((o) => o.value === value) ? String(value) : "";

  return (
    <div className="flex flex-col rounded-2xl border border-border/80 bg-card/90 p-5 shadow-xs">
      <fieldset className="m-0 min-w-0 flex-1 border-0 p-0">
        <legend className="text-sm font-semibold text-foreground">{legend}</legend>
        <p id={descId} className="mt-1 text-xs leading-relaxed text-muted-foreground">
          {description}
        </p>
        <RadioGroup
          value={effectiveValue}
          disabled={disabled}
          aria-describedby={descId}
          onValueChange={(v) => {
            const n = Number(v);
            if (Number.isFinite(n)) onChange(n);
          }}
          className="mt-3.5 grid-cols-2 gap-2.5"
        >
          {options.map((opt) => {
            const itemId = `${idPrefix}-${opt.value}`;
            return (
              <Label
                key={opt.value}
                htmlFor={itemId}
                className="flex cursor-pointer items-center justify-between gap-2 rounded-xl border border-border/70 bg-background/60 px-3 py-2 text-xs font-medium text-muted-foreground transition-colors hover:border-border hover:bg-background/90 has-[[data-state=checked]]:border-primary/50 has-[[data-state=checked]]:bg-primary/10 has-[[data-state=checked]]:text-foreground has-[[data-disabled]]:cursor-not-allowed has-[[data-disabled]]:opacity-65"
              >
                <span className="flex min-w-0 items-center gap-2">
                  <RadioGroupItem id={itemId} value={String(opt.value)} />
                  <span className="truncate tabular-nums">{opt.label}</span>
                </span>
                {opt.isDefault === true && (
                  <span className="shrink-0 text-[11px] font-normal text-muted-foreground/80">默认</span>
                )}
              </Label>
            );
          })}
        </RadioGroup>
      </fieldset>
    </div>
  );
}
