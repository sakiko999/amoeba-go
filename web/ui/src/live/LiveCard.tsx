/** 直播间卡片：角落品牌光晕 + MediaCover + 直播状态 + 直接播放/主页操作。 */

import { useState, type ReactElement } from "react";
import { Play, Users } from "lucide-react";
import { platformColor, platformName } from "platform-icons";
import { Button } from "../components/ui/button";
import {
  formatCompactCount,
  LiveStatusBadge,
  MediaCover,
} from "../patterns";
import { openProfile, play } from "./api";
import type { FeedItem } from "./types";

export function LiveCard({
  item,
  namespace,
  label,
}: {
  item: FeedItem;
  namespace: string;
  label?: string;
}): ReactElement {
  const [error, setError] = useState<string | null>(null);
  const name = platformName(namespace, label);
  const color = platformColor(namespace);
  const image = item.thumbnail ?? item.author?.avatar;

  const actions = [
    { run: () => play(item, namespace), label: "进入直播间", show: item.url !== undefined },
    { run: () => openProfile(item, namespace), label: "主页", show: true },
  ].filter((action) => action.show);

  const runAction = async (action: () => Promise<void>): Promise<void> => {
    setError(null);
    try {
      await action();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <article className="group relative flex w-full flex-col gap-3 overflow-hidden rounded-2xl border border-border/80 bg-card/90 p-3.5 shadow-xs transition-all hover:border-border hover:shadow-md">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-12 -right-12 size-32 rounded-full opacity-15 blur-2xl transition-opacity duration-300 group-hover:opacity-35"
        style={{
          background: `radial-gradient(circle, ${color}, transparent 70%)`,
        }}
      />

      <button
        type="button"
        onClick={() => void runAction(() => openProfile(item, namespace))}
        className="relative flex w-full gap-3.5 rounded-xl text-left focus-visible:outline-2 focus-visible:outline-primary"
      >
        <MediaCover
          src={image}
          fallbackText={name}
          accentColor={color}
          liveStatus={item.liveStatus}
          showPlayOverlay={item.url !== undefined}
          className="w-36 shrink-0 sm:w-40"
        />
        <div className="flex min-w-0 flex-1 flex-col gap-1.5">
          <span className="line-clamp-2 text-sm font-semibold leading-snug">
            {item.title}
          </span>
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
            {item.author?.name !== undefined && item.author.name !== "" && (
              <span className="truncate font-medium text-foreground/85">
                {item.author.name}
              </span>
            )}
            {item.online !== undefined && (
              <span className="inline-flex items-center gap-1 tabular-nums">
                <Users className="size-3" />
                {formatCompactCount(item.online)}
              </span>
            )}
          </div>
        </div>
      </button>

      <div className="relative flex items-center justify-between gap-2 border-t border-border/50 pt-2.5">
        <div className="flex gap-1.5">
          {actions.map((action) => (
            <Button
              key={action.label}
              variant={action.label === "进入直播间" ? "secondary" : "outline"}
              size="sm"
              className="h-7 gap-1 rounded-xl px-2.5 text-xs"
              onClick={() => void runAction(action.run)}
            >
              {action.label === "进入直播间" ? <Play className="size-3" /> : null}
              {action.label}
            </Button>
          ))}
        </div>
        {item.liveStatus === "offline" && <LiveStatusBadge status="offline" />}
      </div>
      {error !== null && <p className="relative line-clamp-1 text-xs text-destructive">{error}</p>}
    </article>
  );
}
