/** 统一 Social 详情弹窗：固定边框与媒体主舞台，异步补全小红书笔记与微博长文/视频。 */

import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import {
  ErrorBanner,
  formatCompactCount,
  SocialDetailLayout,
  SocialMediaStage,
} from "@demo/ui";
import {
  ExternalLink,
  Heart,
  Loader2,
  MessageCircle,
  Play,
  Repeat2,
} from "lucide-react";
import { play, socialDetail, type ProfileSocialItem } from "./host";

interface SocialDetailDialogProps {
  platform: string;
  accentColor: string;
  item: ProfileSocialItem | null;
  initialImageIndex?: number;
  onClose: () => void;
  formatTime: (ms?: number) => string;
}

export function SocialDetailDialog({
  platform,
  accentColor,
  item,
  initialImageIndex = 0,
  onClose,
  formatTime,
}: SocialDetailDialogProps): ReactElement {
  const [detail, setDetail] = useState<ProfileSocialItem | null>(item);
  const [imgIdx, setImgIdx] = useState(initialImageIndex);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fetchSeq = useRef(0);

  const needsRemoteDetail =
    platform === "xhs" ||
    (platform === "weibo" &&
      item !== null &&
      (Boolean(item.isLongText) || (Boolean(item.hasVideo) && !item.video)));

  useEffect(() => {
    setDetail(item);
    setImgIdx(initialImageIndex);
    setError(null);
  }, [initialImageIndex, item]);

  const fetchDetail = useCallback(async (targetItem: ProfileSocialItem) => {
    const seq = ++fetchSeq.current;
    setLoading(true);
    setError(null);
    try {
      const enriched = await socialDetail(targetItem);
      if (seq === fetchSeq.current) setDetail(enriched);
    } catch (err: unknown) {
      if (seq === fetchSeq.current) setError(err instanceof Error ? err.message : String(err));
    } finally {
      if (seq === fetchSeq.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (item === null || !needsRemoteDetail) {
      fetchSeq.current += 1;
      setLoading(false);
      return;
    }
    void fetchDetail(item);
    return () => {
      fetchSeq.current += 1;
    };
  }, [fetchDetail, item, needsRemoteDetail]);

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

  const body = (shown?.content ?? shown?.title ?? "").trim();
  const timeText = formatTime(shown?.publishedAt);
  const canOpenPlayer =
    (platform === "douyin" || platform === "bili") && Boolean(shown?.url);

  const openExternalPlayer = () => {
    if (!shown?.url) return;
    void play({
      namespace: platform,
      url: shown.url,
      title: shown.title,
      kind: "video",
    });
  };

  const header =
    shown !== null ? (
      <div className="flex items-center justify-between gap-2.5">
        <div className="flex min-w-0 items-center gap-2.5">
          {shown.author?.avatar ? (
            <img
              src={shown.author.avatar}
              alt={shown.author.name}
              referrerPolicy="no-referrer"
              className="size-8 shrink-0 rounded-full object-cover ring-1 ring-border/60"
            />
          ) : (
            <span
              className="flex size-8 shrink-0 items-center justify-center rounded-full text-xs font-semibold text-white"
              style={{ backgroundColor: accentColor }}
            >
              {(shown.author?.name ?? "动").slice(0, 1)}
            </span>
          )}
          <div className="min-w-0">
            <p className="truncate text-sm font-semibold">{shown.author?.name ?? "动态"}</p>
            {timeText !== "" && <p className="text-[11px] text-muted-foreground">{timeText}</p>}
          </div>
        </div>
        {loading && (
          <span className="inline-flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground">
            <Loader2 className="size-3.5 animate-spin" />
            补全中…
          </span>
        )}
      </div>
    ) : null;

  const content =
    shown !== null ? (
      <div className="flex flex-col gap-2.5">
        {error !== null && (
          <ErrorBanner
            title="详情补全失败（已展示列表快照）"
            message={error}
            onRetry={() => item !== null && void fetchDetail(item)}
          />
        )}
        {shown.title !== "" && shown.title !== body && (
          <h2 className="text-[15px] font-semibold leading-snug">{shown.title}</h2>
        )}
        {body !== "" && (
          <p className="text-[13.5px] leading-relaxed whitespace-pre-wrap break-words text-foreground/95">
            {body}
          </p>
        )}
        {shown.hasVideo && !shown.video && (
          <p className="inline-flex w-fit items-center gap-1.5 rounded-lg bg-muted px-2.5 py-1 text-xs text-muted-foreground">
            <Play className="size-3" />
            {loading ? "正在解析视频地址…" : "该条目包含视频媒体"}
          </p>
        )}
      </div>
    ) : null;

  const footer =
    shown !== null ? (
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground tabular-nums">
        <div className="flex flex-wrap items-center gap-3.5">
          {shown.likes !== undefined && shown.likes > 0 && (
            <span className="inline-flex items-center gap-1">
              <Heart className="size-3.5" />
              {formatCompactCount(shown.likes)}
            </span>
          )}
          {shown.replies !== undefined && shown.replies > 0 && (
            <span className="inline-flex items-center gap-1">
              <MessageCircle className="size-3.5" />
              {formatCompactCount(shown.replies)}
            </span>
          )}
          {shown.reposts !== undefined && shown.reposts > 0 && (
            <span className="inline-flex items-center gap-1">
              <Repeat2 className="size-3.5" />
              {formatCompactCount(shown.reposts)}
            </span>
          )}
        </div>
        <div className="flex items-center gap-3">
          {canOpenPlayer && (shown.video || shown.hasVideo) && (
            <button
              type="button"
              onClick={openExternalPlayer}
              className="inline-flex items-center gap-1 text-primary hover:underline"
            >
              <Play className="size-3" />
              独立播放器
            </button>
          )}
          {shown.url !== undefined && shown.url !== "" && (
            <a
              href={shown.url}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 text-primary hover:underline"
            >
              <ExternalLink className="size-3" />
              原帖
            </a>
          )}
        </div>
      </div>
    ) : undefined;

  return (
    <SocialDetailLayout
      open={item !== null}
      onOpenChange={(open) => !open && onClose()}
      accessibleTitle={shown?.title ?? "动态详情"}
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
            onOpenPlayer={canOpenPlayer ? openExternalPlayer : undefined}
          />
        ) : undefined
      }
      header={header}
      body={content}
      footer={footer}
    />
  );
}
