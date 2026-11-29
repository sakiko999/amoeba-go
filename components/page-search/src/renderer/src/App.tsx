/**
 * 聚合搜索页：Broadcast Studio 风格指挥栏 + 平台筛选 chips + 流式搜索进度条 + 分组结果。
 * 流式：Search.Query 每平台完成推一条分组，边到边填；新搜索/取消经世代计数 +
 * channel.close() 使旧调用取消且旧回调失效；卸载同样取消。
 */

import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import {
  Badge,
  Button,
  CardGridSkeleton,
  EmptyState,
  ErrorBanner,
  PageShell,
  ProgressBar,
  SectionHeader,
} from "@demo/ui";
import { Flame, LayoutGrid, Search, Sparkles, Tv } from "lucide-react";
import { PlatformIcon, platformColor, platformName as iconPlatformName } from "platform-icons";
import * as api from "./api";
import {
  listSubscriptions,
  onSubscriptionsChanged,
  openPage,
  type PlatformGroup,
  type QueryParams,
  type SubscribedEntity,
} from "./api";
import { PlatformChips } from "./PlatformChips";
import { platformName } from "./platforms";
import { ResultGroup } from "./ResultGroup";
import { SearchBar } from "./SearchBar";

type Phase = "idle" | "searching" | "done";

const LIVE_HUBS = [
  { ns: "bili", tagline: "二次元、赛事与虚拟主播" },
  { ns: "douyu", tagline: "电竞赛事与主机游戏" },
  { ns: "huya", tagline: "网游竞技与蓝光频道" },
  { ns: "douyin", tagline: "实时达人与热门才艺" },
  { ns: "twitch", tagline: "全球电竞与速通社区" },
  { ns: "youtube", tagline: "全球创作者与音乐现场" },
] as const;

const PREVIEW_PLATFORMS = [
  "bili",
  "douyu",
  "huya",
  "douyin",
  "twitch",
  "youtube",
  "apple",
  "weibo",
  "xhs",
  "douban",
] as const;

function upsertGroup(
  groups: PlatformGroup[],
  next: PlatformGroup,
): PlatformGroup[] {
  const idx = groups.findIndex((g) => g.namespace === next.namespace);
  if (idx < 0) return [...groups, next];
  const copy = groups.slice();
  copy[idx] = next;
  return copy;
}

