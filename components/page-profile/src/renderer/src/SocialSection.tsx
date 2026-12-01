/** 社交动态与图文笔记分区：支持微博/B站动态信息流与小红书笔记网格，点击可打开完整详情。 */

import { useState, type ReactElement } from "react";
import {
  Button,
  CardGridSkeleton,
  EmptyState,
  ErrorBanner,
  formatCompactCount,
  ProgressBar,
  SectionHeader,
} from "@demo/ui";
import { Heart, Loader2, MessageCircle, Music2, Play, Repeat2, Sparkles } from "lucide-react";
import { social, type ProfileSocialImage, type ProfileSocialItem } from "./host";
import { SocialDetailDialog } from "./SocialDetailDialog";
import { usePaginatedFeed } from "./usePaginatedFeed";

interface SocialSectionProps {
  platform: string;
  accentColor: string;
}

function socialTitleOf(platform: string): string {
  if (platform === "weibo") return "微博动态";
  if (platform === "xhs") return "小红书笔记";
  if (platform === "douyin") return "抖音作品";
  return "动态";
}

function formatPublishedAt(ms?: number): string {
  if (ms === undefined || ms <= 0) return "";
  const d = new Date(ms);
  const diffMin = Math.floor((Date.now() - ms) / 60000);
  if (diffMin >= 0 && diffMin < 60) return `${Math.max(1, diffMin)} 分钟前`;
  const diffHour = Math.floor(diffMin / 60);
  if (diffHour >= 0 && diffHour < 24) return `${diffHour} 小时前`;
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return y === new Date().getFullYear() ? `${m}-${day}` : `${y}-${m}-${day}`;
}

export function SocialSection({ platform, accentColor }: SocialSectionProps): ReactElement {
  const { items, hasMore, loading, error, sentinel, loadMore, retry } = usePaginatedFeed(
    social,
    platform === "xhs" ? { rootMargin: "120px 0px", minIntervalMs: 800 } : undefined,
  );
  const [active, setActive] = useState<{ item: ProfileSocialItem; imageIndex: number } | null>(null);
  const title = socialTitleOf(platform);
  const isNoteGrid = platform === "xhs" || platform === "douyin";

  const openDetail = (item: ProfileSocialItem, imageIndex = 0) => {
    setActive({ item, imageIndex });
  };

  return (
    <section className="flex flex-col gap-4" aria-label={title}>
      <SectionHeader
        eyebrow="Social & Notes"
        icon={<Sparkles className="size-4" />}
        title={title}
        count={items.length > 0 ? `${items.length} 条` : undefined}
        meta={
          loading === "first" ? (
            <Loader2 className="size-3.5 animate-spin text-muted-foreground" />
          ) : undefined
        }
      />

      {error !== null && (
        <ErrorBanner title={`${title}加载失败`} message={error} onRetry={retry} />
      )}

      {error === null && loading === "first" && items.length === 0 && (
        <div className="space-y-4">
          <ProgressBar label={`正在加载${title}`} accentColor={accentColor} />
          <CardGridSkeleton
            count={isNoteGrid ? 6 : 2}
            columns={isNoteGrid ? 3 : 2}
            itemHeightClass={isNoteGrid ? "h-56" : "h-36"}
          />
        </div>
      )}

      {error === null && loading !== "first" && items.length === 0 && (
        <EmptyState
          icon={<Sparkles />}
          title={`暂无${title}`}
          description="该账号当前没有可展示的公开动态或笔记"
        />
      )}

      {items.length > 0 &&
        (isNoteGrid ? (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {items.map((item) => (
              <MediaNoteCard
                key={item.id}
                platform={platform}
                item={item}
                accentColor={accentColor}
                onOpen={openDetail}
              />
            ))}
          </div>
        ) : (
          <div className="flex flex-col gap-3.5">
            {items.map((item) => (
              <FeedPostCard key={item.id} item={item} accentColor={accentColor} onOpen={openDetail} />
            ))}
          </div>
        ))}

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

      <SocialDetailDialog
        platform={platform}
        accentColor={accentColor}
        item={active?.item ?? null}
        initialImageIndex={active?.imageIndex ?? 0}
        onClose={() => setActive(null)}
        formatTime={formatPublishedAt}
      />
    </section>
  );
}

