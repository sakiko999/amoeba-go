/** 视频与回看分区：首次加载显示原生进度条与骨架，支持分页加载与失败重试。 */

import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import {
  Button,
  CardGridSkeleton,
  EmptyState,
  ErrorBanner,
  MediaCover,
  ProgressBar,
  SectionHeader,
} from "@demo/ui";
import { Film, Loader2 } from "lucide-react";
import { videos, type ProfileVideo } from "./host";

interface VideoSectionProps {
  platformName: string;
  accentColor: string;
  onPlay: (url: string | undefined, title: string, kind: "live" | "video") => void;
}

export function VideoSection({
  platformName,
  accentColor,
  onPlay,
}: VideoSectionProps): ReactElement {
  const [items, setItems] = useState<ProfileVideo[]>([]);
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState<"first" | "more" | null>("first");
  const [error, setError] = useState<string | null>(null);
  const generation = useRef(0);

  const load = useCallback(async (next: string | undefined) => {
    const gen = ++generation.current;
    setLoading(next === undefined ? "first" : "more");
    setError(null);
    try {
      const res = await videos(next);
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
  }, []);

  useEffect(() => {
    void load(undefined);
    return () => {
      generation.current += 1;
    };
  }, [load]);

  return (
    <section className="flex flex-col gap-4" aria-label="视频与回看">
      <SectionHeader
        eyebrow="Videos & Replays"
        icon={<Film className="size-4" />}
        title="视频 / 回看"
        count={items.length > 0 ? `${items.length} 条` : undefined}
        meta={
          loading === "first" ? (
            <Loader2 className="size-3.5 animate-spin text-muted-foreground" />
          ) : undefined
        }
      />

      {error !== null && (
        <ErrorBanner
          title="视频列表加载失败"
          message={error}
          onRetry={() => void load(undefined)}
        />
      )}

      {error === null && loading === "first" && items.length === 0 && (
        <div className="space-y-4">
          <ProgressBar
            label="正在加载视频与回看"
            accentColor={accentColor}
          />
          <CardGridSkeleton count={6} columns={3} itemHeightClass="h-44" />
        </div>
      )}

      {error === null && loading !== "first" && items.length === 0 && (
        <EmptyState
          icon={<Film />}
          title="暂无视频或回看"
          description="该账号当前没有可展示的投稿视频或直播回看"
        />
      )}

      {items.length > 0 && (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {items.map((video) => (
            <VideoCard
              key={video.id}
              video={video}
              platformName={platformName}
              accentColor={accentColor}
              onPlay={onPlay}
            />
          ))}
        </div>
      )}

      {hasMore && (
        <div className="flex justify-center pt-1">
          <Button
            variant="outline"
            size="sm"
            className="min-w-28"
            disabled={loading !== null}
            onClick={() => void load(cursor)}
          >
            {loading === "more" ? (
              <>
                <Loader2 className="size-3.5 animate-spin" />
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

function VideoCard({
  video,
  platformName,
  accentColor,
  onPlay,
}: {
  video: ProfileVideo;
  platformName: string;
  accentColor: string;
  onPlay: (url: string | undefined, title: string, kind: "live" | "video") => void;
}): ReactElement {
  const canPlay = video.url !== undefined && video.url !== "";

  return (
    <button
      type="button"
      disabled={!canPlay}
      onClick={() => onPlay(video.url, video.title, "video")}
      className="group flex w-full flex-col overflow-hidden rounded-2xl border border-border/80 bg-card/90 text-left shadow-xs transition-all enabled:hover:-translate-y-0.5 enabled:hover:border-border enabled:hover:shadow-md focus-visible:outline-2 focus-visible:outline-primary disabled:opacity-65"
    >
      <MediaCover
        src={video.thumbnail}
        fallbackText={platformName}
        accentColor={accentColor}
        durationSec={video.durationSec}
        showPlayOverlay={canPlay}
        className="w-full rounded-none border-b border-border/50 ring-0"
      />
      <div className="flex flex-1 flex-col gap-1 p-3">
        <span className="line-clamp-2 text-sm font-medium leading-snug">
          {video.title}
        </span>
        {video.summary !== undefined && video.summary !== "" && (
          <span className="line-clamp-1 text-xs text-muted-foreground">
            {video.summary}
          </span>
        )}
      </div>
    </button>
  );
}
