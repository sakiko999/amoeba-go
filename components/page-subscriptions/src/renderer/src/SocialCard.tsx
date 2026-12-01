/**
 * 社交媒体瀑布流卡片：保留 1-4 图宫格、封面比例下限、拉伸主热区与独立作者直达主页按钮。
 */

import { useState, type ReactElement } from "react";
import { formatCompactCount } from "@demo/ui";
import { Heart, MessageCircle, Music2, Play, Repeat2 } from "lucide-react";
import { PlatformIcon } from "platform-icons";
import {
  formatRelativeTime,
  resolveAccent,
  socialRatio,
  type SocialEntry,
  type SocialImage,
} from "./api";

interface SocialCardProps {
  entry: SocialEntry;
  isDark: boolean;
  onOpenDetail: (entry: SocialEntry) => void;
  onOpenAuthor: (entry: SocialEntry) => void;
}

const MOSAIC_MAX = 4;

function isVideoPost(entry: SocialEntry): boolean {
  return Boolean(entry.item.video) || Boolean(entry.item.hasVideo);
}

function mosaicOrient(count: number, ratio: number): "rows" | "cols" {
  return count > 1 && ratio >= 1.2 ? "cols" : "rows";
}

export function SocialCard({
  entry,
  isDark,
  onOpenDetail,
  onOpenAuthor,
}: SocialCardProps): ReactElement {
  const { item } = entry;
  const accent = resolveAccent(entry.platform, isDark);
  const imgs = item.images ?? [];
  const fallbackCover = item.poster || item.thumbnail;
  const displayImages: SocialImage[] =
    imgs.length > 0
      ? imgs
      : fallbackCover
        ? [{ url: fallbackCover, width: 16, height: 9 }]
        : [];
  const hasAudio = Boolean(item.audio);
  const text = (item.content ?? item.summary ?? item.title ?? "").trim();
  const avatar = item.author?.avatar || entry.entityAvatar;
  const authorName = entry.entityName || item.author?.name || "未知作者";
  const timeText = formatRelativeTime(item.publishedAt);

  return (
    <article className="group relative flex flex-col overflow-hidden rounded-2xl border border-border/80 bg-card/90 shadow-xs transition-all hover:border-border hover:shadow-md has-[button.card-main-btn:focus-visible]:outline-2 has-[button.card-main-btn:focus-visible]:outline-primary">
      {displayImages.length > 0 && (
        <SocialMosaic
          images={displayImages}
          hasVideo={isVideoPost(entry)}
          hasAudio={hasAudio}
          accent={accent}
        />
      )}

      <div className="flex flex-col gap-2.5 p-3.5">
        <button
          type="button"
          onClick={() => onOpenDetail(entry)}
          aria-label={`查看 ${authorName} 的动态详情：${item.title || text.slice(0, 32)}`}
          className="card-main-btn text-left text-xs leading-relaxed text-foreground/95 outline-none after:absolute after:inset-0 after:content-['']"
        >
          <span className="line-clamp-3 whitespace-pre-wrap break-words">
            {text || item.title}
          </span>
        </button>

        <div className="flex items-center justify-between gap-2 pt-0.5 text-[11px] text-muted-foreground">
          <button
            type="button"
            onClick={() => onOpenAuthor(entry)}
            className="relative z-1 inline-flex min-w-0 items-center gap-1.5 rounded-md py-0.5 pr-1 text-left transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-primary"
          >
            <AuthorAvatar src={avatar} name={authorName} accent={accent} />
            <span className="truncate font-medium text-foreground/85">{authorName}</span>
            <PlatformIcon namespace={entry.platform} />
          </button>

          <div className="flex shrink-0 items-center gap-2 tabular-nums">
            {timeText !== "" && <span>{timeText}</span>}
            {item.likes !== undefined && item.likes > 0 && (
              <span className="inline-flex items-center gap-0.5">
                <Heart className="size-3" aria-hidden="true" />
                {formatCompactCount(item.likes)}
              </span>
            )}
            {item.replies !== undefined && item.replies > 0 && (
              <span className="inline-flex items-center gap-0.5">
                <MessageCircle className="size-3" aria-hidden="true" />
                {formatCompactCount(item.replies)}
              </span>
            )}
            {item.reposts !== undefined && item.reposts > 0 && (item.likes ?? 0) === 0 && (
              <span className="inline-flex items-center gap-0.5">
                <Repeat2 className="size-3" aria-hidden="true" />
                {formatCompactCount(item.reposts)}
              </span>
            )}
          </div>
        </div>
      </div>
    </article>
  );
}

