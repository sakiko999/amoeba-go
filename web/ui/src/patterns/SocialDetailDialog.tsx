/** 统一社媒详情弹窗：封装远端详情补全、键盘切图、媒体舞台与作者/外链/播放器入口。 */

import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import {
  ExternalLink,
  Heart,
  MessageCircle,
  Play,
  Repeat2,
  UserRound,
} from "lucide-react";
import { PlatformIcon, platformCssColor } from "platform-icons";
import { Button } from "../components/ui/button";
import { Spinner } from "../components/ui/spinner";
import { ErrorBanner } from "./ErrorBanner";
import { formatRelativeTime } from "./format";
import { formatCompactCount } from "./MediaCard";
import { SocialDetailLayout } from "./SocialDetailLayout";
import { SocialMediaStage, type SocialStageImage } from "./SocialMediaStage";
import { UserAvatar } from "./UserAvatar";

export interface SocialDetailItem {
  id?: string;
  title: string;
  content?: string;
  summary?: string;
  url?: string;
  thumbnail?: string;
  poster?: string;
  publishedAt?: number;
  author?: {
    name: string;
    avatar?: string;
  };
  images?: SocialStageImage[];
  video?: string;
  hasVideo?: boolean;
  isLongText?: boolean;
  audio?: string;
  audioTitle?: string;
  likes?: number;
  replies?: number;
  reposts?: number;
}

export interface SocialDetailDialogProps<T extends SocialDetailItem = SocialDetailItem> {
  item: T | null;
  platform: string;
  platformLabel?: string;
  accentColor?: string;
  authorName?: string;
  authorAvatar?: string;
  initialImageIndex?: number;
  onClose: () => void;
  loadDetail?: (item: T) => Promise<T>;
  onOpenAuthor?: () => void;
  onOpenPlayer?: (item: T) => void;
  formatTime?: (ms?: number) => string;
}

function shouldFetchRemoteDetail(platform: string, item: SocialDetailItem | null): boolean {
  if (item === null) return false;
  if (platform === "xhs") return true;
  return (
    platform === "weibo" &&
    (Boolean(item.isLongText) || (Boolean(item.hasVideo) && !item.video))
  );
}

export function SocialDetailDialog<T extends SocialDetailItem = SocialDetailItem>({
  item,
  platform,
  platformLabel,
  accentColor,
  authorName,
  authorAvatar,
  initialImageIndex = 0,
  onClose,
  loadDetail,
  onOpenAuthor,
  onOpenPlayer,
  formatTime = formatRelativeTime,
}: SocialDetailDialogProps<T>): ReactElement {
  const [detail, setDetail] = useState<T | null>(item);
  const [imgIdx, setImgIdx] = useState(initialImageIndex);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fetchSeq = useRef(0);

  const needsRemote = loadDetail !== undefined && shouldFetchRemoteDetail(platform, item);

  useEffect(() => {
    setDetail(item);
    setImgIdx(initialImageIndex);
    setError(null);
  }, [initialImageIndex, item]);

  const fetchDetail = useCallback(
    async (target: T) => {
      if (loadDetail === undefined) return;
      const seq = ++fetchSeq.current;
      setLoading(true);
      setError(null);
      try {
        const enriched = await loadDetail(target);
        if (seq === fetchSeq.current) setDetail(enriched);
      } catch (err: unknown) {
        if (seq === fetchSeq.current) {
          setError(err instanceof Error ? err.message : String(err));
        }
      } finally {
        if (seq === fetchSeq.current) setLoading(false);
      }
    },
    [loadDetail],
  );

  useEffect(() => {
    if (item === null || !needsRemote) {
      fetchSeq.current += 1;
      setLoading(false);
      return;
    }
    void fetchDetail(item);
    return () => {
      fetchSeq.current += 1;
    };
  }, [fetchDetail, item, needsRemote]);

  const shown = detail ?? item;
  const images = shown?.images ?? [];
  const safeIdx = images.length > 0 ? Math.min(imgIdx, images.length - 1) : 0;
  const hasMediaStage =
    images.length > 0 ||
    Boolean(shown?.video) ||
    Boolean(shown?.hasVideo) ||
    Boolean(shown?.thumbnail) ||
    Boolean(shown?.audio);

  useEffect(() => {
    if (item === null || shown?.video || images.length <= 1) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "ArrowLeft") setImgIdx((i) => (i > 0 ? i - 1 : images.length - 1));
      if (e.key === "ArrowRight") setImgIdx((i) => (i + 1) % images.length);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [images.length, item, shown?.video]);

  const resolvedAccent = accentColor ?? platformCssColor(platform);
  const bodyText = (shown?.content ?? shown?.summary ?? shown?.title ?? "").trim();
  const timeText = formatTime(shown?.publishedAt);
  const displayAuthor =
    authorName !== undefined && authorName !== ""
      ? authorName
      : (shown?.author?.name ?? "动态");
  const displayAvatar = shown?.author?.avatar || authorAvatar;
  const canOpenPlayer =
    onOpenPlayer !== undefined &&
    shown !== null &&
    (platform === "douyin" || platform === "bili") &&
    Boolean(shown.url);

  const header =
    shown !== null ? (
      <SocialDetailHeader
        platform={platform}
        platformLabel={platformLabel}
        authorName={displayAuthor}
        authorAvatar={displayAvatar}
        accentColor={resolvedAccent}
        timeText={timeText}
        loading={loading}
        onOpenAuthor={onOpenAuthor}
      />
    ) : null;

  const content =
    shown !== null ? (
      <div className="flex flex-col gap-2.5">
        {error !== null && (
          <ErrorBanner
            title="详情补全失败（已展示列表快照）"
            message={error}
            onRetry={item !== null ? () => void fetchDetail(item) : undefined}
          />
        )}
        {shown.title !== "" && shown.title !== bodyText && (
          <h2 className="text-[15px] font-semibold leading-snug">{shown.title}</h2>
        )}
        {bodyText !== "" && (
          <p className="text-[13.5px] leading-relaxed whitespace-pre-wrap break-words text-foreground/95">
            {bodyText}
          </p>
        )}
        {shown.hasVideo && !shown.video && (
          <p className="inline-flex w-fit items-center gap-1.5 rounded-lg bg-muted px-2.5 py-1 text-xs text-muted-foreground">
            <Play className="size-3" aria-hidden="true" />
            {loading ? "正在解析视频地址…" : "该条目包含视频媒体"}
          </p>
        )}
      </div>
    ) : null;

  const footer =
    shown !== null ? (
      <SocialDetailFooter
        item={shown}
        canOpenPlayer={canOpenPlayer}
        onOpenPlayer={canOpenPlayer ? () => onOpenPlayer(shown) : undefined}
      />
    ) : undefined;

  return (
    <SocialDetailLayout
      open={item !== null}
      onOpenChange={(open) => !open && onClose()}
      accessibleTitle={shown?.title || "动态详情"}
      hasMedia={hasMediaStage}
      media={
        shown !== null && hasMediaStage ? (
          <SocialMediaStage
            title={shown.title}
            images={images}
            activeIndex={safeIdx}
            video={shown.video}
            hasVideo={shown.hasVideo}
            resolvingVideo={loading && Boolean(shown.hasVideo) && !shown.video}
            poster={shown.poster ?? shown.thumbnail}
            audio={shown.audio}
            audioTitle={shown.audioTitle}
            onSelect={setImgIdx}
            onOpenPlayer={canOpenPlayer ? () => onOpenPlayer(shown) : undefined}
          />
        ) : undefined
      }
      header={header}
      body={content}
      footer={footer}
    />
  );
}

