/** 直播列表：同一 tab 换渠道时重置；分页兼容页码 cursor 与单页列表。 */

import { Button, Skeleton } from "@demo/ui";
import { Loader2 } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { fetchPage } from "./api";
import { LiveCard } from "./LiveCard";
import type { FeedItem, LiveListProps } from "./types";

export function LiveList({
  namespace,
  channel,
  info,
  label,
}: LiveListProps): React.ReactElement {
  const [items, setItems] = useState<FeedItem[]>([]);
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [loading, setLoading] = useState<"first" | "more" | null>("first");
  const [error, setError] = useState<string | null>(null);
  const generation = useRef(0);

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

  return (
    <section className="flex flex-col gap-3" aria-label={`${label ?? ""}直播列表`}>
      {loading === "first" ? (
        <div className="grid gap-2 md:grid-cols-2">
          <Skeleton className="h-28 rounded-xl" />
          <Skeleton className="hidden h-28 rounded-xl md:block" />
        </div>
      ) : null}
      {error !== null && <p className="text-xs text-red-500">{error}</p>}
      {loading !== "first" && error === null && items.length === 0 ? (
        <p className="text-sm text-muted-foreground">暂无直播间</p>
      ) : null}
      <div className="grid gap-2 md:grid-cols-2">
        {items.map((item) => (
          <LiveCard key={`${item.id}:${item.sourceId ?? ""}`} item={item} namespace={namespace} label={label} />
        ))}
      </div>
      {cursor !== undefined && cursor !== "" && (
        <Button
          variant="outline"
          size="sm"
          className="w-fit"
          disabled={loading !== null}
          onClick={() => void load(cursor)}
        >
          {loading === "more" ? <Loader2 className="size-3.5 animate-spin" /> : null}
          加载更多
        </Button>
      )}
    </section>
  );
}

