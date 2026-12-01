/** 社交图文详情内置配乐控制条：自动起播、静音切换、进度拖拽与策略拦截提示。 */

import { useEffect, useRef, useState, type ChangeEvent, type ReactElement } from "react";
import { Music2, Pause, Play, RotateCcw, Volume2, VolumeX } from "lucide-react";

interface SocialAudioBarProps {
  src: string;
  title?: string;
}

function fmtSec(sec: number): string {
  if (!Number.isFinite(sec) || sec <= 0) return "0:00";
  const total = Math.floor(sec);
  return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, "0")}`;
}

export function SocialAudioBar({ src, title }: SocialAudioBarProps): ReactElement {
  const audioRef = useRef<HTMLAudioElement | null>(null);
  const [playing, setPlaying] = useState(false);
  const [muted, setMuted] = useState(false);
  const [blocked, setBlocked] = useState(false);
  const [failed, setFailed] = useState(false);
  const [duration, setDuration] = useState(0);
  const [currentTime, setCurrentTime] = useState(0);
  const [retrySeq, setRetrySeq] = useState(0);

  useEffect(() => {
    void retrySeq;
    setPlaying(false);
    setBlocked(false);
    setFailed(false);
    setDuration(0);
    setCurrentTime(0);
    const el = audioRef.current;
    if (el === null || !src) return;
    el.muted = false;
    setMuted(false);
    void el.play().then(
      () => {
        setPlaying(true);
        setBlocked(false);
      },
      () => {
        setPlaying(false);
        setBlocked(true);
      },
    );
  }, [src, retrySeq]);

  const togglePlay = () => {
    const el = audioRef.current;
    if (el === null) return;
    if (el.paused) {
      el.muted = muted;
      void el.play().then(
        () => {
          setPlaying(true);
          setBlocked(false);
        },
        () => setBlocked(true),
      );
      return;
    }
    el.pause();
    setPlaying(false);
  };

  const toggleMute = () => {
    const el = audioRef.current;
    if (el === null) return;
    const next = !el.muted;
    el.muted = next;
    setMuted(next);
  };

  const handleSeek = (e: ChangeEvent<HTMLInputElement>) => {
    const el = audioRef.current;
    const val = Number(e.target.value);
    if (el === null || !Number.isFinite(val)) return;
    el.currentTime = val;
    setCurrentTime(val);
  };

  return (
    <div className="flex shrink-0 items-center gap-2.5 border-t border-white/10 bg-zinc-900/95 px-3 py-2 text-xs text-white/90">
      <audio
        key={`${src}|${retrySeq}`}
        ref={audioRef}
        src={src}
        autoPlay
        loop
        preload="auto"
        onPlay={() => {
          setPlaying(true);
          setBlocked(false);
        }}
        onPause={() => setPlaying(false)}
        onLoadedMetadata={(e) => setDuration(e.currentTarget.duration || 0)}
        onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime)}
        onError={() => {
          setPlaying(false);
          setFailed(true);
        }}
      >
        <track kind="captions" />
      </audio>

      <button
        type="button"
        onClick={failed ? () => setRetrySeq((n) => n + 1) : togglePlay}
        aria-label={failed ? "重试配乐" : playing ? "暂停配乐" : "播放配乐"}
        className="inline-flex h-7 shrink-0 items-center gap-1 rounded-full bg-white/12 px-2.5 font-medium text-white transition-colors hover:bg-white/22"
      >
        {failed ? (
          <>
            <RotateCcw className="size-3" aria-hidden="true" />
            <span>重试</span>
          </>
        ) : playing ? (
          <Pause className="size-3.5 fill-current" aria-hidden="true" />
        ) : (
          <>
            <Play className="size-3.5 fill-current" aria-hidden="true" />
            {blocked && <span className="text-[11px]">播放配乐</span>}
          </>
        )}
      </button>

      <div className="flex min-w-0 flex-1 items-center gap-2">
        <Music2
          className={`size-3.5 shrink-0 ${playing ? "animate-pulse text-emerald-400" : "text-white/65"}`}
          aria-hidden="true"
        />
        <span className="max-w-36 truncate font-medium text-white/90" title={title || "背景配乐"}>
          {title || "背景配乐"}
        </span>
        <input
          type="range"
          min={0}
          max={duration > 0 ? duration : 100}
          step={0.1}
          value={duration > 0 ? Math.min(currentTime, duration) : 0}
          disabled={duration <= 0 || failed}
          onChange={handleSeek}
          aria-label="配乐进度"
          className="h-1 min-w-16 flex-1 cursor-pointer accent-white disabled:cursor-default disabled:opacity-40"
        />
        <span className="shrink-0 text-[11px] text-white/60 tabular-nums">
          {fmtSec(currentTime)} / {fmtSec(duration)}
        </span>
      </div>

      <button
        type="button"
        onClick={toggleMute}
        aria-label={muted ? "取消静音" : "静音配乐"}
        className="grid size-7 shrink-0 place-items-center rounded-full text-white/75 transition-colors hover:bg-white/12 hover:text-white"
      >
        {muted ? <VolumeX className="size-3.5" /> : <Volume2 className="size-3.5" />}
      </button>
    </div>
  );
}
