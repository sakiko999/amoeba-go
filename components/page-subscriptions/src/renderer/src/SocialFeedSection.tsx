/**
 * 社交媒体动态板块：聚合微博/小红书/抖音/B站关注作者的动态信息流，支持形态筛选、作者筛选、瀑布流与触底自动翻页。
 */

import { useCallback, useEffect, useMemo, useRef, useState, type ReactElement } from "react";
import {
  Button,
  CardGridSkeleton,
  EmptyState,
  ErrorBanner,
  FilterPillGroup,
  ProgressBar,
  SectionHeader,
  SocialDetailDialog,
  Spinner,
} from "@demo/ui";
import { Plus, RefreshCw, Sparkles } from "lucide-react";
import { PlatformIcon, platformCssColor } from "platform-icons";
import {
  displayPlatform,
  fetchSocialDetail,
  fetchSocialFeed,
  fetchSocialMore,
  formatTime,
  playSocialVideo,
  socialEntryKey,
  supportsSocial,
  type RefreshError,
  type SocialEntry,
  type SocialItem,
  type SocialSource,
  type SubscribedEntity,
} from "./api";
import { MasonryWaterfall } from "./MasonryWaterfall";
import { SocialCard } from "./SocialCard";

type ContentFilter = "all" | "media" | "multi" | "video" | "text";

const CONTENT_FILTERS: { id: ContentFilter; label: string; test: (e: SocialEntry) => boolean }[] = [
  { id: "all", label: "全部", test: () => true },
  { id: "media", label: "图文", test: (e) => (e.item.images?.length ?? 0) > 0 },
  { id: "multi", label: "多图", test: (e) => (e.item.images?.length ?? 0) > 1 },
  {
    id: "video",
    label: "视频",
    test: (e) =>
      Boolean(e.item.video) ||
      Boolean(e.item.hasVideo) ||
      (e.item.images?.some((img) => Boolean(img.liveVideo)) ?? false),
  },
  {
    id: "text",
    label: "纯文字",
    test: (e) => (e.item.images?.length ?? 0) === 0 && !e.item.video && !e.item.hasVideo,
  },
];

const AUTO_PAGE_INTERVAL_MS = 800;

interface SocialFeedSectionProps {
  active: boolean;
  entities: SubscribedEntity[];
  platformFilter: string | null;
  keyword: string;
  onOpenProfile: (entity: SubscribedEntity) => void;
  onAddSubscription: () => void;
}

