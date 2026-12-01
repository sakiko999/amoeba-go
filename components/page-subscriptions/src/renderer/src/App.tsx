/**
 * 订阅管理中心：通过可扩展板块注册表组织「直播间 / 订阅实体列表 / 社交媒体」等板块，
 * 并统一维护开播巡检、平台/关键词筛选与状态通知。
 */

import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type ReactElement,
} from "react";
import { Button, EmptyState, ErrorBanner, PageHeader, PageShell, ProgressBar } from "@demo/ui";
import { BellRing, Check, Plus, RefreshCw, Search, Tv } from "lucide-react";
import { PlatformIcon } from "platform-icons";
import {
  chipAccents,
  displayPlatform,
  formatTime,
  listSubscriptions,
  onSubscriptionsChanged,
  openEntityProfile,
  openPage,
  playLiveRoom,
  refreshSubscriptions,
  supportsSocial,
  unsubscribe,
  type RefreshError,
  type SubscribedEntity,
} from "./api";
import { EntityGrid, type EntityStatusFilter } from "./EntityGrid";
import { LiveRoomsSection } from "./LiveRoomsSection";
import { SUBSCRIPTION_SECTIONS, type SubscriptionSectionId } from "./sections";
import { SocialFeedSection } from "./SocialFeedSection";
import { SubscribeDialog } from "./SubscribeDialog";

const AUTO_REFRESH_MS = 60_000;