function MediaNoteCard({
  platform,
  item,
  accentColor,
  onOpen,
}: {
  platform: string;
  item: ProfileSocialItem;
  accentColor: string;
  onOpen: (item: ProfileSocialItem, imageIndex?: number) => void;
}): ReactElement {
  const [imgFailed, setImgFailed] = useState(false);
  const cover = item.thumbnail ?? item.images?.[0]?.url;
  const hasLive = item.images?.some((img) => Boolean(img.liveVideo)) ?? false;

  return (
    <button
      type="button"
      onClick={() => onOpen(item, 0)}
      className="group flex flex-col overflow-hidden rounded-2xl border border-border/80 bg-card/90 text-left shadow-xs transition-all hover:-translate-y-0.5 hover:border-border hover:shadow-md focus-visible:outline-2 focus-visible:outline-primary"
    >
      <div className="relative aspect-[3/4] w-full overflow-hidden bg-accent">
        {cover !== undefined && cover !== "" && !imgFailed ? (
          <img
            src={cover}
            alt={item.title}
            loading="lazy"
            decoding="async"
            referrerPolicy="no-referrer"
            onError={() => setImgFailed(true)}
            className="size-full object-cover transition-transform duration-300 group-hover:scale-[1.03]"
          />
        ) : (
          <div
            className="flex size-full items-center justify-center text-sm font-medium text-white/90"
            style={{ backgroundColor: accentColor }}
          >
            {platform === "douyin" ? "抖音作品" : "小红书笔记"}
          </div>
        )}
        {(item.hasVideo || hasLive) && (
          <span className="absolute top-2.5 right-2.5 inline-flex items-center gap-1 rounded-full bg-black/65 px-2 py-0.5 text-[11px] font-medium text-white backdrop-blur-xs">
            <Play className="size-3 fill-current" />
            {item.hasVideo ? "视频" : "实况"}
          </span>
        )}
        {Boolean(item.audio) && (
          <span className="absolute top-2.5 left-2.5 inline-flex items-center gap-1 rounded-full bg-black/65 px-2 py-0.5 text-[11px] font-medium text-white backdrop-blur-xs">
            <Music2 className="size-3" />
            配乐
          </span>
        )}
      </div>
      <div className="flex flex-1 flex-col gap-2 p-3">
        <p className="line-clamp-2 text-sm font-medium leading-snug">{item.title}</p>
        <div className="mt-auto flex items-center justify-between text-xs text-muted-foreground">
          <span className="truncate">{item.author?.name ?? ""}</span>
          {item.likes !== undefined && item.likes > 0 && (
            <span className="inline-flex shrink-0 items-center gap-1 tabular-nums">
              <Heart className="size-3" />
              {formatCompactCount(item.likes)}
            </span>
          )}
        </div>
      </div>
    </button>
  );
}

