/** 视频与回看分区：首次加载显示原生进度条与骨架，支持触底自动翻页与失败重试。 */

import type { ReactElement } from "react";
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
import { usePaginatedFeed } from "./usePaginatedFeed";

interface VideoSectionProps {
  platform: string;
  platformName: string;
  accentColor: string;
  onPlay: (url: string | undefined, title: string, kind: "live" | "video") => void;
}

function sectionTitleOf(platform: string): string {
  if (platform === "bili" || platform === "douyin") return "个人投稿";
  if (platform === "douyu" || platform === "twitch") return "直播回看";
  return "视频 / 回看";
}

export function VideoSection({
  platform,
  platformName,
  accentColor,
  onPlay,
}: VideoSectionProps): ReactElement {
  const { items, hasMore, loading, error, sentinel, loadMore, retry } = usePaginatedFeed(
    videos,
    platform === "douyin" ? { rootMargin: "120px 0px", minIntervalMs: 800 } : undefined,
  );

  return (
    <section className="flex flex-col gap-4" aria-label={sectionTitleOf(platform)}>
      <SectionHeader
        eyebrow="Videos & Replays"
        icon={<Film className="size-4" />}
        title={sectionTitleOf(platform)}
        count={items.length > 0 ? `${items.length} 条` : undefined}
        meta={
          loading === "first" ? (
            <Loader2 className="size-3.5 animate-spin text-muted-foreground" />
          ) : undefined
        }
      />

      {error !== null && (
        <ErrorBanner title="视频列表加载失败" message={error} onRetry={retry} />
      )}

      {error === null && loading === "first" && items.length === 0 && (
        <div className="space-y-4">
          <ProgressBar label="正在加载视频与回看" accentColor={accentColor} />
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

      <div ref={sentinel} className="h-px w-full" aria-hidden="true" />

      {hasMore && (
        <div className="flex justify-center pt-1">
          <Button
            variant="outline"
            size="sm"
            className="min-w-28"
            disabled={loading !== null}
            onClick={loadMore}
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
        durationSec={video.durationSec ?? video.duration}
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