function SocialDetailHeader({
  platform,
  platformLabel,
  authorName,
  authorAvatar,
  accentColor,
  timeText,
  loading,
  onOpenAuthor,
}: {
  platform: string;
  platformLabel?: string;
  authorName: string;
  authorAvatar?: string;
  accentColor: string;
  timeText: string;
  loading: boolean;
  onOpenAuthor?: () => void;
}): ReactElement {
  return (
    <div className="flex items-center justify-between gap-2.5">
      <div className="flex min-w-0 items-center gap-2.5">
        <UserAvatar
          src={authorAvatar}
          name={authorName}
          alt={authorName}
          accentColor={accentColor}
          size="sm"
        />
        <div className="min-w-0">
          <p className="truncate text-sm font-semibold">{authorName}</p>
          {platformLabel !== undefined && platformLabel !== "" ? (
            <p className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
              <PlatformIcon namespace={platform} />
              <span>{platformLabel}</span>
              {timeText !== "" && <span>· {timeText}</span>}
            </p>
          ) : (
            timeText !== "" && <p className="text-[11px] text-muted-foreground">{timeText}</p>
          )}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-1.5">
        {loading && (
          <span className="inline-flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground">
            <Spinner className="size-3.5" aria-hidden="true" />
            {onOpenAuthor === undefined && "补全中…"}
          </span>
        )}
        {onOpenAuthor !== undefined && (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 gap-1 rounded-xl px-2.5 text-xs"
            onClick={onOpenAuthor}
          >
            <UserRound className="size-3" aria-hidden="true" />
            主页
          </Button>
        )}
      </div>
    </div>
  );
}

function SocialDetailFooter({
  item,
  canOpenPlayer,
  onOpenPlayer,
}: {
  item: SocialDetailItem;
  canOpenPlayer: boolean;
  onOpenPlayer?: () => void;
}): ReactElement {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground tabular-nums">
      <div className="flex flex-wrap items-center gap-3.5">
        {item.likes !== undefined && item.likes > 0 && (
          <span className="inline-flex items-center gap-1">
            <Heart className="size-3.5" aria-hidden="true" />
            {formatCompactCount(item.likes)}
          </span>
        )}
        {item.replies !== undefined && item.replies > 0 && (
          <span className="inline-flex items-center gap-1">
            <MessageCircle className="size-3.5" aria-hidden="true" />
            {formatCompactCount(item.replies)}
          </span>
        )}
        {item.reposts !== undefined && item.reposts > 0 && (
          <span className="inline-flex items-center gap-1">
            <Repeat2 className="size-3.5" aria-hidden="true" />
            {formatCompactCount(item.reposts)}
          </span>
        )}
      </div>
      <div className="flex items-center gap-3">
        {canOpenPlayer && (item.video || item.hasVideo) && onOpenPlayer !== undefined && (
          <button
            type="button"
            onClick={onOpenPlayer}
            className="inline-flex cursor-pointer items-center gap-1 text-primary hover:underline"
          >
            <Play className="size-3" aria-hidden="true" />
            独立播放器
          </button>
        )}
        {item.url !== undefined && item.url !== "" && (
          <a
            href={item.url}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1 text-primary hover:underline"
          >
            <ExternalLink className="size-3" aria-hidden="true" />
            原帖
          </a>
        )}
      </div>
    </div>
  );
}