export function App(): ReactElement {
  const [keyword, setKeyword] = useState("");
  const [sources, setSources] = useState<api.Source[] | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  const [groups, setGroups] = useState<PlatformGroup[]>([]);
  const [subscriptions, setSubscriptions] = useState<SubscribedEntity[]>([]);
  const [phase, setPhase] = useState<Phase>("idle");
  const [issue, setIssue] = useState<string | null>(null);

  const genRef = useRef(0);
  const cancelRef = useRef<(() => void) | null>(null);

  const stopSearch = useCallback((): void => {
    genRef.current += 1;
    cancelRef.current?.();
    cancelRef.current = null;
    setPhase((p) => (p === "searching" ? "done" : p));
  }, []);

  const doSearch = useCallback(
    (platform: string | null): void => {
      const kw = keyword.trim();
      if (kw === "") return;
      stopSearch();
      const gen = genRef.current;
      const params: QueryParams = {
        keyword: kw,
        ...(platform !== null ? { platforms: [platform] } : {}),
      };
      setIssue(null);
      setPhase("searching");
      setGroups([]);
      const handle = api.query(params, (group) => {
        if (gen !== genRef.current) return;
        setGroups((prev) => upsertGroup(prev, group));
      });
      cancelRef.current = handle.cancel;
      handle.done
        .then((result) => {
          if (gen !== genRef.current) return;
          setGroups(result.groups);
          setPhase("done");
        })
        .catch((err: unknown) => {
          if (gen !== genRef.current) return;
          setIssue(`搜索失败：${String(err)}`);
          setPhase("done");
        });
    },
    [keyword, stopSearch],
  );

  const onSelect = useCallback(
    (ns: string | null): void => {
      setSelected(ns);
      if (phase !== "idle") doSearch(ns);
    },
    [phase, doSearch],
  );

  const loadSources = useCallback(async (): Promise<void> => {
    setSources(null);
    setIssue(null);
    try {
      setSources(await api.sources());
    } catch (err) {
      setIssue(`平台列表加载失败：${String(err)}`);
    }
  }, []);

  useEffect(() => {
    void loadSources();
    if (window.mygo === undefined) return;
    let alive = true;
    void listSubscriptions()
      .then((list) => {
        if (alive) setSubscriptions(list);
      })
      .catch(() => {});
    const off = onSubscriptionsChanged((list) => {
      if (alive) setSubscriptions(list);
    });
    return () => {
      alive = false;
      off();
    };
  }, [loadSources]);

  useEffect(() => () => cancelRef.current?.(), []);

  if (window.mygo === undefined) {
    return (
      <PageShell>
        <ErrorBanner
          title="宿主桥接未注入"
          message="window.mygo 未注入 —— 本页需要在 mygo 宿主内打开"
        />
      </PageShell>
    );
  }

  const visibleSources = (sources ?? []).filter(
    (src) => selected === null || src.namespace === selected,
  );
  const searching = phase === "searching";
  const completedCount = visibleSources.filter((src) =>
    groups.some((g) => g.namespace === src.namespace),
  ).length;
  const totalItems = groups.reduce((sum, g) => sum + g.items.length, 0);
  const allFailed =
    phase === "done" &&
    groups.length > 0 &&
    groups.every((g) => g.error !== undefined);

  return (
    <PageShell innerClassName="gap-7 pb-10">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span className="inline-flex items-center gap-2 rounded-full border border-border/70 bg-card/80 px-3 py-1 text-xs font-medium shadow-2xs backdrop-blur-xs">
          <span className="size-2 animate-pulse rounded-full bg-emerald-500" />
          <span>多平台并发检索</span>
          {sources !== null && (
            <span className="text-muted-foreground tabular-nums">
              · 已就绪 {sources.length} 个平台
            </span>
          )}
        </span>
        {phase === "done" && (
          <Badge variant="secondary" className="tabular-nums">
            共 {totalItems} 条结果 · {groups.length} 个平台
          </Badge>
        )}
      </div>

      <section className="space-y-4">
        <div className="space-y-1.5">
          <h1 className="text-2xl font-bold tracking-tight sm:text-3xl">
            全网聚合搜索
          </h1>
          <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">
            并行搜索主播、UP 主、频道与播客，流式返回结果并实时标注直播间状态。
          </p>
        </div>

        <search
          aria-label="搜索控制区"
          className="space-y-3 rounded-2xl border border-border/80 bg-card/80 p-3.5 shadow-sm backdrop-blur-sm"
        >
          <SearchBar
            keyword={keyword}
            onKeywordChange={setKeyword}
            searching={searching}
            onSearch={() => doSearch(selected)}
            onCancel={stopSearch}
          />
          {sources !== null && sources.length > 0 && (
            <PlatformChips
              sources={sources}
              selected={selected}
              onSelect={onSelect}
            />
          )}
          {searching && visibleSources.length > 0 && (
            <ProgressBar
              label="正在并行搜索各平台"
              value={completedCount > 0 ? completedCount : undefined}
              max={visibleSources.length}
              detail={`${completedCount} / ${visibleSources.length} 个平台已响应`}
              className="pt-1"
            />
          )}
          {phase === "done" && (
            <p role="status" aria-live="polite" className="sr-only">
              搜索完成，共找到 {totalItems} 条结果
            </p>
          )}
        </search>
      </section>

      {issue !== null && (
        <ErrorBanner
          message={issue}
          onRetry={sources === null ? () => void loadSources() : undefined}
        />
      )}

      {phase === "idle" ? (
        <IdleDiscovery />
      ) : (
        <div className="space-y-7">
          {phase === "done" && totalItems === 0 && (
            <EmptyState
              icon={<Search />}
              title={allFailed ? "全部平台搜索失败" : "没有找到相关结果"}
              description={
                allFailed
                  ? "请检查下方各平台分组的具体错误信息"
                  : "可以尝试更换关键词或切换为全部平台"
              }
            />
          )}
          {visibleSources.map((src) => {
            const group = groups.find((g) => g.namespace === src.namespace);
            if (group === undefined) {
              return searching ? (
                <div
                  key={src.namespace}
                  data-testid={`pending-${src.namespace}`}
                  className="space-y-3"
                >
                  <SectionHeader
                    icon={<PlatformIcon namespace={src.namespace} />}
                    title={platformName(src.namespace, src.label)}
                    meta={<span>搜索中…</span>}
                  />
                  <CardGridSkeleton
                    count={2}
                    columns={2}
                    itemHeightClass="h-28"
                  />
                </div>
              ) : null;
            }
            return <ResultGroup key={src.namespace} group={group} subscriptions={subscriptions} />;
          })}
        </div>
      )}
    </PageShell>
  );
}