function SocialMosaic({
  images,
  hasVideo,
  hasAudio,
  accent,
}: {
  images: SocialImage[];
  hasVideo: boolean;
  hasAudio: boolean;
  accent: string;
}): ReactElement {
  const tiles = images.slice(0, MOSAIC_MAX);
  const ratio = socialRatio(images[0]);
  const extra = images.length - tiles.length;

  return (
    <div
      className="smosaic w-full"
      data-count={tiles.length}
      data-orient={mosaicOrient(tiles.length, ratio)}
      style={{ aspectRatio: ratio }}
    >
      {tiles.map((img, i) => (
        <MosaicTile
          key={img.url}
          img={img}
          accent={accent}
          badge={
            img.liveVideo
              ? "实况"
              : i === 0 && hasVideo
                ? "视频"
                : undefined
          }
          audioBadge={i === 0 && hasAudio}
          extra={extra > 0 && i === tiles.length - 1 ? extra : 0}
        />
      ))}
    </div>
  );
}

function MosaicTile({
  img,
  accent,
  badge,
  audioBadge,
  extra,
}: {
  img: SocialImage;
  accent: string;
  badge?: string;
  audioBadge: boolean;
  extra: number;
}): ReactElement {
  const [failed, setFailed] = useState(false);
  return (
    <span className="smosaic-item">
      {failed ? (
        <span
          className="flex size-full items-center justify-center text-[11px] font-medium text-white/85"
          style={{ backgroundColor: accent }}
        >
          图片不可用
        </span>
      ) : (
        <img
          src={img.url}
          alt=""
          loading="lazy"
          decoding="async"
          referrerPolicy="no-referrer"
          onError={() => setFailed(true)}
          className="transition-transform duration-300 group-hover:scale-[1.02]"
        />
      )}
      {badge !== undefined && (
        <span className="absolute top-2 left-2 inline-flex items-center gap-1 rounded-full bg-black/65 px-2 py-0.5 text-[10px] font-medium text-white backdrop-blur-xs">
          <Play className="size-2.5 fill-current" aria-hidden="true" />
          {badge}
        </span>
      )}
      {audioBadge && (
        <span className="absolute top-2 right-2 inline-flex items-center gap-1 rounded-full bg-black/65 px-2 py-0.5 text-[10px] font-medium text-white backdrop-blur-xs">
          <Music2 className="size-2.5" aria-hidden="true" />
          配乐
        </span>
      )}
      {extra > 0 && <span className="smosaic-more tabular-nums">+{extra}</span>}
    </span>
  );
}

function AuthorAvatar({
  src,
  name,
  accent,
}: {
  src?: string;
  name: string;
  accent: string;
}): ReactElement {
  const [failed, setFailed] = useState(false);
  if (src !== undefined && src !== "" && !failed) {
    return (
      <img
        src={src}
        alt=""
        referrerPolicy="no-referrer"
        onError={() => setFailed(true)}
        className="size-5 shrink-0 rounded-full object-cover ring-1 ring-border/70"
      />
    );
  }
  return (
    <span
      className="flex size-5 shrink-0 items-center justify-center rounded-full text-[10px] font-semibold text-white"
      style={{ backgroundColor: accent }}
    >
      {name.slice(0, 1)}
    </span>
  );
}
