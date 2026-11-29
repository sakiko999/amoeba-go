/** 平台分区目录页：读取分类列表渠道并渲染 Broadcast Studio 风格分区卡片。 */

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
import {
  channels,
  fetchPage,
  liveTarget,
  onOpenCategory,
  type OpenCategoryParams,
} from "./api";
import { CategoryGrid } from "./CategoryGrid";
import { LiveList } from "./LiveList";
import type { FeedItem } from "./types";

export function LiveCategoryPage({
  namespace,
  title,
  categoryKey,
}: {
  namespace: string;
  title: string;
  categoryKey: string;
}): ReactElement {
  const [target, setTarget] = useState<OpenCategoryParams | null>(null);

  useEffect(() => {
    let alive = true;
    void liveTarget()
      .then((value) => {
        if (alive) setTarget(value);
      })
      .catch((err: unknown) => console.warn("live: 取分区目标失败", err));
    onOpenCategory((value) => setTarget(value));
    return () => {
      alive = false;
    };
  }, []);

  if (target === null) {
    return <CategoryPage namespace={namespace} title={title} categoryKey={categoryKey} />;
  }
  return <CategoryList target={target} />;
}

export function CategoryPage({
  namespace,
  title,
  categoryKey,
}: {
  namespace: string;
  title: string;
  categoryKey: string;
}): ReactElement {
  const [items, setItems] = useState<FeedItem[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const color = platformColor(namespace);

  useEffect(() => {
    let alive = true;
    channels(namespace)
      .then(async (list) => {
        const channel = list.find((item) => item.key === categoryKey);
        if (channel === undefined) {
          throw new Error(`平台渠道 ${categoryKey} 不可用`);
        }
        const page = await fetchPage({
          namespace,
          channel: channel.key,
          info: channel.defaultInfo,
        });
        if (!alive) return;
        setItems(page.items);
      })
      .catch((err: unknown) => {
        if (alive) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      alive = false;
    };
  }, [categoryKey, namespace]);

  return (
    <PageShell accentColor={color} innerClassName="gap-7 pb-10">
      <PageHeader
        eyebrow="Categories"
        accentColor={color}
        icon={<PlatformIcon namespace={namespace} />}
        title={title}
        description="选择感兴趣的分区查看正在直播的主播"
        badge={
          items === null && error === null ? (
            <Loader2 className="size-4 animate-spin text-muted-foreground" />
          ) : undefined
        }
      />
      {error !== null && <ErrorBanner title="加载分区失败" message={error} />}
      {items === null && error === null && (
        <div className="space-y-4">
          <ProgressBar label="正在加载平台分区" accentColor={color} />
          <CardGridSkeleton count={6} columns={3} itemHeightClass="h-44" />
        </div>
      )}
      {items !== null && <CategoryGrid items={items} namespace={namespace} />}
    </PageShell>
  );
}

function CategoryList({ target }: { target: OpenCategoryParams }): ReactElement {
  const color = platformColor(target.namespace);
  return (
    <PageShell accentColor={color} innerClassName="gap-7 pb-10">
      <PageHeader
        eyebrow="Category Rooms"
        accentColor={color}
        icon={<PlatformIcon namespace={target.namespace} />}
        title={target.title}
        description="分区实时直播间列表"
      />
      <LiveList namespace={target.namespace} channel={target.channel} info={target.info} />
    </PageShell>
  );
}
