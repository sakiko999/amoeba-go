/** 分页列表共用 hook：首次加载、IntersectionObserver 触底自动翻页与增量重试。 */

import { useCallback, useEffect, useRef, useState, type RefObject } from "react";

export interface PaginatedPage<T> {
  items: T[];
  hasMore?: boolean;
  cursor?: string;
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

export function usePaginatedFeed<T>(
  fetcher: (cursor?: string) => Promise<PaginatedPage<T>>,
): PaginatedFeedState<T> {
  const [items, setItems] = useState<T[]>([]);
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState<"first" | "more" | null>("first");
  const [error, setError] = useState<string | null>(null);
  const [nearEnd, setNearEnd] = useState(false);
  const generation = useRef(0);
  const sentinel = useRef<HTMLDivElement | null>(null);

  const load = useCallback(
    async (next: string | undefined) => {
      const gen = ++generation.current;
      setLoading(next === undefined ? "first" : "more");
      setError(null);
      try {
        const res = await fetcher(next);
        if (gen !== generation.current) return;
        setItems((prev) => (next === undefined ? res.items : [...prev, ...res.items]));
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
      { rootMargin: "600px 0px" },
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (
      !nearEnd ||
      !hasMore ||
      cursor === undefined ||
      cursor === "" ||
      loading !== null ||
      error !== null
    ) {
      return;
    }
    void load(cursor);
  }, [cursor, error, hasMore, load, loading, nearEnd]);

  const loadMore = useCallback(() => {
    void load(cursor);
  }, [cursor, load]);

  const retry = useCallback(() => {
    void load(items.length === 0 ? undefined : cursor);
  }, [cursor, items.length, load]);

  return { items, hasMore, loading, error, sentinel, loadMore, retry };
}
