/** 分页列表共用 hook：首次加载、IntersectionObserver 触底自动翻页、去重与防自旋节流。 */

import { useCallback, useEffect, useRef, useState, type RefObject } from "react";

export interface PaginatedPage<T> {
  items: T[];
  hasMore?: boolean;
  cursor?: string;
}

export interface PaginatedFeedOptions {
  rootMargin?: string;
  minIntervalMs?: number;
}

export interface PaginatedFeedState<T> {
  items: T[];
  hasMore: boolean;
  loading: "first" | "more" | null;
  error: string | null;
  sentinel: RefObject<HTMLDivElement | null>;
  loadMore: () => void;
  retry: () => void;
}

export function usePaginatedFeed<T extends { id: string }>(
  fetcher: (cursor?: string) => Promise<PaginatedPage<T>>,
  options?: PaginatedFeedOptions,
): PaginatedFeedState<T> {
  const rootMargin = options?.rootMargin ?? "600px 0px";
  const minIntervalMs = options?.minIntervalMs ?? 0;

  const [items, setItems] = useState<T[]>([]);
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState<"first" | "more" | null>("first");
  const [error, setError] = useState<string | null>(null);
  const [nearEnd, setNearEnd] = useState(false);
  const [autoPaused, setAutoPaused] = useState(false);
  const generation = useRef(0);
  const seenIds = useRef(new Set<string>());
  const lastFetchAt = useRef(0);
  const sentinel = useRef<HTMLDivElement | null>(null);

  const load = useCallback(
    async (next: string | undefined) => {
      const gen = ++generation.current;
      setLoading(next === undefined ? "first" : "more");
      setError(null);
      if (next === undefined) setAutoPaused(false);
      try {
        const res = await fetcher(next);
        if (gen !== generation.current) return;
        lastFetchAt.current = Date.now();
        if (next === undefined) {
          const nextSeen = new Set<string>();
          const unique = res.items.filter((item) => {
            if (nextSeen.has(item.id)) return false;
            nextSeen.add(item.id);
            return true;
          });
          seenIds.current = nextSeen;
          setItems(unique);
        } else {
          const added = res.items.filter((item) => {
            if (seenIds.current.has(item.id)) return false;
            seenIds.current.add(item.id);
            return true;
          });
          if (added.length > 0) {
            setItems((prev) => [...prev, ...added]);
          } else {
            setAutoPaused(true);
          }
        }
        setCursor(res.cursor);
        setHasMore(res.hasMore === true || (res.cursor !== undefined && res.cursor !== ""));
      } catch (err: unknown) {
        if (gen !== generation.current) return;
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        if (gen === generation.current) setLoading(null);
      }
    },
    [fetcher],
  );

  useEffect(() => {
    void load(undefined);
    return () => {
      generation.current += 1;
    };
  }, [load]);

  useEffect(() => {
    const node = sentinel.current;
    if (node === null) return;
    const observer = new IntersectionObserver(
      ([entry]) => setNearEnd(entry?.isIntersecting ?? false),
      { rootMargin },
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, [rootMargin]);

  useEffect(() => {
    if (
      !nearEnd ||
      autoPaused ||
      !hasMore ||
      cursor === undefined ||
      cursor === "" ||
      loading !== null ||
      error !== null
    ) {
      return;
    }
    const waitMs = minIntervalMs > 0 ? Math.max(0, minIntervalMs - (Date.now() - lastFetchAt.current)) : 0;
    if (waitMs === 0) {
      void load(cursor);
      return;
    }
    const timer = window.setTimeout(() => {
      void load(cursor);
    }, waitMs);
    return () => window.clearTimeout(timer);
  }, [autoPaused, cursor, error, hasMore, load, loading, minIntervalMs, nearEnd]);

  const loadMore = useCallback(() => {
    setAutoPaused(false);
    void load(cursor);
  }, [cursor, load]);

  const retry = useCallback(() => {
    setAutoPaused(false);
    void load(items.length === 0 ? undefined : cursor);
  }, [cursor, items.length, load]);

  return { items, hasMore, loading, error, sentinel, loadMore, retry };
}