function IdleDiscovery(): ReactElement {
  return (
    <div className="space-y-7">
      <div className="relative overflow-hidden rounded-2xl border border-border/80 bg-card/85 p-6 shadow-xs">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -top-16 -right-16 size-56 rounded-full bg-primary/15 blur-3xl"
        />
        <div className="relative flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="space-y-1.5">
            <p className="inline-flex items-center gap-1.5 text-[11px] font-semibold tracking-wider text-primary uppercase">
              <Sparkles className="size-3.5" />
              Ready to Search
            </p>
            <h2 className="text-lg font-semibold tracking-tight">
              输入关键词，一键并发穿透 10 个内容源
            </h2>
            <p className="max-w-xl text-xs leading-relaxed text-muted-foreground">
              支持主播名、房间号、B 站 UID 或链接直查；点击结果卡片即可打开创作者个人主页与实时直播间。
            </p>
          </div>
          <div className="flex flex-wrap gap-2 sm:max-w-64 sm:justify-end">
            {PREVIEW_PLATFORMS.map((ns) => (
              <span
                key={ns}
                className="flex size-8 items-center justify-center rounded-xl border border-border/70 bg-background/80 shadow-2xs"
              >
                <PlatformIcon namespace={ns} />
              </span>
            ))}
          </div>
        </div>
      </div>

      <section className="space-y-4" aria-label="快捷逛直播">
        <SectionHeader
          eyebrow="Live Channels"
          icon={<Tv className="size-4" />}
          title="快捷逛直播"
          count={LIVE_HUBS.length}
          description="直接打开各平台热门直播或分类导航"
        />
        <div className="grid gap-3.5 sm:grid-cols-2 lg:grid-cols-3">
          {LIVE_HUBS.map((hub) => {
            const color = platformColor(hub.ns);
            return (
              <article
                key={hub.ns}
                className="group relative flex flex-col gap-3.5 overflow-hidden rounded-2xl border border-border/80 bg-card/90 p-4 shadow-xs transition-all hover:border-border hover:shadow-md"
              >
                <div
                  aria-hidden="true"
                  className="pointer-events-none absolute -top-12 -right-12 size-32 rounded-full opacity-15 blur-2xl transition-opacity duration-300 group-hover:opacity-35"
                  style={{
                    background: `radial-gradient(circle, ${color}, transparent 70%)`,
                  }}
                />
                <div className="relative flex items-center gap-3">
                  <span
                    className="flex size-10 shrink-0 items-center justify-center rounded-xl border shadow-2xs"
                    style={{
                      backgroundColor: `color-mix(in oklab, ${color} 14%, transparent)`,
                      borderColor: `color-mix(in oklab, ${color} 30%, transparent)`,
                    }}
                  >
                    <PlatformIcon namespace={hub.ns} />
                  </span>
                  <div className="min-w-0">
                    <h3 className="truncate text-sm font-semibold">
                      {iconPlatformName(hub.ns)}
                    </h3>
                    <p className="truncate text-xs text-muted-foreground">
                      {hub.tagline}
                    </p>
                  </div>
                </div>
                <div className="relative mt-auto flex gap-2">
                  <Button
                    type="button"
                    size="sm"
                    variant="secondary"
                    className="h-7 flex-1 gap-1 rounded-xl text-xs"
                    onClick={() => void openPage(`${hub.ns}-hot`)}
                  >
                    <Flame className="size-3.5 text-orange-500" />
                    热门
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="h-7 flex-1 gap-1 rounded-xl bg-background/50 text-xs"
                    onClick={() => void openPage(`${hub.ns}-category`)}
                  >
                    <LayoutGrid className="size-3.5 text-muted-foreground" />
                    分区
                  </Button>
                </div>
              </article>
            );
          })}
        </div>
      </section>
    </div>
  );
}
