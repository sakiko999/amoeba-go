/** 统一 Social 详情弹窗：打开即先展示已有内容，并按平台异步拉取全文/全量图集（小红书笔记、微博长文）。 */

import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import {
  Button,
  Dialog,
  DialogContent,
  DialogTitle,
  ErrorBanner,
  formatCompactCount,
} from "@demo/ui";
import {
  ChevronLeft,
  ChevronRight,
  Heart,
  Loader2,
  MessageCircle,
  Play,
  Repeat2,
} from "lucide-react";
import { socialDetail, type ProfileSocialItem } from "./host";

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

  const needsRemoteDetail = platform === "xhs" || platform === "weibo";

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
  const currentImg = images[safeIdx];

  useEffect(() => {
    if (item === null || images.length <= 1) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "ArrowLeft") setImgIdx((i) => (i > 0 ? i - 1 : images.length - 1));
      if (e.key === "ArrowRight") setImgIdx((i) => (i + 1) % images.length);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [images.length, item]);

  const body = (shown?.content ?? shown?.title ?? "").trim();
  const timeText = formatTime(shown?.publishedAt);

  return (
    <Dialog open={item !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="max-h-[88vh] max-w-4xl overflow-hidden border-border/80 bg-background p-0 sm:max-w-4xl">
        <DialogTitle className="sr-only">{shown?.title ?? "动态详情"}</DialogTitle>
        {shown !== null && (
          <div className="flex max-h-[88vh] flex-col md:grid md:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]">
            {images.length > 0 && (
              <div className="relative flex flex-col justify-between bg-black/90">
                <div className="relative flex min-h-64 flex-1 items-center justify-center overflow-hidden p-3">
                  <img
                    src={currentImg?.url}
                    alt={shown.title}
                    referrerPolicy="no-referrer"
                    className="max-h-[68vh] w-full object-contain"
                  />
                  {images.length > 1 && (
                    <>
                      <Button
                        type="button"
                        size="icon"
                        variant="secondary"
                        aria-label="上一张"
                        onClick={() => setImgIdx((i) => (i > 0 ? i - 1 : images.length - 1))}
                        className="absolute left-3 top-1/2 size-8 -translate-y-1/2 rounded-full bg-black/60 text-white hover:bg-black/80"
                      >
                        <ChevronLeft className="size-4" />
                      </Button>
                      <Button
                        type="button"
                        size="icon"
                        variant="secondary"
                        aria-label="下一张"
                        onClick={() => setImgIdx((i) => (i + 1) % images.length)}
                        className="absolute right-3 top-1/2 size-8 -translate-y-1/2 rounded-full bg-black/60 text-white hover:bg-black/80"
                      >
                        <ChevronRight className="size-4" />
                      </Button>
                      <span className="absolute right-3 bottom-3 rounded-full bg-black/65 px-2.5 py-0.5 text-xs text-white tabular-nums">
                        {safeIdx + 1} / {images.length}
                      </span>
                    </>
                  )}
                </div>
                {images.length > 1 && (
                  <div className="flex gap-1.5 overflow-x-auto border-t border-white/10 bg-black/60 px-3 py-2">
                    {images.map((img, i) => (
                      <button
                        key={img.url}
                        type="button"
                        onClick={() => setImgIdx(i)}
                        className={
                          "size-11 shrink-0 overflow-hidden rounded border-2 transition-opacity " +
                          (i === safeIdx
                            ? "border-white opacity-100"
                            : "border-transparent opacity-55 hover:opacity-85")
                        }
                      >
                        <img
                          src={img.url}
                          alt={`缩略图 ${i + 1}`}
                          referrerPolicy="no-referrer"
                          className="size-full object-cover"
                        />
                      </button>
                    ))}
                  </div>
                )}
              </div>
            )}

            <div
              className={
                "flex min-h-0 flex-1 flex-col overflow-y-auto p-5 sm:p-6 " +
                (images.length === 0 ? "md:col-span-2" : "")
              }
            >
              <div className="flex items-center justify-between gap-3 border-b border-border/60 pb-3 pr-7">
                <div className="flex min-w-0 items-center gap-2.5">
                  {shown.author?.avatar ? (
                    <img
                      src={shown.author.avatar}
                      alt={shown.author.name}
                      referrerPolicy="no-referrer"
                      className="size-9 shrink-0 rounded-full object-cover ring-1 ring-border/60"
                    />
                  ) : (
                    <span
                      className="flex size-9 shrink-0 items-center justify-center rounded-full text-xs font-semibold text-white"
                      style={{ backgroundColor: accentColor }}
                    >
                      {(shown.author?.name ?? "动").slice(0, 1)}
                    </span>
                  )}
                  <div className="min-w-0">
                    <p className="truncate text-sm font-semibold">{shown.author?.name ?? "动态"}</p>
                    {timeText !== "" && <p className="text-xs text-muted-foreground">{timeText}</p>}
                  </div>
                </div>
                {loading && (
                  <span className="inline-flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground">
                    <Loader2 className="size-3.5 animate-spin" />
                    加载详情…
                  </span>
                )}
              </div>

              {error !== null && (
                <div className="pt-3">
                  <ErrorBanner
                    title="详情补全失败（已展示列表快照）"
                    message={error}
                    onRetry={() => item !== null && void fetchDetail(item)}
                  />
                </div>
              )}

              <div className="flex flex-1 flex-col gap-3 py-4">
                {shown.title !== "" && shown.title !== body && (
                  <h2 className="text-base font-semibold leading-snug">{shown.title}</h2>
                )}
                {body !== "" && (
                  <p className="text-sm leading-relaxed whitespace-pre-wrap break-words text-foreground/95">
                    {body}
                  </p>
                )}
                {shown.hasVideo && (
                  <p className="inline-flex w-fit items-center gap-1.5 rounded-lg bg-muted px-2.5 py-1 text-xs text-muted-foreground">
                    <Play className="size-3" />
                    该条目包含视频媒体
                  </p>
                )}
              </div>

              {(shown.likes !== undefined || shown.replies !== undefined || shown.reposts !== undefined) && (
                <div className="mt-auto flex flex-wrap items-center gap-5 border-t border-border/60 pt-3 text-xs text-muted-foreground tabular-nums">
                  {shown.likes !== undefined && shown.likes > 0 && (
                    <span className="inline-flex items-center gap-1.5">
                      <Heart className="size-3.5" />
                      {formatCompactCount(shown.likes)}
                    </span>
                  )}
                  {shown.replies !== undefined && shown.replies > 0 && (
                    <span className="inline-flex items-center gap-1.5">
                      <MessageCircle className="size-3.5" />
                      {formatCompactCount(shown.replies)}
                    </span>
                  )}
                  {shown.reposts !== undefined && shown.reposts > 0 && (
                    <span className="inline-flex items-center gap-1.5">
                      <Repeat2 className="size-3.5" />
                      {formatCompactCount(shown.reposts)}
                    </span>
                  )}
                </div>
              )}
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
