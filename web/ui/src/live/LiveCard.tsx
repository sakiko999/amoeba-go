/** 直播间卡片：热门与分区共用，点击进入主播主页，主按钮直接播放。 */

import { Badge, Button } from "@demo/ui";
import { Play } from "lucide-react";
import { platformColor, platformName } from "platform-icons";
import { useState } from "react";
import { openProfile, play } from "./api";
import type { FeedItem } from "./types";

function formatCount(value: number): string {
  if (value >= 10000) {
    return `${(value / 10000).toFixed(1).replace(/\.0$/, "")}万`;
  }
  return String(value);
}

export function LiveCard({
  item,
  namespace,
  label,
}: {
  item: FeedItem;
  namespace: string;
  label?: string;
}): React.ReactElement {
  const [imgFailed, setImgFailed] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const name = platformName(namespace, label);
  const image = item.thumbnail ?? item.author?.avatar;
  const meta = [
    item.author?.name,
    item.online !== undefined ? `${formatCount(item.online)} 人气` : undefined,
  ].filter((part): part is string => part !== undefined);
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
    <article className="flex w-full flex-col gap-2 rounded-xl border bg-card p-3">
      <button
        type="button"
        onClick={() => void runAction(() => openProfile(item, namespace))}
        className="flex w-full gap-3 rounded-lg text-left focus-visible:outline-2 focus-visible:outline-primary"
      >
        <div className="relative aspect-video w-40 shrink-0 overflow-hidden rounded-lg bg-accent">
          {image !== undefined && !imgFailed ? (
            <img
              src={image}
              alt=""
              loading="lazy"
              decoding="async"
              referrerPolicy="no-referrer"
              className="size-full object-cover"
              onError={() => setImgFailed(true)}
            />
          ) : (
            <div
              className="flex size-full items-center justify-center text-xl font-bold text-white/90"
              style={{ backgroundColor: platformColor(namespace) }}
            >
              {name.slice(0, 1)}
            </div>
          )}
          {item.liveStatus === "live" && (
            <span className="absolute top-1.5 left-1.5 flex items-center gap-1 rounded-full bg-black/70 px-2 py-0.5 text-[10px] font-medium text-white">
              <span className="size-1.5 animate-pulse rounded-full bg-red-500" />
              直播中
            </span>
          )}
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-1.5">
          <span className="line-clamp-2 text-sm font-medium">{item.title}</span>
          {meta.length > 0 && (
            <span className="line-clamp-1 text-xs text-muted-foreground">
              {meta.join(" · ")}
            </span>
          )}
        </div>
      </button>
      <div className="flex items-center justify-between gap-2">
        <div className="flex gap-1.5">
          {actions.map((action) => (
            <Button
              key={action.label}
              variant="outline"
              size="sm"
              className="h-7 px-2 text-xs"
              onClick={() => void runAction(action.run)}
            >
              {action.label === "进入直播间" ? <Play className="size-3.5" /> : null}
              {action.label}
            </Button>
          ))}
        </div>
        {item.liveStatus === "offline" ? (
          <Badge variant="outline" className="text-muted-foreground">未开播</Badge>
        ) : null}
      </div>
      {error !== null && <p className="line-clamp-1 text-xs text-red-500">{error}</p>}
    </article>
  );
}

