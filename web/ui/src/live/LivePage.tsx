/** 平台直播热门页骨架：带平台专属品牌画布与页头。 */

import { useEffect, useState, type ReactElement } from "react";
import { Loader2 } from "lucide-react";
import { PlatformIcon, platformColor } from "platform-icons";
import {
  CardGridSkeleton,
  ErrorBanner,
  PageHeader,
  PageShell,
  ProgressBar,
} from "../patterns";
import { channels } from "./api";
import { LiveList } from "./LiveList";
import type { ChannelMeta } from "./types";

export function LivePage({
  namespace,
  title,
  hotKey,
}: {
  namespace: string;
  title: string;
  hotKey: string;
}): ReactElement {
  const [hot, setHot] = useState<ChannelMeta | null>(null);
  const [error, setError] = useState<string | null>(null);
  const color = platformColor(namespace);

  useEffect(() => {
    let alive = true;
    channels(namespace)
      .then((list) => {
        if (!alive) return;
        const found = list.find((channel) => channel.key === hotKey);
        if (found === undefined) {
          throw new Error(`平台渠道 ${hotKey} 不可用`);
        }
        setHot(found);
      })
      .catch((err: unknown) => {
        if (alive) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      alive = false;
    };
  }, [hotKey, namespace]);

  return (
    <PageShell accentColor={color} innerClassName="gap-7 pb-10">
      <PageHeader
        eyebrow="Live Discovery"
        accentColor={color}
        icon={<PlatformIcon namespace={namespace} />}
        title={title}
        description="实时热门直播间列表，滚动接近底部自动加载下一页"
        badge={
          hot === null && error === null ? (
            <Loader2 className="size-4 animate-spin text-muted-foreground" />
          ) : undefined
        }
      />
      {error !== null && <ErrorBanner title="加载热门渠道失败" message={error} />}
      {hot === null && error === null && (
        <div className="space-y-4">
          <ProgressBar label="正在获取平台渠道" accentColor={color} />
          <CardGridSkeleton count={4} columns={2} itemHeightClass="h-32" />
        </div>
      )}
      {hot !== null && (
        <LiveList namespace={namespace} channel={hot.key} info={hot.defaultInfo} label={title} />
      )}
    </PageShell>
  );
}
