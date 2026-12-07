/** 社交详情固定框左栏媒体舞台：支持视频自动加载与静音降级、实况切换、抖音图文自动轮播与配乐。 */

import { useEffect, useRef, useState, type ReactElement } from "react";
import {
  ChevronLeft,
  ChevronRight,
  ExternalLink,
  ImageIcon,
  Pause,
  Play,
  RotateCcw,
  Sparkles,
  Volume2,
  VolumeX,
} from "lucide-react";
import { Button } from "../components/ui/button";
import { Spinner } from "../components/ui/spinner";
import { SocialAudioBar } from "./SocialAudioBar";

export interface SocialStageImage {
  url: string;
  width?: number;
  height?: number;
  liveVideo?: string;
}

interface SocialMediaStageProps {
  title: string;
  images: SocialStageImage[];
  activeIndex: number;
  video?: string;
  hasVideo?: boolean;
  resolvingVideo?: boolean;
  poster?: string;
  audio?: string;
  audioTitle?: string;
  onSelect: (index: number) => void;
  onOpenPlayer?: () => void;
}

const DOUYIN_SLIDE_MS = 4500;

export function SocialMediaStage({
  title,
  images,
  activeIndex,
  video,
  hasVideo,
  resolvingVideo,
  poster,
  audio,
  audioTitle,
  onSelect,
  onOpenPlayer,
}: SocialMediaStageProps): ReactElement {
  const safeIdx = images.length > 0 ? Math.min(activeIndex, images.length - 1) : 0;
  const current = images[safeIdx];
  const hasPostVideo = Boolean(video);
  const hasLive = Boolean(current?.liveVideo);
  const hasAudio = Boolean(audio);
  const isDouyinSlide = !hasPostVideo && images.length > 1 && hasAudio;

  const mediaKey = `${safeIdx}|${current?.liveVideo ?? ""}|${video ?? ""}`;
  const [livePref, setLivePref] = useState<{ key: string; prefer: boolean } | null>(null);
  const [failedInfo, setFailedInfo] = useState<{ key: string; seq: number } | null>(null);
  const [retrySeq, setRetrySeq] = useState(0);
  const [buffering, setBuffering] = useState(false);
  const [mutedFallback, setMutedFallback] = useState(false);
  const [liveMuted, setLiveMuted] = useState(true);
  const slideScopeKey = `${images[0]?.url ?? ""}|${images.length}|${String(hasAudio)}|${video ?? ""}`;
  const [autoSlidePref, setAutoSlidePref] = useState<{ scope: string; enabled: boolean } | null>(null);
  const autoSlide = autoSlidePref?.scope === slideScopeKey ? autoSlidePref.enabled : true;

  const preferLive = livePref?.key === mediaKey ? livePref.prefer : true;
  const videoFailed = failedInfo?.key === mediaKey && failedInfo.seq === retrySeq;
  const coverURL = poster || current?.url || images[0]?.url;

  const postVideoRef = useRef<HTMLVideoElement | null>(null);
  const liveVideoRef = useRef<HTMLVideoElement | null>(null);
  const thumbRefs = useRef<Array<HTMLButtonElement | null>>([]);
  const onSelectRef = useRef(onSelect);
  onSelectRef.current = onSelect;

  useEffect(() => {
    void video;
    void retrySeq;
    setBuffering(false);
    setMutedFallback(false);
    const el = postVideoRef.current;
    if (!hasPostVideo || el === null) return;
    el.muted = false;
    void el.play().catch((err: unknown) => {
      if (err instanceof DOMException && err.name === "NotAllowedError") {
        el.muted = true;
        setMutedFallback(true);
        void el.play().catch(() => {});
      }
    });
  }, [hasPostVideo, video, retrySeq]);

  useEffect(() => {
    void safeIdx;
    void retrySeq;
    const liveSrc = current?.liveVideo;
    const el = liveVideoRef.current;
    if (hasPostVideo || !liveSrc || !preferLive || el === null) return;
    void el.play().catch(() => {});
  }, [hasPostVideo, preferLive, safeIdx, current?.liveVideo, retrySeq]);

  useEffect(() => {
    if (images.length <= 1) return;
    const nextUrl = images[(safeIdx + 1) % images.length]?.url;
    if (nextUrl) {
      const preload = new Image();
      preload.referrerPolicy = "no-referrer";
      preload.src = nextUrl;
    }
    thumbRefs.current[safeIdx]?.scrollIntoView({ inline: "nearest", block: "nearest" });
  }, [images, safeIdx]);

  useEffect(() => {
    if (!isDouyinSlide || !autoSlide || hasLive) return;
    const timer = window.setInterval(() => {
      onSelectRef.current((safeIdx + 1) % images.length);
    }, DOUYIN_SLIDE_MS);
    return () => window.clearInterval(timer);
  }, [isDouyinSlide, autoSlide, hasLive, safeIdx, images.length]);

  const stepTo = (idx: number) => {
    setAutoSlidePref({ scope: slideScopeKey, enabled: false });
    onSelect(idx);
  };

  const unmutePostVideo = () => {
    const el = postVideoRef.current;
    if (el === null) return;
    el.muted = false;
    setMutedFallback(false);
    void el.play().catch(() => {});
  };

  return (
    <div className="relative flex h-full min-h-0 w-full flex-col overflow-hidden bg-zinc-950 select-none">
      {isDouyinSlide && (
        <fieldset aria-label="图文进度" className="m-0 flex shrink-0 gap-1 border-0 px-3 pt-2.5 pb-0">
          {images.map((img, i) => (
            <button
              key={img.url}
              type="button"
              aria-label={`跳到第 ${i + 1} 张`}
              onClick={() => stepTo(i)}
              className={
                "h-1 flex-1 rounded-full transition-colors " +
                (i <= safeIdx ? "bg-white/90" : "bg-white/25 hover:bg-white/45")
              }
            />
          ))}
        </fieldset>
      )}

      <div className="relative flex min-h-0 flex-1 w-full items-center justify-center overflow-hidden p-2 sm:p-3">
        {hasPostVideo && !videoFailed ? (
          <video
            key={`${video}|${retrySeq}`}
            ref={postVideoRef}
            src={video}
            poster={coverURL}
            controls
            autoPlay
            loop
            playsInline
            preload="auto"
            onLoadStart={() => setBuffering(true)}
            onWaiting={() => setBuffering(true)}
            onCanPlay={() => setBuffering(false)}
            onPlaying={() => setBuffering(false)}
            onError={() => {
              setBuffering(false);
              setFailedInfo({ key: mediaKey, seq: retrySeq });
            }}
            className="size-full rounded object-contain"
          >
            <track kind="captions" />
          </video>
        ) : hasPostVideo && videoFailed ? (
          <div className="relative flex size-full flex-col items-center justify-center gap-3 text-center text-xs text-white/80">
            {coverURL && (
              <img
                src={coverURL}
                alt={title}
                referrerPolicy="no-referrer"
                className="max-h-[62%] w-full rounded object-contain opacity-65"
              />
            )}
            <p>内嵌视频加载失败（可重试或切换独立播放器）</p>
            <div className="flex items-center gap-2">
              <Button
                type="button"
                size="sm"
                variant="secondary"
                onClick={() => setRetrySeq((n) => n + 1)}
                className="gap-1.5 rounded-xl text-xs"
              >
                <RotateCcw className="size-3.5" aria-hidden="true" />
                重试加载
              </Button>
              {onOpenPlayer !== undefined && (
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  onClick={onOpenPlayer}
                  className="gap-1.5 rounded-xl text-xs"
                >
                  <ExternalLink className="size-3.5" aria-hidden="true" />
                  独立播放器
                </Button>
              )}
            </div>
          </div>
        ) : hasLive && preferLive && !videoFailed ? (
          <video
            key={`${current?.liveVideo}|${retrySeq}`}
            ref={liveVideoRef}
            src={current?.liveVideo}
            poster={current?.url}
            autoPlay
            loop
            muted={liveMuted}
            playsInline
            preload="auto"
            onClick={(e) => {
              const el = e.currentTarget;
              if (el.paused) void el.play();
              else el.pause();
            }}
            onLoadStart={() => setBuffering(true)}
            onWaiting={() => setBuffering(true)}
            onCanPlay={() => setBuffering(false)}
            onPlaying={() => setBuffering(false)}
            onError={() => {
              setBuffering(false);
              setFailedInfo({ key: mediaKey, seq: retrySeq });
            }}
            className="size-full cursor-pointer object-contain"
          >
            <track kind="captions" />
          </video>
        ) : coverURL ? (
          <img
            src={hasPostVideo || resolvingVideo ? coverURL : current?.url}
            alt={title}
            referrerPolicy="no-referrer"
            className="size-full object-contain"
          />
        ) : null}

        {(buffering || (Boolean(resolvingVideo) && !hasPostVideo && Boolean(hasVideo))) && (
          <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center gap-2 bg-black/30">
            <span className="grid size-12 place-items-center rounded-full bg-zinc-900/80 text-white shadow-lg">
              <Spinner className="size-5" aria-hidden="true" />
            </span>
            {resolvingVideo && !hasPostVideo && (
              <span className="rounded-full bg-black/70 px-3 py-1 text-xs text-white/90">
                正在解析视频直链…
              </span>
            )}
          </div>
        )}

        {hasPostVideo && mutedFallback && !videoFailed && (
          <button
            type="button"
            onClick={unmutePostVideo}
            className="absolute top-3 left-3 inline-flex items-center gap-1.5 rounded-full bg-black/70 px-2.5 py-1 text-[11px] font-medium text-white backdrop-blur-xs transition-colors hover:bg-black/85"
          >
            <VolumeX className="size-3.5" aria-hidden="true" />
            已静音 · 点击开启声音
          </button>
        )}

        {!hasPostVideo && hasLive && (
          <div className="absolute top-3 left-3 flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => {
                setRetrySeq((n) => n + 1);
                setLivePref({ key: mediaKey, prefer: !preferLive || videoFailed });
              }}
              className="inline-flex items-center gap-1 rounded-full bg-black/70 px-2.5 py-1 text-[11px] font-medium text-white backdrop-blur-xs transition-colors hover:bg-black/85"
            >
              {preferLive && !videoFailed ? (
                <>
                  <ImageIcon className="size-3" aria-hidden="true" />
                  切为静态图
                </>
              ) : (
                <>
                  <Sparkles className="size-3" aria-hidden="true" />
                  {videoFailed ? "重试 LIVE 实况" : "播放 LIVE 实况"}
                </>
              )}
            </button>
            {preferLive && !videoFailed && (
              <button
                type="button"
                aria-label={liveMuted ? "开启实况声音" : "静音实况"}
                onClick={() => setLiveMuted((m) => !m)}
                className="grid size-7 place-items-center rounded-full bg-black/70 text-white backdrop-blur-xs transition-colors hover:bg-black/85"
              >
                {liveMuted ? <VolumeX className="size-3.5" /> : <Volume2 className="size-3.5" />}
              </button>
            )}
          </div>
        )}

        {!hasPostVideo && images.length > 1 && (
          <div className="absolute bottom-3 left-1/2 z-10 flex -translate-x-1/2 items-center gap-1 rounded-full bg-black/68 px-2 py-1 text-white backdrop-blur-xs">
            <button
              type="button"
              aria-label="上一张"
              onClick={() => stepTo(safeIdx > 0 ? safeIdx - 1 : images.length - 1)}
              className="grid size-7 place-items-center rounded-full transition-colors hover:bg-white/15"
            >
              <ChevronLeft className="size-4" />
            </button>
            <span className="px-1.5 text-xs font-medium tabular-nums">
              {safeIdx + 1} / {images.length}
            </span>
            <button
              type="button"
              aria-label="下一张"
              onClick={() => stepTo((safeIdx + 1) % images.length)}
              className="grid size-7 place-items-center rounded-full transition-colors hover:bg-white/15"
            >
              <ChevronRight className="size-4" />
            </button>
            {isDouyinSlide && (
              <button
                type="button"
                aria-label={autoSlide ? "暂停自动轮播" : "开启自动轮播"}
                onClick={() => setAutoSlidePref({ scope: slideScopeKey, enabled: !autoSlide })}
                className="grid size-7 place-items-center rounded-full text-white/85 transition-colors hover:bg-white/15 hover:text-white"
              >
                {autoSlide ? <Pause className="size-3.5" /> : <Play className="size-3.5" />}
              </button>
            )}
          </div>
        )}
      </div>

      {audio !== undefined && audio !== "" && (
        <SocialAudioBar src={audio} title={audioTitle} />
      )}

      {!hasPostVideo && images.length > 1 && (
        <div className="ui-scrollbar ui-scrollbar-dark flex shrink-0 gap-1.5 overflow-x-auto border-t border-white/10 bg-zinc-950/90 px-3 py-2">
          {images.map((img, i) => (
            <button
              key={img.url}
              ref={(el) => {
                thumbRefs.current[i] = el;
              }}
              type="button"
              aria-label={`查看第 ${i + 1} 张`}
              onClick={() => stepTo(i)}
              className={
                "relative size-11 shrink-0 overflow-hidden rounded border-2 transition-opacity " +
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
              {Boolean(img.liveVideo) && (
                <span className="absolute right-0.5 bottom-0.5 size-2 rounded-full bg-emerald-400 ring-1 ring-black/60" />
              )}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