function FeedPostCard({
  item,
  accentColor,
  onOpen,
}: {
  item: ProfileSocialItem;
  accentColor: string;
  onOpen: (item: ProfileSocialItem, imageIndex?: number) => void;
}): ReactElement {
  const body = (item.content ?? item.title ?? "").trim();
  const isLong = body.length > 180 || body.split("\n").length > 4;
  const imgs = item.images ?? [];
  const timeText = formatPublishedAt(item.publishedAt);

  return (
    <article className="flex flex-col gap-3 rounded-2xl border border-border/80 bg-card/90 p-4 shadow-xs transition-colors hover:border-border sm:p-5">
      <div className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2.5">
          {item.author?.avatar ? (
            <img
              src={item.author.avatar}
              alt={item.author.name}
              loading="lazy"
              decoding="async"
              referrerPolicy="no-referrer"
              className="size-8 shrink-0 rounded-full object-cover ring-1 ring-border/60"
            />
          ) : (
            <span
              className="flex size-8 shrink-0 items-center justify-center rounded-full text-xs font-semibold text-white"
              style={{ backgroundColor: accentColor }}
            >
              {(item.author?.name ?? "动").slice(0, 1)}
            </span>
          )}
          <div className="min-w-0">
            <p className="truncate text-sm font-medium">{item.author?.name ?? "动态"}</p>
            {timeText !== "" && <p className="text-xs text-muted-foreground">{timeText}</p>}
          </div>
        </div>
        <div className="flex items-center gap-2">
          {item.hasVideo && (
            <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-muted px-2 py-0.5 text-[11px] text-muted-foreground">
              <Play className="size-3" />
              含视频
            </span>
          )}
          <button
            type="button"
            onClick={() => onOpen(item, 0)}
            className="text-xs font-medium text-primary hover:underline"
          >
            详情
          </button>
        </div>
      </div>

      {body !== "" && (
        <button
          type="button"
          onClick={() => onOpen(item, 0)}
          className="text-left text-sm leading-relaxed whitespace-pre-wrap break-words text-foreground/95"
        >
          <p className={isLong ? "line-clamp-4" : ""}>{body}</p>
          {isLong && <span className="mt-1 inline-block text-xs font-medium text-primary">查看全文</span>}
        </button>
      )}

      {imgs.length > 0 ? (
        <PostImageGrid images={imgs} onPreview={(idx) => onOpen(item, idx)} />
      ) : (
        (item.thumbnail || item.poster) && (
          <button
            type="button"
            onClick={() => onOpen(item, 0)}
            className="group relative aspect-video max-w-md overflow-hidden rounded-xl bg-accent ring-1 ring-border/40"
          >
            <img
              src={item.poster ?? item.thumbnail}
              alt={item.title}
              loading="lazy"
              decoding="async"
              referrerPolicy="no-referrer"
              className="size-full object-cover transition-transform duration-200 group-hover:scale-[1.02]"
            />
            {item.hasVideo && (
              <span className="absolute top-2 left-2 inline-flex items-center gap-1 rounded-full bg-black/65 px-2.5 py-0.5 text-[11px] font-medium text-white backdrop-blur-xs">
                <Play className="size-3 fill-current" />
                视频
              </span>
            )}
          </button>
        )
      )}

      {(item.likes !== undefined || item.replies !== undefined || item.reposts !== undefined) && (
        <div className="flex flex-wrap items-center gap-5 pt-1 text-xs text-muted-foreground tabular-nums">
          {item.likes !== undefined && item.likes > 0 && (
            <span className="inline-flex items-center gap-1.5">
              <Heart className="size-3.5" />
              {formatCompactCount(item.likes)}
            </span>
          )}
          {item.replies !== undefined && item.replies > 0 && (
            <span className="inline-flex items-center gap-1.5">
              <MessageCircle className="size-3.5" />
              {formatCompactCount(item.replies)}
            </span>
          )}
          {item.reposts !== undefined && item.reposts > 0 && (
            <span className="inline-flex items-center gap-1.5">
              <Repeat2 className="size-3.5" />
              {formatCompactCount(item.reposts)}
            </span>
          )}
        </div>
      )}
    </article>
  );
}

function PostImageGrid({
  images,
  onPreview,
}: {
  images: ProfileSocialImage[];
  onPreview: (index: number) => void;
}): ReactElement {
  const shown = images.slice(0, 9);
  const gridCols =
    shown.length === 1 ? "grid-cols-1 max-w-md" : shown.length <= 4 ? "grid-cols-2 max-w-lg" : "grid-cols-3 max-w-xl";

  return (
    <div className={`grid gap-1.5 ${gridCols}`}>
      {shown.map((img, i) => (
        <button
          key={img.url}
          type="button"
          onClick={() => onPreview(i)}
          className="group relative aspect-square overflow-hidden rounded-lg bg-accent ring-1 ring-border/40"
        >
          <img
            src={img.url}
            alt="动态配图"
            loading="lazy"
            decoding="async"
            referrerPolicy="no-referrer"
            className="size-full object-cover transition-transform duration-200 group-hover:scale-[1.03]"
          />
          {img.liveVideo !== undefined && img.liveVideo !== "" && (
            <span className="absolute right-1.5 bottom-1.5 rounded bg-black/65 px-1.5 py-0.5 text-[10px] text-white">
              实况
            </span>
          )}
        </button>
      ))}
    </div>
  );
}