export function App(): ReactElement {
  const [entities, setEntities] = useState<SubscribedEntity[] | null>(null);
  const [activeSection, setActiveSection] = useState<SubscriptionSectionId>("live");
  const [visitedSections, setVisitedSections] = useState<Set<SubscriptionSectionId>>(
    () => new Set(["live"]),
  );
  const [platformFilter, setPlatformFilter] = useState<string | null>(null);
  const [statusFilter, setStatusFilter] = useState<EntityStatusFilter>("all");
  const [keyword, setKeyword] = useState("");
  const [refreshing, setRefreshing] = useState(false);
  const [refreshingKey, setRefreshingKey] = useState<string | null>(null);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [lastCheckedAt, setLastCheckedAt] = useState<number>(0);
  const [refreshErrors, setRefreshErrors] = useState<RefreshError[]>([]);
  const [actionError, setActionError] = useState<string | null>(null);
  const [statusNotice, setStatusNotice] = useState("");
  const [dialogOpen, setDialogOpen] = useState(false);
  const [isDark, setIsDark] = useState(() => document.documentElement.classList.contains("dark"));
  const lastCheckRef = useRef(0);

  useEffect(() => {
    const obs = new MutationObserver(() => {
      setIsDark(document.documentElement.classList.contains("dark"));
    });
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });
    return () => obs.disconnect();
  }, []);

  const selectSection = useCallback((id: SubscriptionSectionId) => {
    setActiveSection(id);
    setVisitedSections((prev) => (prev.has(id) ? prev : new Set(prev).add(id)));
  }, []);

  const doRefresh = useCallback(async (keys: string[] = []): Promise<void> => {
    setRefreshing(true);
    setActionError(null);
    if (keys.length === 1) setRefreshingKey(keys[0] ?? null);
    try {
      const res = await refreshSubscriptions(keys);
      setEntities(res.items);
      setLastCheckedAt(res.checkedAt);
      lastCheckRef.current = res.checkedAt;
      setRefreshErrors(res.errors ?? []);
      setStatusNotice(`状态已刷新，当前 ${res.liveCount} 位主播正在直播`);
    } catch (err: unknown) {
      setActionError(err instanceof Error ? err.message : String(err));
    } finally {
      setRefreshing(false);
      setRefreshingKey(null);
    }
  }, []);

  useEffect(() => {
    let alive = true;
    void listSubscriptions()
      .then((list) => {
        if (!alive) return;
        setEntities(list);
        if (list.length > 0) void doRefresh();
      })
      .catch((err: unknown) => {
        if (alive) {
          setActionError(err instanceof Error ? err.message : String(err));
          setEntities([]);
        }
      });
    const off = onSubscriptionsChanged((list) => {
      if (alive) setEntities(list);
    });
    return () => {
      alive = false;
      off();
    };
  }, [doRefresh]);

  useEffect(() => {
    if (!autoRefresh) return;
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible" && (entities?.length ?? 0) > 0) void doRefresh();
    }, AUTO_REFRESH_MS);
    const onVis = (): void => {
      if (
        document.visibilityState === "visible" &&
        (entities?.length ?? 0) > 0 &&
        Date.now() - lastCheckRef.current >= AUTO_REFRESH_MS
      ) {
        void doRefresh();
      }
    };
    document.addEventListener("visibilitychange", onVis);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onVis);
    };
  }, [autoRefresh, entities?.length, doRefresh]);

  const allItems = entities ?? [];
  const allPlatforms = useMemo(() => Array.from(new Set(allItems.map((e) => e.platform))), [allItems]);
  const activeDef = SUBSCRIPTION_SECTIONS.find((s) => s.id === activeSection);
  const platformsFor = activeDef?.platformsFor;
  const visiblePlatforms = useMemo(
    () => (platformsFor ? platformsFor(allItems) : allPlatforms),
    [allItems, allPlatforms, platformsFor],
  );
  const effectivePlatformFilter =
    platformFilter !== null && visiblePlatforms.includes(platformFilter) ? platformFilter : null;

  const liveAll = useMemo(() => allItems.filter((e) => e.liveStatus === "live"), [allItems]);
  const socialCapableCount = useMemo(() => allItems.filter(supportsSocial).length, [allItems]);

  const filteredByPlatformAndKw = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return allItems.filter((e) => {
      if (effectivePlatformFilter !== null && e.platform !== effectivePlatformFilter) return false;
      if (q === "") return true;
      return `${e.name} ${e.liveTitle ?? ""} ${e.roomId ?? ""} ${e.uid ?? ""}`.toLowerCase().includes(q);
    });
  }, [allItems, effectivePlatformFilter, keyword]);

  const statusCounts = useMemo(
    () => ({
      all: filteredByPlatformAndKw.length,
      live: filteredByPlatformAndKw.filter((e) => e.liveStatus === "live").length,
      offline: filteredByPlatformAndKw.filter((e) => e.liveStatus === "offline").length,
      other: filteredByPlatformAndKw.filter((e) => e.liveStatus !== "live" && e.liveStatus !== "offline").length,
    }),
    [filteredByPlatformAndKw],
  );

  const liveFiltered = useMemo(
    () =>
      filteredByPlatformAndKw
        .filter((e) => e.liveStatus === "live")
        .sort((a, b) => (b.liveOnline ?? 0) - (a.liveOnline ?? 0)),
    [filteredByPlatformAndKw],
  );

  const gridEntities = useMemo(() => {
    const rank = (e: SubscribedEntity): number =>
      e.liveStatus === "live" ? (e.isRecord ? 1 : 0) : e.liveStatus === "offline" ? 2 : e.liveStatus === "unsupported" ? 4 : 3;
    return filteredByPlatformAndKw
      .filter((e) =>
        statusFilter === "live"
          ? e.liveStatus === "live"
          : statusFilter === "offline"
            ? e.liveStatus === "offline"
            : statusFilter === "other"
              ? e.liveStatus !== "live" && e.liveStatus !== "offline"
              : true,
      )
      .sort((a, b) => {
        const diff = rank(a) - rank(b);
        if (diff !== 0) return diff;
        if (a.liveStatus === "live" && b.liveStatus === "live") return (b.liveOnline ?? 0) - (a.liveOnline ?? 0);
        return b.addedAt - a.addedAt;
      });
  }, [filteredByPlatformAndKw, statusFilter]);

  const handlePlay = (entity: SubscribedEntity): void => {
    setActionError(null);
    void playLiveRoom(entity).catch((err: unknown) => setActionError(err instanceof Error ? err.message : String(err)));
  };

  const handleOpenProfile = (entity: SubscribedEntity): void => {
    setActionError(null);
    void openEntityProfile(entity).catch((err: unknown) => setActionError(err instanceof Error ? err.message : String(err)));
  };

  const handleUnsubscribe = (entity: SubscribedEntity): void => {
    setActionError(null);
    void unsubscribe(entity.key)
      .then(() => setStatusNotice(`已取消订阅 ${entity.name}`))
      .catch((err: unknown) => setActionError(err instanceof Error ? err.message : String(err)));
  };

  const sectionCounts = { allEntities: allItems, liveCount: liveAll.length, socialCapableCount };

  return (
    <PageShell innerClassName="gap-6 pb-10">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span className="inline-flex items-center gap-2 rounded-full border border-border/70 bg-card/80 px-3 py-1 text-xs font-medium shadow-2xs backdrop-blur-xs">
          <span className={liveAll.length > 0 ? "size-2 animate-pulse rounded-full bg-red-500" : "size-2 rounded-full bg-emerald-500"} />
          <span className="tabular-nums">
            正在直播 {liveAll.length} · 共 {allItems.length} 个订阅
          </span>
          {lastCheckedAt > 0 && <span className="text-muted-foreground tabular-nums">· {formatTime(lastCheckedAt)}</span>}
        </span>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            size="sm"
            variant={autoRefresh ? "secondary" : "outline"}
            className="h-8 gap-1.5 rounded-xl text-xs"
            aria-pressed={autoRefresh}
            onClick={() => setAutoRefresh((v) => !v)}
          >
            <Tv className="size-3.5" aria-hidden="true" />
            {autoRefresh ? "自动巡检开" : "自动巡检关"}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-8 gap-1.5 rounded-xl text-xs"
            disabled={refreshing || allItems.length === 0}
            onClick={() => void doRefresh()}
          >
            <RefreshCw className={`size-3.5${refreshing ? " animate-spin" : ""}`} aria-hidden="true" />
            刷新状态
          </Button>
          <Button type="button" size="sm" className="h-8 gap-1.5 rounded-xl text-xs" onClick={() => setDialogOpen(true)}>
            <Plus className="size-3.5" aria-hidden="true" />
            添加订阅
          </Button>
        </div>
      </div>

      <PageHeader
        eyebrow="Subscriptions Hub"
        icon={<BellRing className="size-5" aria-hidden="true" />}
        title="我的订阅"
        description="一站管理多平台直播间、订阅实体与社交媒体动态瀑布流，按板块专注浏览。"
      />

      {refreshing && <ProgressBar label="正在同步各平台直播状态" />}
      {actionError && <ErrorBanner title="操作失败" message={actionError} />}
      {refreshErrors.length > 0 && (
        <ErrorBanner
          title="部分平台状态同步异常"
          message={refreshErrors.map((e) => `${displayPlatform(e.platform)}: ${e.message}`).join("；")}
          onRetry={() => void doRefresh()}
        />
      )}

      <p role="status" aria-live="polite" className="sr-only">
        {statusNotice}
      </p>

      {entities !== null && allItems.length === 0 ? (
        <EmptyState
          icon={<BellRing />}
          title="还没有任何订阅实体"
          description="点击「添加订阅」搜索主播、UP 主或粘贴主页链接，也可以在「聚合搜索」和「个人主页」一键订阅。"
          className="border-border/80 bg-card/80 shadow-xs backdrop-blur-sm"
          action={
            <div className="flex flex-wrap gap-2">
              <Button type="button" size="sm" onClick={() => setDialogOpen(true)}>
                <Plus className="size-3.5" />
                添加订阅
              </Button>
              <Button type="button" size="sm" variant="outline" onClick={() => void openPage("search")}>
                <Search className="size-3.5" />
                打开聚合搜索
              </Button>
            </div>
          }
        />
      ) : (
        <>
          <SectionNav
            active={activeSection}
            summary={sectionCounts}
            onSelect={selectSection}
          />

          <section
            aria-label="筛选订阅内容"
            className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-border/80 bg-card/75 p-3 shadow-xs backdrop-blur-xs"
          >
            <fieldset className="m-0 flex flex-wrap gap-1.5 border-0 p-0" aria-label="按平台筛选">
              <PlatformFilterChip
                active={effectivePlatformFilter === null}
                namespace="all"
                label="全部平台"
                onClick={() => setPlatformFilter(null)}
              />
              {visiblePlatforms.map((ns) => (
                <PlatformFilterChip
                  key={ns}
                  active={effectivePlatformFilter === ns}
                  namespace={ns}
                  label={displayPlatform(ns)}
                  onClick={() => setPlatformFilter(ns)}
                />
              ))}
            </fieldset>

            <input
              type="search"
              aria-label="按名称、动态或房间号过滤"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder={activeSection === "social" ? "搜索作者或动态正文…" : "过滤主播名、标题或房号…"}
              className="h-8 w-full rounded-xl border border-border bg-background/80 px-3 text-xs outline-none focus-visible:border-primary sm:w-56"
            />
          </section>

          <div role="tabpanel" aria-labelledby="sub-tab-live" hidden={activeSection !== "live"}>
            {visitedSections.has("live") && (
              <LiveRoomsSection
                liveEntities={liveFiltered}
                totalSubscribed={allItems.length}
                refreshing={refreshing}
                isDark={isDark}
                onPlay={handlePlay}
                onOpenProfile={handleOpenProfile}
                onUnsubscribe={handleUnsubscribe}
                onRefresh={() => void doRefresh()}
                onSwitchToEntities={() => selectSection("entities")}
              />
            )}
          </div>

          <div role="tabpanel" aria-labelledby="sub-tab-entities" hidden={activeSection !== "entities"}>
            {visitedSections.has("entities") && (
              <EntityGrid
                entities={gridEntities}
                statusFilter={statusFilter}
                counts={statusCounts}
                isDark={isDark}
                refreshingKey={refreshingKey}
                onStatusFilterChange={setStatusFilter}
                onPlay={handlePlay}
                onOpenProfile={handleOpenProfile}
                onRefreshOne={(e) => void doRefresh([e.key])}
                onUnsubscribe={handleUnsubscribe}
              />
            )}
          </div>

          <div role="tabpanel" aria-labelledby="sub-tab-social" hidden={activeSection !== "social"}>
            {visitedSections.has("social") && (
              <SocialFeedSection
                active={activeSection === "social"}
                entities={allItems}
                platformFilter={effectivePlatformFilter}
                keyword={keyword}
                isDark={isDark}
                onOpenProfile={handleOpenProfile}
                onAddSubscription={() => setDialogOpen(true)}
              />
            )}
          </div>
        </>
      )}

      <SubscribeDialog
        open={dialogOpen}
        entities={allItems}
        onClose={() => setDialogOpen(false)}
        onFeedback={(msg) => setStatusNotice(msg)}
      />
    </PageShell>
  );
}