export function SocialFeedSection({
  active,
  entities,
  platformFilter,
  keyword,
  onOpenProfile,
  onAddSubscription,
}: SocialFeedSectionProps): ReactElement {
  const [items, setItems] = useState<SocialEntry[]>([]);
  const [sources, setSources] = useState<SocialSource[]>([]);
  const [fetchedAt, setFetchedAt] = useState(0);
  const [loading, setLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [nearEnd, setNearEnd] = useState(false);
  const [autoPaused, setAutoPaused] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [partialErrors, setPartialErrors] = useState<RefreshError[]>([]);
  const [authorFilter, setAuthorFilter] = useState<string | null>(null);
  const [contentFilter, setContentFilter] = useState<ContentFilter>("all");
  const [activeEntry, setActiveEntry] = useState<SocialEntry | null>(null);
  const sentinelRef = useRef<HTMLDivElement | null>(null);
  const lastLoadMoreAtRef = useRef(0);
  const itemsRef = useRef<SocialEntry[]>(items);
  itemsRef.current = items;

  const socialEntities = useMemo(() => entities.filter(supportsSocial), [entities]);
  const entitySignature = useMemo(
    () => socialEntities.map((e) => e.key).sort().join(","),
    [socialEntities],
  );

  const loadFeed = useCallback(async (force: boolean) => {
    setLoading(true);
    setError(null);
    setAutoPaused(false);
    try {
      const res = await fetchSocialFeed(force);
      setItems(res.items);
      setSources(res.sources);
      setFetchedAt(res.fetchedAt);
      setPartialErrors(res.errors ?? []);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (entitySignature === "") {
      setItems([]);
      setSources([]);
      setPartialErrors([]);
      return;
    }
    void loadFeed(false);
  }, [entitySignature, loadFeed]);

  const filteredItems = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    const predicate = CONTENT_FILTERS.find((f) => f.id === contentFilter)?.test ?? (() => true);
    return items.filter((entry) => {
      if (platformFilter !== null && entry.platform !== platformFilter) return false;
      if (authorFilter !== null && entry.entityKey !== authorFilter) return false;
      if (!predicate(entry)) return false;
      if (q === "") return true;
      const hay = `${entry.entityName} ${entry.item.title} ${entry.item.content ?? ""}`.toLowerCase();
      return hay.includes(q);
    });
  }, [authorFilter, contentFilter, items, keyword, platformFilter]);

  const loadableSources = useMemo(
    () =>
      sources.filter((s) => {
        if (!s.hasMore || !s.cursor) return false;
        if (platformFilter !== null && s.platform !== platformFilter) return false;
        if (authorFilter !== null && s.entityKey !== authorFilter) return false;
        return true;
      }),
    [authorFilter, platformFilter, sources],
  );

  const handleLoadMore = useCallback(async (manual = false): Promise<void> => {
    if (loadingMore || loadableSources.length === 0) return;
    setLoadingMore(true);
    setError(null);
    if (manual) setAutoPaused(false);
    try {
      const results = await Promise.allSettled(
        loadableSources.map((src) => fetchSocialMore(src.entityKey, src.cursor ?? "")),
      );
      lastLoadMoreAtRef.current = Date.now();
      const nextEntries: SocialEntry[] = [];
      const srcUpdates = new Map<string, { hasMore: boolean; cursor: string; added: number }>();
      for (const res of results) {
        if (res.status === "fulfilled") {
          nextEntries.push(...res.value.items);
          srcUpdates.set(res.value.entityKey, {
            hasMore: res.value.hasMore,
            cursor: res.value.cursor ?? "",
            added: res.value.items.length,
          });
        }
      }
      const existingKeys = new Set(itemsRef.current.map(socialEntryKey));
      const uniqueAdded = nextEntries.filter((e) => {
        const k = socialEntryKey(e);
        if (existingKeys.has(k)) return false;
        existingKeys.add(k);
        return true;
      });
      if (uniqueAdded.length > 0) {
        setItems((cur) => [...cur, ...uniqueAdded]);
      } else {
        setAutoPaused(true);
      }
      setSources((cur) =>
        cur.map((src) => {
          const up = srcUpdates.get(src.entityKey);
          return up
            ? { ...src, hasMore: up.hasMore, cursor: up.cursor, count: src.count + up.added }
            : src;
        }),
      );
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : String(err));
      setAutoPaused(true);
    } finally {
      setLoadingMore(false);
    }
  }, [loadableSources, loadingMore]);

  useEffect(() => {
    const node = sentinelRef.current;
    if (node === null) return;
    const observer = new IntersectionObserver(
      ([entry]) => setNearEnd(entry?.isIntersecting ?? false),
      { rootMargin: "240px 0px" },
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (
      !active ||
      !nearEnd ||
      autoPaused ||
      loading ||
      loadingMore ||
      error !== null ||
      loadableSources.length === 0
    ) {
      return;
    }
    const waitMs = Math.max(0, AUTO_PAGE_INTERVAL_MS - (Date.now() - lastLoadMoreAtRef.current));
    if (waitMs === 0) {
      void handleLoadMore(false);
      return;
    }
    const timer = window.setTimeout(() => {
      void handleLoadMore(false);
    }, waitMs);
    return () => window.clearTimeout(timer);
  }, [active, autoPaused, error, handleLoadMore, loadableSources.length, loading, loadingMore, nearEnd]);

  const openAuthorByEntry = (entry: SocialEntry): void => {
    const matched = entities.find((e) => e.key === entry.entityKey);
    if (matched !== undefined) {
      onOpenProfile(matched);
    }
  };

  const loadSocialItemDetail = useCallback(
    (item: SocialItem) => {
      if (activeEntry === null) return Promise.resolve(item);
      return fetchSocialDetail(activeEntry.platform, item);
    },
    [activeEntry],
  );

  if (socialEntities.length === 0) {
    return (
      <section aria-label="社交媒体" className="space-y-4">
        <SectionHeader eyebrow="Social Stream" icon={<Sparkles className="size-4" />} title="社交媒体" />
        <EmptyState
          icon={<Sparkles />}
          title="还没有支持社交动态的订阅"
          description="关注微博博主、小红书作者、抖音创作者或带有 UID 的 B 站 UP 主后，这里会自动聚合展示其最新视频、实况图与图文瀑布流。"
          className="border-border/80 bg-card/80 shadow-xs"
          action={
            <Button type="button" size="sm" className="rounded-xl" onClick={onAddSubscription}>
              <Plus className="size-3.5" />
              添加关注账号
            </Button>
          }
        />
      </section>
    );
  }

  return (
    <section aria-label="社交媒体" className="space-y-4">
      <SectionHeader
        eyebrow="Social Stream"
        icon={<Sparkles className="size-4 text-primary" aria-hidden="true" />}
        title="社交媒体"
        count={filteredItems.length}
        meta={fetchedAt > 0 ? <span>更新于 {formatTime(fetchedAt)}</span> : undefined}
        action={
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={loading}
            onClick={() => void loadFeed(true)}
            className="h-8 gap-1.5 rounded-xl text-xs"
          >
            <RefreshCw className={`size-3.5${loading ? " animate-spin" : ""}`} />
            刷新动态
          </Button>
        }
      />

      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <FilterPillGroup<ContentFilter>
          ariaLabel="按内容形态筛选"
          options={CONTENT_FILTERS.map((f) => ({ id: f.id, label: f.label }))}
          value={contentFilter}
          onChange={setContentFilter}
        />

        {sources.length > 1 && (
          <FilterPillGroup<string>
            size="sm"
            ariaLabel="按关注作者筛选"
            value={authorFilter ?? "__all__"}
            onChange={(next) =>
              setAuthorFilter(next === "__all__" || next === authorFilter ? null : next)
            }
            options={[
              { id: "__all__", label: "全部作者" },
              ...sources.map((src) => ({
                id: src.entityKey,
                label: src.name,
                icon: <PlatformIcon namespace={src.platform} />,
                count: src.error ? undefined : src.count,
                hasError: Boolean(src.error),
                title: src.error ? `${src.name} 拉取失败：${src.error}` : src.name,
              })),
            ]}
          />
        )}
      </div>

      {error !== null && <ErrorBanner title="社交动态加载失败" message={error} onRetry={() => void loadFeed(true)} />}
      {partialErrors.length > 0 && (
        <ErrorBanner
          title="部分作者动态同步异常"
          message={partialErrors.map((e) => `${displayPlatform(e.platform)}: ${e.message}`).join("；")}
          onRetry={() => void loadFeed(true)}
        />
      )}

      {loading && items.length === 0 ? (
        <div className="space-y-4">
          <ProgressBar label="正在聚合各平台动态与图文笔记" />
          <CardGridSkeleton count={6} columns={3} itemHeightClass="h-48" />
        </div>
      ) : filteredItems.length === 0 ? (
        <EmptyState
          variant="compact"
          title={
            items.length === 0
              ? "暂无可展示的公开动态或笔记"
              : "当前筛选条件下没有匹配的动态，切回「全部」查看。"
          }
        />
      ) : (
        <MasonryWaterfall
          entries={filteredItems}
          filterKey={`${platformFilter ?? ""}|${authorFilter ?? ""}|${contentFilter}|${keyword}`}
          getKey={socialEntryKey}
          renderEntry={(entry) => (
            <SocialCard
              entry={entry}
              onOpenDetail={(e) => setActiveEntry(e)}
              onOpenAuthor={openAuthorByEntry}
            />
          )}
        />
      )}

      <div ref={sentinelRef} className="h-px w-full" aria-hidden="true" />

      {loadableSources.length > 0 && (
        <div className="flex justify-center pt-1">
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={loadingMore || loading}
            onClick={() => void handleLoadMore(true)}
            className="min-w-32 rounded-xl text-xs"
          >
            {loadingMore ? (
              <>
                <Spinner className="size-3.5" />
                正在加载…
              </>
            ) : (
              "加载更多动态"
            )}
          </Button>
        </div>
      )}

      <SocialDetailDialog<SocialItem>
        key={activeEntry ? socialEntryKey(activeEntry) : "closed"}
        item={activeEntry?.item ?? null}
        platform={activeEntry?.platform ?? ""}
        platformLabel={activeEntry ? displayPlatform(activeEntry.platform) : undefined}
        accentColor={activeEntry ? platformCssColor(activeEntry.platform) : undefined}
        authorName={
          activeEntry
            ? activeEntry.entityName || activeEntry.item.author?.name || "动态"
            : undefined
        }
        authorAvatar={
          activeEntry
            ? activeEntry.item.author?.avatar || activeEntry.entityAvatar
            : undefined
        }
        onClose={() => setActiveEntry(null)}
        loadDetail={loadSocialItemDetail}
        onOpenAuthor={activeEntry ? () => openAuthorByEntry(activeEntry) : undefined}
        onOpenPlayer={
          activeEntry
            ? (shown) => void playSocialVideo({ ...activeEntry, item: shown })
            : undefined
        }
      />
    </section>
  );
}
