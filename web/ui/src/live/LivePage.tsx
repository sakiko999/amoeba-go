/** 平台直播热门页骨架：带平台专属品牌画布与页头。 */

import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import { PlatformIcon, platformCssColor } from "platform-icons";
import { Spinner } from "../components/ui/spinner";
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
  const generation = useRef(0);
  const color = platformCssColor(namespace);

  const loadHot = useCallback(async () => {
    const gen = ++generation.current;
    setHot(null);
    setError(null);
    try {
      const list = await channels(namespace);
      if (gen !== generation.current) return;
      const found = list.find((channel) => channel.key === hotKey);
      if (found === undefined) {
        throw new Error(`平台渠道 ${hotKey} 不可用`);
      }
      setHot(found);
    } catch (err: unknown) {
      if (gen === generation.current) {
        setError(err instanceof Error ? err.message : String(err));
      }
    }
  }, [hotKey, namespace]);

  useEffect(() => {
    void loadHot();
    return () => {
      generation.current += 1;
    };
  }, [loadHot]);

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
            <Spinner className="text-muted-foreground" />
          ) : undefined
        }
      />
      {error !== null && (
        <ErrorBanner
          title="加载热门渠道失败"
          message={error}
          onRetry={() => void loadHot()}
        />
      )}
      {hot === null && error === null && (
        <div className="space-y-4">
          <ProgressBar label="正在获取平台渠道" accentColor={color} />
          <CardGridSkeleton count={6} columns={2} itemHeightClass="h-32" />
        </div>
      )}
      {hot !== null && (
        <LiveList namespace={namespace} channel={hot.key} info={hot.defaultInfo} label={title} />
      )}
    </PageShell>
  );
}
