/** 平台分区目录页：读取分类列表渠道并渲染可进入的分区卡片。 */

import { Loader2 } from "lucide-react";
import { useEffect, useState } from "react";
import {
  channels,
  fetchPage,
  liveTarget,
  type OpenCategoryParams,
  onOpenCategory,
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
}): React.ReactElement {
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
}): React.ReactElement {
  const [items, setItems] = useState<FeedItem[] | null>(null);
  const [error, setError] = useState<string | null>(null);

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
    <main className="mx-auto max-w-5xl space-y-4 p-6">
      <header className="flex items-center gap-2">
        <h1 className="text-lg font-semibold">{title}</h1>
        {items === null && error === null ? (
          <Loader2 className="size-4 animate-spin text-muted-foreground" />
        ) : null}
      </header>
      {error !== null && <p className="text-sm text-destructive">{error}</p>}
      {items !== null && (
        <CategoryGrid items={items} namespace={namespace} />
      )}
    </main>
  );
}

function CategoryList({ target }: { target: OpenCategoryParams }): React.ReactElement {
  return (
    <main className="mx-auto max-w-5xl space-y-4 p-6">
      <h1 className="text-lg font-semibold">{target.title}</h1>
      <LiveList namespace={target.namespace} channel={target.channel} info={target.info} />
    </main>
  );
}