function SectionNav({
  active,
  summary,
  onSelect,
}: {
  active: SubscriptionSectionId;
  summary: { allEntities: SubscribedEntity[]; liveCount: number; socialCapableCount: number };
  onSelect: (id: SubscriptionSectionId) => void;
}): ReactElement {
  const btnRefs = useRef<Array<HTMLButtonElement | null>>([]);

  useEffect(() => {
    const idx = SUBSCRIPTION_SECTIONS.findIndex((s) => s.id === active);
    btnRefs.current[idx]?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [active]);

  const onKeyDown = (idx: number) => (e: KeyboardEvent<HTMLButtonElement>) => {
    const total = SUBSCRIPTION_SECTIONS.length;
    let next = -1;
    if (e.key === "ArrowRight") next = (idx + 1) % total;
    else if (e.key === "ArrowLeft") next = (idx - 1 + total) % total;
    else if (e.key === "Home") next = 0;
    else if (e.key === "End") next = total - 1;
    if (next >= 0) {
      e.preventDefault();
      btnRefs.current[next]?.focus();
    }
  };

  return (
    <div role="tablist" aria-label="订阅板块" className="section-tablist">
      {SUBSCRIPTION_SECTIONS.map((sec, idx) => {
        const Icon = sec.icon;
        const selected = sec.id === active;
        const badge = sec.badgeValue(summary);
        return (
          <button
            key={sec.id}
            ref={(el) => {
              btnRefs.current[idx] = el;
            }}
            id={`sub-tab-${sec.id}`}
            type="button"
            role="tab"
            aria-selected={selected}
            tabIndex={selected ? 0 : -1}
            onClick={() => onSelect(sec.id)}
            onKeyDown={onKeyDown(idx)}
            className={
              "section-tab inline-flex items-center gap-2 px-3.5 py-2.5 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-primary " +
              (selected ? "text-foreground" : "text-muted-foreground hover:text-foreground")
            }
          >
            <Icon className={`size-4${selected ? " text-primary" : ""}`} aria-hidden="true" />
            <span>{sec.label}</span>
            <span
              className={
                "rounded-full px-1.5 py-0.5 text-[11px] tabular-nums " +
                (selected
                  ? "bg-primary/14 text-primary"
                  : "bg-secondary/75 text-muted-foreground")
              }
            >
              {badge}
            </span>
          </button>
        );
      })}
    </div>
  );
}

function PlatformFilterChip({
  active,
  namespace,
  label,
  onClick,
}: {
  active: boolean;
  namespace: string;
  label: string;
  onClick: () => void;
}): ReactElement {
  const accent = chipAccents(namespace);
  const style: CSSProperties | undefined =
    active && namespace !== "all"
      ? ({ "--chip-accent-light": accent.light, "--chip-accent-dark": accent.dark } as CSSProperties)
      : undefined;

  return (
    <button
      type="button"
      aria-pressed={active}
      style={style}
      onClick={onClick}
      className={
        "platform-chip inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs transition-all focus-visible:outline-2 focus-visible:outline-primary " +
        (active ? "font-semibold text-foreground" : "border-border bg-card/85 text-muted-foreground hover:text-foreground")
      }
    >
      {namespace !== "all" && <PlatformIcon namespace={namespace} />}
      <span>{label}</span>
      {active && <Check className="platform-chip-check size-3 shrink-0" strokeWidth={2.5} aria-hidden="true" />}
    </button>
  );
}
