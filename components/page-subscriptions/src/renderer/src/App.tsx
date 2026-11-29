/**
 * 订阅管理子页面：查看所有订阅实体状态、突出展示正在直播的实体直播间并支持一键新增订阅。
 */

import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type ReactElement,
} from "react";
import {
  Button,
  EmptyState,
  ErrorBanner,
  PageHeader,
  PageShell,
  ProgressBar,
} from "@demo/ui";
import {
  BellRing,
  Check,
  Plus,
  Radio,
  RefreshCw,
  Search,
  Tv,
  Users,
} from "lucide-react";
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
  unsubscribe,
  type RefreshError,
  type SubscribedEntity,
} from "./api";
import { EntityGrid } from "./EntityGrid";
import { LiveRoomsSection } from "./LiveRoomsSection";
import { SubscribeDialog } from "./SubscribeDialog";

type StatusFilter = "all" | "live" | "offline" | "other";

const AUTO_REFRESH_MS = 60_000;

export function App(): ReactElement {
  const [entities, setEntities] = useState<SubscribedEntity[] | null>(null);
  const [platformFilter, setPlatformFilter] = useState<string | null>(null);
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("all");
  const [keyword, setKeyword] = useState("");
  const [refreshing, setRefreshing] = useState(false);
  const [refreshingKey, setRefreshingKey] = useState<string | null>(null);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [lastCheckedAt, setLastCheckedAt] = useState<number>(0);
  const [refreshErrors, setRefreshErrors] = useState<RefreshError[]>([]);
  const [actionError, setActionError] = useState<string | null>(null);
  const [statusNotice, setStatusNotice] = useState("");
  const [dialogOpen, setDialogOpen] = useState(false);
  const [isDark, setIsDark] = useState(() =>
    document.documentElement.classList.contains("dark"),
  );
  const lastCheckRef = useRef(0);

  useEffect(() => {
    const obs = new MutationObserver(() => {
      setIsDark(document.documentElement.classList.contains("dark"));
    });
    obs.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["class"],
    });
    return () => obs.disconnect();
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
        if (list.length > 0) {
          void doRefresh();
        }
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
      if (document.visibilityState === "visible" && (entities?.length ?? 0) > 0) {
        void doRefresh();
      }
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
  const platforms = useMemo(
    () => Array.from(new Set(allItems.map((e) => e.platform))),
    [allItems],
  );

  const liveAll = useMemo(
    () => allItems.filter((e) => e.liveStatus === "live"),
    [allItems],
  );
  const offlineCount = useMemo(
    () => allItems.filter((e) => e.liveStatus === "offline").length,
    [allItems],
  );

  const filteredByPlatformAndKw = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return allItems.filter((e) => {
      if (platformFilter !== null && e.platform !== platformFilter) return false;
      if (q === "") return true;
      const haystack = `${e.name} ${e.liveTitle ?? ""} ${e.roomId ?? ""} ${e.uid ?? ""}`.toLowerCase();
      return haystack.includes(q);
    });
  }, [allItems, platformFilter, keyword]);

  const liveFiltered = useMemo(
    () =>
      filteredByPlatformAndKw
        .filter((e) => e.liveStatus === "live")
        .sort((a, b) => (b.liveOnline ?? 0) - (a.liveOnline ?? 0)),
    [filteredByPlatformAndKw],
  );

  const gridEntities = useMemo(() => {
    const rank = (e: SubscribedEntity): number => {
      if (e.liveStatus === "live") return e.isRecord ? 1 : 0;
      if (e.liveStatus === "offline") return 2;
      if (e.liveStatus === "unsupported") return 4;
      return 3;
    };
    return filteredByPlatformAndKw
      .filter((e) => {
        if (statusFilter === "live") return e.liveStatus === "live";
        if (statusFilter === "offline") return e.liveStatus === "offline";
        if (statusFilter === "other") {
          return e.liveStatus !== "live" && e.liveStatus !== "offline";
        }
        return true;
      })
      .sort((a, b) => {
        const diff = rank(a) - rank(b);
        if (diff !== 0) return diff;
        if (a.liveStatus === "live" && b.liveStatus === "live") {
          return (b.liveOnline ?? 0) - (a.liveOnline ?? 0);
        }
        return b.addedAt - a.addedAt;
      });
  }, [filteredByPlatformAndKw, statusFilter]);

  const handlePlay = (entity: SubscribedEntity): void => {
    setActionError(null);
    void playLiveRoom(entity).catch((err: unknown) => {
      setActionError(err instanceof Error ? err.message : String(err));
    });
  };

  const handleOpenProfile = (entity: SubscribedEntity): void => {
    setActionError(null);
    void openEntityProfile(entity).catch((err: unknown) => {
      setActionError(err instanceof Error ? err.message : String(err));
    });
  };

  const handleUnsubscribe = (entity: SubscribedEntity): void => {
    setActionError(null);
    void unsubscribe(entity.key)
      .then(() => setStatusNotice(`已取消订阅 ${entity.name}`))
      .catch((err: unknown) => {
        setActionError(err instanceof Error ? err.message : String(err));
      });
  };

  return (
    <PageShell innerClassName="gap-7 pb-10">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span className="inline-flex items-center gap-2 rounded-full border border-border/70 bg-card/80 px-3 py-1 text-xs font-medium shadow-2xs backdrop-blur-xs">
          <span
            className={
              liveAll.length > 0
                ? "size-2 animate-pulse rounded-full bg-red-500"
                : "size-2 rounded-full bg-emerald-500"
            }
          />
          <span className="tabular-nums">
            正在直播 {liveAll.length} · 共 {allItems.length} 个订阅
          </span>
          {lastCheckedAt > 0 && (
            <span className="text-muted-foreground tabular-nums">
              · {formatTime(lastCheckedAt)}
            </span>
          )}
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
            <Tv className="size-3.5" />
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
            <RefreshCw className={`size-3.5${refreshing ? " animate-spin" : ""}`} />
            刷新状态
          </Button>
          <Button
            type="button"
            size="sm"
            className="h-8 gap-1.5 rounded-xl text-xs"
            onClick={() => setDialogOpen(true)}
          >
            <Plus className="size-3.5" />
            添加订阅
          </Button>
        </div>
      </div>

      <PageHeader
        eyebrow="Subscriptions Hub"
        icon={<BellRing className="size-5" />}
        title="我的订阅"
        description="统一管理多平台关注的主播、UP 主与频道，实时同步开播状态并直达正在直播的直播间。"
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
          description="点击「添加订阅」搜索主播、UP 主或粘贴直播间链接，也可以在「聚合搜索」和「个人主页」一键订阅。"
          className="border-border/80 bg-card/80 shadow-xs backdrop-blur-sm"
          action={
            <div className="flex flex-wrap gap-2">
              <Button size="sm" onClick={() => setDialogOpen(true)}>
                <Plus className="size-3.5" />
                添加订阅
              </Button>
              <Button size="sm" variant="outline" onClick={() => void openPage("search")}>
                <Search className="size-3.5" />
                打开聚合搜索
              </Button>
            </div>
          }
        />
      ) : (
        <>
          <div className="grid gap-3 sm:grid-cols-3">
            <SummaryStatCard
              active={statusFilter === "live"}
              icon={<Radio className="size-4 text-red-500" />}
              label="正在直播"
              value={liveAll.length}
              hint="点击只看直播中实体"
              onClick={() =>
                setStatusFilter((cur) => (cur === "live" ? "all" : "live"))
              }
            />
            <SummaryStatCard
              active={statusFilter === "offline"}
              icon={<Tv className="size-4 text-muted-foreground" />}
              label="未开播"
              value={offlineCount}
              hint="点击筛选未开播"
              onClick={() =>
                setStatusFilter((cur) => (cur === "offline" ? "all" : "offline"))
              }
            />
            <SummaryStatCard
              active={statusFilter === "all"}
              icon={<Users className="size-4 text-primary" />}
              label="全部订阅实体"
              value={allItems.length}
              hint={`覆盖 ${platforms.length} 个平台`}
              onClick={() => setStatusFilter("all")}
            />
          </div>

          <section
            aria-label="筛选订阅实体"
            className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-border/80 bg-card/75 p-3 shadow-xs backdrop-blur-xs"
          >
            <fieldset className="m-0 flex flex-wrap gap-1.5 border-0 p-0" aria-label="按平台筛选">
              <PlatformFilterChip
                active={platformFilter === null}
                namespace="all"
                label="全部平台"
                onClick={() => setPlatformFilter(null)}
              />
              {platforms.map((ns) => (
                <PlatformFilterChip
                  key={ns}
                  active={platformFilter === ns}
                  namespace={ns}
                  label={displayPlatform(ns)}
                  onClick={() => setPlatformFilter(ns)}
                />
              ))}
            </fieldset>

            <input
              type="search"
              aria-label="按名称或房间号过滤订阅"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder="过滤主播名、标题或房号…"
              className="h-8 w-full rounded-xl border border-border bg-background/80 px-3 text-xs outline-none focus-visible:border-primary sm:w-56"
            />
          </section>

          <LiveRoomsSection
            liveEntities={liveFiltered}
            totalSubscribed={allItems.length}
            isDark={isDark}
            onPlay={handlePlay}
            onOpenProfile={handleOpenProfile}
            onUnsubscribe={handleUnsubscribe}
          />

          <EntityGrid
            entities={gridEntities}
            isDark={isDark}
            refreshingKey={refreshingKey}
            onPlay={handlePlay}
            onOpenProfile={handleOpenProfile}
            onRefreshOne={(e) => void doRefresh([e.key])}
            onUnsubscribe={handleUnsubscribe}
          />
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

function SummaryStatCard({
  active,
  icon,
  label,
  value,
  hint,
  onClick,
}: {
  active: boolean;
  icon: ReactElement;
  label: string;
  value: number;
  hint: string;
  onClick: () => void;
}): ReactElement {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={
        "flex items-center justify-between gap-3 rounded-2xl border p-4 text-left shadow-xs transition-all focus-visible:outline-2 focus-visible:outline-primary " +
        (active
          ? "border-primary/60 bg-primary/8"
          : "border-border/80 bg-card/85 hover:border-border")
      }
    >
      <div className="space-y-0.5">
        <p className="text-xs text-muted-foreground">{label}</p>
        <p className="text-2xl font-bold tracking-tight tabular-nums">{value}</p>
        <p className="text-[11px] text-muted-foreground/80">{hint}</p>
      </div>
      <span className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-border/70 bg-background/70">
        {icon}
      </span>
    </button>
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
      ? ({
          "--chip-accent-light": accent.light,
          "--chip-accent-dark": accent.dark,
        } as CSSProperties)
      : undefined;

  return (
    <button
      type="button"
      aria-pressed={active}
      style={style}
      onClick={onClick}
      className={
        "platform-chip inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs transition-all focus-visible:outline-2 focus-visible:outline-primary " +
        (active
          ? "font-semibold text-foreground"
          : "border-border bg-card/85 text-muted-foreground hover:text-foreground")
      }
    >
      {namespace !== "all" && <PlatformIcon namespace={namespace} />}
      <span>{label}</span>
      {active && <Check className="platform-chip-check size-3 shrink-0" strokeWidth={2.5} aria-hidden="true" />}
    </button>
  );
}
