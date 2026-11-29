/** 分区卡片：携带 categoryInfo 打开对应分区页，不依赖外链路由。 */

import { Button } from "@demo/ui";
import { useState } from "react";
import { openCategory } from "./api";
import type { FeedItem } from "./types";

export function CategoryCard({
  item,
  namespace,
}: {
  item: FeedItem;
  namespace: string;
}): React.ReactElement {
  const [error, setError] = useState<string | null>(null);
  const target = categoryTargetOf(item);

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
    <article className="flex w-full gap-3 rounded-xl border bg-card p-3">
      <div className="aspect-video w-36 shrink-0 overflow-hidden rounded-lg bg-accent">
        {item.thumbnail !== undefined && item.thumbnail !== "" ? (
          <img
            src={item.thumbnail}
            alt=""
            loading="lazy"
            decoding="async"
            referrerPolicy="no-referrer"
            className="size-full object-cover"
          />
        ) : null}
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <span className="line-clamp-2 text-sm font-medium">{item.title}</span>
        {item.summary !== undefined && item.summary !== "" ? (
          <span className="line-clamp-1 text-xs text-muted-foreground">{item.summary}</span>
        ) : null}
        {target !== null ? (
          <Button size="sm" className="mt-auto w-fit" onClick={onOpen}>
            查看直播间
          </Button>
        ) : (
          <p className="mt-auto text-xs text-muted-foreground">该分区缺少列表参数</p>
        )}
      </div>
      {error !== null && <p className="text-xs text-red-500">{error}</p>}
    </article>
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

