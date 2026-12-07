/** 直播列表：同一 tab 换渠道时重置；滚动接近底部自动翻页，出错后改为手动重试。 */

import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import { Tv } from "lucide-react";
import { Button } from "../components/ui/button";
import { Spinner } from "../components/ui/spinner";
import {
  CardGridSkeleton,
  EmptyState,
  ErrorBanner,
  ProgressBar,
} from "../patterns";
import { fetchPage } from "./api";
import { LiveCard } from "./LiveCard";
import type { FeedItem, LiveListProps } from "./types";

export function LiveList({
  namespace,
  channel,
  info,
  label,
}: LiveListProps): ReactElement {
  const [items, setItems] = useState<FeedItem[]>([]);
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [loading, setLoading] = useState<"first" | "more" | null>("first");
  const [error, setError] = useState<string | null>(null);
  const [nearEnd, setNearEnd] = useState(false);
  const generation = useRef(0);
  const sentinel = useRef<HTMLDivElement>(null);

  const load = useCallback(async (next: string | undefined) => {
    const gen = ++generation.current;
    setLoading(next === undefined ? "first" : "more");
    setError(null);
    if (next === undefined) {
      setItems([]);
      setCursor(undefined);
    }
    try {
      const result = await fetchPage({
        namespace,
        channel,
        info,
        cursor: next,
      });
      if (gen !== generation.current) return;
      setItems((prev) => (next === undefined ? result.items : [...prev, ...result.items]));
      setCursor(result.cursor);
    } catch (err: unknown) {
      if (gen !== generation.current) return;
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      if (gen === generation.current) setLoading(null);
    }
  }, [channel, info, namespace]);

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
    if (!nearEnd || cursor === undefined || cursor === "" || loading !== null || error !== null) {
      return;
    }
    void load(cursor);
  }, [cursor, error, load, loading, nearEnd]);

  return (
    <section className="flex flex-col gap-4" aria-label={`${label ?? ""}直播列表`}>
      {loading === "first" && (
        <div className="space-y-4">
          <ProgressBar label="正在加载直播间列表" />
          <CardGridSkeleton count={6} columns={2} itemHeightClass="h-32" />
        </div>
      )}
      {error !== null && (
        <ErrorBanner
          title="直播列表加载失败"
          message={error}
          onRetry={() => void load(items.length === 0 ? undefined : cursor)}
        />
      )}
      {loading !== "first" && error === null && items.length === 0 && (
        <EmptyState icon={<Tv />} title="暂无直播间" description="当前频道下暂无在线直播间" />
      )}
      {items.length > 0 && (
        <div className="grid gap-3 md:grid-cols-2">
          {items.map((item) => (
            <LiveCard
              key={`${item.id}:${item.sourceId ?? ""}`}
              item={item}
              namespace={namespace}
              label={label}
            />
          ))}
        </div>
      )}
      <div ref={sentinel} className="h-px w-full" aria-hidden="true" />
      {cursor !== undefined && cursor !== "" && (
        <div className="flex justify-center">
          <Button
            variant="outline"
            size="sm"
            className="min-w-28 rounded-xl"
            disabled={loading !== null}
            onClick={() => void load(cursor)}
          >
            {loading === "more" ? (
              <>
                <Spinner className="size-3.5" />
                加载中…
              </>
            ) : (
              "加载更多"
            )}
          </Button>
        </div>
      )}
    </section>
  );
}
