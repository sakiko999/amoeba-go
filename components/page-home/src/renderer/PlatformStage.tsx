/** 首页直播平台舞台与快捷筛选直达列表。 */

import { useState, type ReactElement } from "react";
import { Badge, Button, EmptyState } from "@demo/ui";
import { ArrowUpRight, Flame, LayoutGrid, SearchX, Tv } from "lucide-react";
import { PlatformIcon, platformColor, platformName } from "platform-icons";
import {
  descriptionOf,
  type PageKind,
  type PlatformHub,
  type PlatformRegion,
} from "./host";

type RegionFilter = "all" | PlatformRegion;

const REGION_TABS: ReadonlyArray<{ id: RegionFilter; label: string }> = [
  { id: "all", label: "全部平台" },
  { id: "cn", label: "国内直播" },
  { id: "global", label: "海外频道" },
];

export function PlatformStage({
  hubs,
  onOpen,
}: {
  hubs: PlatformHub[];
  onOpen: (id: string) => void;
}): ReactElement | null {
  const [region, setRegion] = useState<RegionFilter>("all");
  if (hubs.length === 0) return null;

  const visible =
    region === "all" ? hubs : hubs.filter((hub) => hub.region === region);

  return (
    <section aria-label="直播平台" className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="space-y-0.5">
          <p className="inline-flex items-center gap-1.5 text-[11px] font-semibold tracking-wider text-primary uppercase">
            <Tv className="size-3.5" />
            Live Channels
          </p>
          <div className="flex items-center gap-2">
            <h2 className="text-lg font-semibold tracking-tight">直播平台舞台</h2>
            <Badge variant="secondary" className="tabular-nums">
              {visible.length}
            </Badge>
          </div>
        </div>

        <fieldset
          aria-label="按地区筛选平台"
          className="m-0 inline-flex items-center gap-1 rounded-xl border border-border/80 bg-card/80 p-1 shadow-2xs"
        >
          {REGION_TABS.map((tab) => {
            const active = region === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                aria-pressed={active}
                onClick={() => setRegion(tab.id)}
                className={
                  "rounded-lg px-3 py-1 text-xs font-medium transition-all focus-visible:outline-2 focus-visible:outline-primary " +
                  (active
                    ? "bg-primary text-primary-foreground shadow-xs"
                    : "text-muted-foreground hover:text-foreground")
                }
              >
                {tab.label}
              </button>
            );
          })}
        </fieldset>
      </div>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {visible.map((hub) => (
          <PlatformStageCard key={hub.namespace} hub={hub} onOpen={onOpen} />
        ))}
      </div>
    </section>
  );
}

function PlatformStageCard({
  hub,
  onOpen,
}: {
  hub: PlatformHub;
  onOpen: (id: string) => void;
}): ReactElement {
  const { hot, category } = hub;
  const color = platformColor(hub.namespace);
  const name = platformName(hub.namespace);

  return (
    <article className="group relative flex flex-col gap-4 overflow-hidden rounded-2xl border border-border/80 bg-card/90 p-5 shadow-xs transition-all hover:border-border hover:shadow-md">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-14 -right-14 size-40 rounded-full opacity-20 blur-2xl transition-opacity duration-300 group-hover:opacity-40"
        style={{
          background: `radial-gradient(circle, ${color}, transparent 70%)`,
        }}
      />

      <div className="relative flex items-start gap-3.5">
        <span
          className="flex size-12 shrink-0 items-center justify-center rounded-2xl border shadow-2xs transition-transform duration-200 group-hover:scale-105"
          style={{
            backgroundColor: `color-mix(in oklab, ${color} 14%, transparent)`,
            borderColor: `color-mix(in oklab, ${color} 30%, transparent)`,
          }}
        >
          <PlatformIcon namespace={hub.namespace} />
        </span>

        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex items-center justify-between gap-2">
            <h3 className="truncate text-base font-semibold tracking-tight">
              {name}
            </h3>
            <span className="shrink-0 rounded-full border border-border/70 bg-background/70 px-2 py-0.5 text-[10px] font-medium text-muted-foreground">
              {hub.region === "cn" ? "国内" : "海外"}
            </span>
          </div>
          <p className="line-clamp-2 text-xs leading-relaxed text-muted-foreground">
            {hub.tagline}
          </p>
        </div>
      </div>

      <div className="relative mt-auto flex items-center gap-2 pt-1">
        {hot !== undefined && (
          <Button
            type="button"
            size="sm"
            variant="secondary"
            className="h-8 flex-1 gap-1.5 rounded-xl text-xs font-medium"
            onClick={() => onOpen(hot.id)}
          >
            <Flame className="size-3.5 text-orange-500" />
            热门直播
          </Button>
        )}
        {category !== undefined && (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-8 flex-1 gap-1.5 rounded-xl bg-background/50 text-xs font-medium"
            onClick={() => onOpen(category.id)}
          >
            <LayoutGrid className="size-3.5 text-muted-foreground" />
            全部分区
          </Button>
        )}
      </div>
    </article>
  );
}

export function QuickMatchResults({
  query,
  matches,
  onOpen,
  onClear,
}: {
  query: string;
  matches: PageKind[];
  onOpen: (id: string) => void;
  onClear: () => void;
}): ReactElement {
  if (matches.length === 0) {
    return (
      <EmptyState
        icon={<SearchX />}
        title={`没有匹配「${query.trim()}」的页面`}
        description="可以尝试输入 B站、斗鱼、虎牙、抖音、Twitch、YouTube、热门、分区或搜索"
        action={
          <Button size="sm" variant="outline" onClick={onClear}>
            清空筛选条件
          </Button>
        }
      />
    );
  }

  return (
    <section aria-label="快捷跳转匹配" className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <p className="text-xs font-medium text-muted-foreground">
          找到 <span className="text-foreground tabular-nums">{matches.length}</span>{" "}
          个匹配入口（按 Enter 直接打开第一项）
        </p>
        <Button size="sm" variant="ghost" className="h-7 px-2 text-xs" onClick={onClear}>
          返回首页视图
        </Button>
      </div>

      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {matches.map((kind, index) => {
          const ns = kind.id.replace(/-(hot|category)$/, "");
          const isFirst = index === 0;
          return (
            <article
              key={kind.id}
              className={
                "group relative flex flex-col gap-2 rounded-2xl border bg-card p-4 shadow-xs transition-all hover:border-primary/50 hover:shadow-sm " +
                (isFirst ? "border-primary/45 ring-1 ring-primary/20" : "")
              }
            >
              <div className="flex items-center gap-3">
                <span className="flex size-9 shrink-0 items-center justify-center rounded-xl border border-border/70 bg-background/70">
                  <PlatformIcon namespace={ns} />
                </span>
                <div className="min-w-0 flex-1">
                  <h3 className="truncate text-sm font-semibold">
                    <button
                      type="button"
                      onClick={() => onOpen(kind.id)}
                      className="text-left after:absolute after:inset-0 focus-visible:outline-none"
                    >
                      {kind.title}
                    </button>
                  </h3>
                  <p className="truncate text-xs text-muted-foreground">
                    {descriptionOf(kind.id)}
                  </p>
                </div>
                {isFirst ? (
                  <Badge variant="secondary" className="shrink-0 text-[10px]">
                    Enter
                  </Badge>
                ) : (
                  <ArrowUpRight className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5" />
                )}
              </div>
            </article>
          );
        })}
      </div>
    </section>
  );
}
