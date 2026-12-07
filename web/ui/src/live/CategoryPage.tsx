/** 平台分区目录页：读取分类列表渠道并渲染 Broadcast Studio 风格分区卡片。 */

import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import { ArrowLeft, LayoutGrid } from "lucide-react";
import { PlatformIcon, platformCssColor } from "platform-icons";
import { Button } from "../components/ui/button";
import { Spinner } from "../components/ui/spinner";
import {
  CardGridSkeleton,
  EmptyState,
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
    const off = onOpenCategory((value) => {
      if (alive) setTarget(value);
    });
    return () => {
      alive = false;
      off();
    };
  }, []);

  if (target === null) {
    return <CategoryPage namespace={namespace} title={title} categoryKey={categoryKey} />;
  }
  return (
    <CategoryList
      target={target}
      fallbackTitle={title}
      onBack={() => setTarget(null)}
    />
  );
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
  const generation = useRef(0);
  const color = platformCssColor(namespace);

  const loadCategories = useCallback(async () => {
    const gen = ++generation.current;
    setItems(null);
    setError(null);
    try {
      const list = await channels(namespace);
      if (gen !== generation.current) return;
      const channel = list.find((item) => item.key === categoryKey);
      if (channel === undefined) {
        throw new Error(`平台渠道 ${categoryKey} 不可用`);
      }
      const page = await fetchPage({
        namespace,
        channel: channel.key,
        info: channel.defaultInfo,
      });
      if (gen !== generation.current) return;
      setItems(page.items);
    } catch (err: unknown) {
      if (gen === generation.current) {
        setError(err instanceof Error ? err.message : String(err));
      }
    }
  }, [categoryKey, namespace]);

  useEffect(() => {
    void loadCategories();
    return () => {
      generation.current += 1;
    };
  }, [loadCategories]);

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
            <Spinner className="text-muted-foreground" />
          ) : undefined
        }
      />
      {error !== null && (
        <ErrorBanner
          title="加载分区失败"
          message={error}
          onRetry={() => void loadCategories()}
        />
      )}
      {items === null && error === null && (
        <div className="space-y-4">
          <ProgressBar label="正在加载平台分区" accentColor={color} />
          <CardGridSkeleton count={6} columns={3} itemHeightClass="h-44" />
        </div>
      )}
      {items !== null && items.length === 0 && (
        <EmptyState
          icon={<LayoutGrid />}
          title="暂无直播分区"
          description="当前平台暂未返回可用分区目录"
        />
      )}
      {items !== null && items.length > 0 && (
        <CategoryGrid items={items} namespace={namespace} />
      )}
    </PageShell>
  );
}

function CategoryList({
  target,
  fallbackTitle,
  onBack,
}: {
  target: OpenCategoryParams;
  fallbackTitle: string;
  onBack: () => void;
}): ReactElement {
  const color = platformCssColor(target.namespace);
  const displayTitle = target.title || fallbackTitle;
  return (
    <PageShell accentColor={color} innerClassName="gap-7 pb-10">
      <PageHeader
        eyebrow="Category Rooms"
        accentColor={color}
        icon={<PlatformIcon namespace={target.namespace} />}
        title={displayTitle}
        description="分区实时直播间列表"
        actions={
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-8 gap-1.5 rounded-xl text-xs"
            onClick={onBack}
          >
            <ArrowLeft className="size-3.5" aria-hidden="true" />
            返回全部分区
          </Button>
        }
      />
      <LiveList
        namespace={target.namespace}
        channel={target.channel}
        info={target.info}
        label={displayTitle}
      />
    </PageShell>
  );
}
