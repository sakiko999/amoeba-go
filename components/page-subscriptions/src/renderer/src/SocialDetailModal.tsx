/**
 * 社交媒体详情灯箱弹窗：固定比例媒体主舞台 + 紧致可滚动信息栏，异步补全微博/小红书全文与视频。
 */

import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import {
  Button,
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
  UserRound,
} from "lucide-react";
import { PlatformIcon } from "platform-icons";
import {
  displayPlatform,
  fetchSocialDetail,
  formatRelativeTime,
  playSocialVideo,
  resolveAccent,
  type SocialEntry,
  type SocialItem,
} from "./api";

interface SocialDetailModalProps {
  entry: SocialEntry | null;
  isDark: boolean;
  onClose: () => void;
  onOpenAuthor: (entry: SocialEntry) => void;
}

export function SocialDetailModal({
  entry,
  isDark,
  onClose,
  onOpenAuthor,
}: SocialDetailModalProps): ReactElement {
  const [detail, setDetail] = useState<SocialItem | null>(entry?.item ?? null);
  const [imgIdx, setImgIdx] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fetchSeq = useRef(0);

  const needsRemoteDetail =
    entry?.platform === "xhs" ||
    (entry?.platform === "weibo" &&
      (Boolean(entry.item.isLongText) || (Boolean(entry.item.hasVideo) && !entry.item.video)));

  useEffect(() => {
    setDetail(entry?.item ?? null);
    setImgIdx(0);
    setError(null);
  }, [entry]);

  const loadDetail = useCallback(async (target: SocialEntry) => {
    const seq = ++fetchSeq.current;
    setLoading(true);
    setError(null);
    try {
      const enriched = await fetchSocialDetail(target.platform, target.item);
      if (seq === fetchSeq.current) setDetail(enriched);
    } catch (err: unknown) {
      if (seq === fetchSeq.current) {
        setError(err instanceof Error ? err.message : String(err));
      }
    } finally {
      if (seq === fetchSeq.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (entry === null || !needsRemoteDetail) {
      fetchSeq.current += 1;
      setLoading(false);
      return;
    }
    void loadDetail(entry);
    return () => {
      fetchSeq.current += 1;
    };
  }, [entry, loadDetail, needsRemoteDetail]);

  const shown = detail ?? entry?.item ?? null;
  const images = shown?.images ?? [];
  const safeIdx = images.length > 0 ? Math.min(imgIdx, images.length - 1) : 0;
  const hasMediaStage =
    images.length > 0 ||
    Boolean(shown?.video) ||
    Boolean(shown?.hasVideo) ||
    Boolean(shown?.thumbnail) ||
    Boolean(shown?.audio);

  useEffect(() => {
    if (entry === null || shown?.video || images.length <= 1) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "ArrowLeft") setImgIdx((i) => (i > 0 ? i - 1 : images.length - 1));
      if (e.key === "ArrowRight") setImgIdx((i) => (i + 1) % images.length);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [entry, images.length, shown?.video]);

  const accent = entry !== null ? resolveAccent(entry.platform, isDark) : "#6366f1";
  const body = (shown?.content ?? shown?.summary ?? shown?.title ?? "").trim();
  const timeText = formatRelativeTime(shown?.publishedAt);
  const authorAvatar = shown?.author?.avatar || entry?.entityAvatar;
  const authorName = entry?.entityName || shown?.author?.name || "动态";
  const canOpenPlayer =
    entry !== null &&
    (entry.platform === "douyin" || entry.platform === "bili") &&
    Boolean(shown?.url);

  const header =
    entry !== null && shown !== null ? (
      <div className="flex items-center justify-between gap-2.5">
        <div className="flex min-w-0 items-center gap-2.5">
          {authorAvatar !== undefined && authorAvatar !== "" ? (
            <img
              src={authorAvatar}
              alt={authorName}
              referrerPolicy="no-referrer"
              className="size-8 shrink-0 rounded-full object-cover ring-1 ring-border/60"
            />
          ) : (
            <span
              className="flex size-8 shrink-0 items-center justify-center rounded-full text-xs font-semibold text-white"
              style={{ backgroundColor: accent }}
            >
              {authorName.slice(0, 1)}
            </span>
          )}
          <div className="min-w-0">
            <p className="truncate text-sm font-semibold">{authorName}</p>
            <p className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
              <PlatformIcon namespace={entry.platform} />
              <span>{displayPlatform(entry.platform)}</span>
              {timeText !== "" && <span>· {timeText}</span>}
            </p>
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          {loading && <Loader2 className="size-3.5 animate-spin text-muted-foreground" />}
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 gap-1 rounded-xl px-2.5 text-xs"
            onClick={() => onOpenAuthor(entry)}
          >
            <UserRound className="size-3" aria-hidden="true" />
            主页
          </Button>
        </div>
      </div>
    ) : null;

  const content =
    entry !== null && shown !== null ? (
      <div className="flex flex-col gap-2.5">
        {error !== null && (
          <ErrorBanner
            title="详情补全失败（已展示列表快照）"
            message={error}
            onRetry={() => void loadDetail(entry)}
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
            <Play className="size-3" aria-hidden="true" />
            {loading ? "正在解析视频地址…" : "该条目包含视频媒体"}
          </p>
        )}
      </div>
    ) : null;

  const footer =
    entry !== null && shown !== null ? (
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground tabular-nums">
        <div className="flex flex-wrap items-center gap-3.5">
          {shown.likes !== undefined && shown.likes > 0 && (
            <span className="inline-flex items-center gap-1">
              <Heart className="size-3.5" aria-hidden="true" />
              {formatCompactCount(shown.likes)}
            </span>
          )}
          {shown.replies !== undefined && shown.replies > 0 && (
            <span className="inline-flex items-center gap-1">
              <MessageCircle className="size-3.5" aria-hidden="true" />
              {formatCompactCount(shown.replies)}
            </span>
          )}
          {shown.reposts !== undefined && shown.reposts > 0 && (
            <span className="inline-flex items-center gap-1">
              <Repeat2 className="size-3.5" aria-hidden="true" />
              {formatCompactCount(shown.reposts)}
            </span>
          )}
        </div>
        <div className="flex items-center gap-3">
          {canOpenPlayer && (shown.video || shown.hasVideo) && (
            <button
              type="button"
              onClick={() => void playSocialVideo(entry)}
              className="inline-flex items-center gap-1 text-primary hover:underline"
            >
              <Play className="size-3" aria-hidden="true" />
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
              <ExternalLink className="size-3" aria-hidden="true" />
              原帖
            </a>
          )}
        </div>
      </div>
    ) : undefined;

  return (
    <SocialDetailLayout
      open={entry !== null}
      onOpenChange={(open) => !open && onClose()}
      accessibleTitle={shown?.title || "动态详情"}
      hasMedia={hasMediaStage}
      media={
        entry !== null && shown !== null && hasMediaStage ? (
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
            onOpenPlayer={canOpenPlayer ? () => void playSocialVideo(entry) : undefined}
          />
        ) : undefined
      }
      header={header}
      body={content}
      footer={footer}
    />
  );
}
