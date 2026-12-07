/** 分区卡片：Broadcast Studio 磨砂封面卡片，整卡可点击进入对应分区直播列表。 */

import { useState, type ReactElement } from "react";
import { ArrowUpRight } from "lucide-react";
import { platformCssColor, platformName } from "platform-icons";
import { MediaCover, StudioCard } from "../patterns";
import { openCategory } from "./api";
import type { FeedItem } from "./types";

export function CategoryCard({
  item,
  namespace,
}: {
  item: FeedItem;
  namespace: string;
}): ReactElement {
  const [error, setError] = useState<string | null>(null);
  const target = categoryTargetOf(item);
  const color = platformCssColor(namespace);
  const name = platformName(namespace);

  const onOpen = (): void => {
    if (target === null) return;
    setError(null);
    openCategory({
      namespace,
      channel: target.channel,
      info: target.info,
      title: item.title,
    }).catch((err: unknown) => {
      setError(err instanceof Error ? err.message : String(err));
    });
  };

  return (
    <StudioCard
      interactive={target !== null}
      accentColor={color}
      glow
      className={target !== null ? "flex flex-col" : "flex flex-col opacity-75"}
    >

      <MediaCover
        src={item.thumbnail}
        fallbackText={item.title || name}
        accentColor={color}
        className="w-full rounded-none border-b border-border/50 ring-0"
      />

      <div className="relative flex flex-1 flex-col gap-1.5 p-3.5">
        <div className="flex items-start justify-between gap-2">
          <h3 className="line-clamp-1 text-sm font-semibold">
            {target !== null ? (
              <button
                type="button"
                onClick={onOpen}
                className="text-left after:absolute after:inset-0 focus-visible:outline-none"
              >
                {item.title}
              </button>
            ) : (
              item.title
            )}
          </h3>
          {target !== null && (
            <ArrowUpRight className="size-4 shrink-0 text-muted-foreground transition-transform duration-200 group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-foreground" />
          )}
        </div>

        {item.summary !== undefined && item.summary !== "" ? (
          <p className="line-clamp-1 text-xs text-muted-foreground">{item.summary}</p>
        ) : (
          <p className="text-xs text-muted-foreground">
            {target !== null ? "进入该分区直播列表" : "该分区缺少列表参数"}
          </p>
        )}

        {error !== null && <p className="text-xs text-destructive">{error}</p>}
      </div>
    </StudioCard>
  );
}

export function categoryTargetOf(
  item: FeedItem,
): { channel: string; info: Record<string, string> } | null {
  if (item.categoryChannel === undefined || item.categoryInfo === undefined) return null;
  if (Object.keys(item.categoryInfo).length === 0) return null;
  return {
    channel: item.categoryChannel,
    info: item.categoryInfo,
  };
}
