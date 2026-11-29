/**
 * 单条搜索结果卡片：角落品牌光晕 + MediaCover + 直播状态 + 作者直达主页。
 * 主操作按钮与作者直达按钮并列，避免 button 嵌套。
 */

import { useState, type ReactElement } from "react";
import {
  Button,
  formatCompactCount,
  LiveStatusBadge,
  MediaCover,
} from "@demo/ui";
import { Check, Plus, Users } from "lucide-react";
import { PlatformIcon, platformColor } from "platform-icons";
import {
  matchSubscribed,
  openExternal,
  openProfile,
  play,
  subscribeItem,
  unsubscribe,
  type Item,
  type SubscribedEntity,
} from "./api";
import { platformName } from "./platforms";

interface ResultItemProps {
  item: Item;
  namespace: string;
  label?: string;
  subscriptions: SubscribedEntity[];
}

export function ResultItem({
  item,
  namespace,
  label,
  subscriptions,
}: ResultItemProps): ReactElement {
  const [actionError, setActionError] = useState<string | null>(null);
  const [subBusy, setSubBusy] = useState(false);
  const matchedSub = matchSubscribed(subscriptions, namespace, item);
  const canPlay = item.url !== undefined && item.url !== "";
  const isLive = item.liveStatus === "live" || item.liveStatus === "offline";
  const isApple = namespace === "apple";
  const isEntity = !isApple;
  const externalURL = entityPageURL(item);
  const clickable = isLive || isEntity || canPlay || externalURL !== null;

  const runAction = (task: () => Promise<void>): void => {
    setActionError(null);
    task().catch((e: unknown) => {
      setActionError(e instanceof Error ? e.message : String(e));
    });
  };

  const onCard = (): void => {
    if (isLive || isEntity) runAction(() => openProfile(item, namespace));
    else if (isApple && externalURL !== null) runAction(() => openExternal(externalURL));
    else if (canPlay) runAction(() => play(item, namespace));
  };

  const toggleSubscribe = async (): Promise<void> => {
    setSubBusy(true);
    setActionError(null);
    try {
      if (matchedSub !== undefined) {
        await unsubscribe(matchedSub.key);
      } else {
        await subscribeItem(namespace, item);
      }
    } catch (e: unknown) {
      setActionError(e instanceof Error ? e.message : String(e));
    } finally {
      setSubBusy(false);
    }
  };

  const color = platformColor(namespace);
  const name = platformName(namespace, label);
  const authorName = item.author?.name ?? "";
  const image =
    item.thumbnail !== undefined && item.thumbnail !== ""
      ? item.thumbnail
      : item.author?.avatar;

  return (
    <article
      className={
        "group relative flex w-full flex-col gap-3 overflow-hidden rounded-2xl border border-border/80 bg-card/90 p-3.5 shadow-xs transition-all" +
        (clickable ? " hover:border-border hover:shadow-md" : "")
      }
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-12 -right-12 size-32 rounded-full opacity-15 blur-2xl transition-opacity duration-300 group-hover:opacity-35"
        style={{
          background: `radial-gradient(circle, ${color}, transparent 70%)`,
        }}
      />

      <button
        type="button"
        onClick={onCard}
        disabled={!clickable}
        className="relative flex w-full gap-3.5 rounded-xl text-left focus-visible:outline-2 focus-visible:outline-primary disabled:cursor-default"
      >
        <MediaCover
          src={image}
          fallbackText={name}
          accentColor={color}
          liveStatus={item.liveStatus}
          className="w-36 shrink-0 sm:w-40"
        />
        <div className="flex min-w-0 flex-1 flex-col gap-1.5">
          <div className="flex items-start gap-2">
            <span className="line-clamp-2 min-w-0 flex-1 text-sm font-semibold leading-snug">
              {item.title}
            </span>
            {item.liveStatus === "offline" && (
              <LiveStatusBadge status="offline" />
            )}
          </div>
          {item.summary !== undefined && item.summary !== "" && (
            <p className="line-clamp-2 text-xs leading-relaxed text-muted-foreground">
              {item.summary}
            </p>
          )}
        </div>
      </button>

      <div className="relative flex flex-wrap items-center gap-x-2 gap-y-1 border-t border-border/50 pt-2.5 text-xs text-muted-foreground">
        {authorName !== "" && !isApple && (
          <button
            type="button"
            className="max-w-36 truncate font-medium text-foreground/85 underline decoration-dotted underline-offset-2 transition-colors hover:text-primary"
            onClick={() => runAction(() => openProfile(item, namespace))}
          >
            {authorName}
          </button>
        )}
        {item.online !== undefined && (
          <span className="inline-flex items-center gap-1 tabular-nums">
            <Users className="size-3" />
            {formatCompactCount(item.online)}
          </span>
        )}
        {item.roomId !== undefined && item.roomId !== "" && (
          <span className="truncate tabular-nums">房号 {item.roomId}</span>
        )}
        <span className="ml-auto inline-flex shrink-0 items-center gap-1.5">
          <PlatformIcon namespace={namespace} />
          <span>{name}</span>
        </span>
        <Button
          type="button"
          size="sm"
          variant={matchedSub ? "secondary" : "outline"}
          className="h-6 gap-1 rounded-full px-2.5 text-[11px]"
          disabled={subBusy}
          aria-pressed={matchedSub !== undefined}
          onClick={() => void toggleSubscribe()}
        >
          {matchedSub ? <Check className="size-3" /> : <Plus className="size-3" />}
          {matchedSub ? "已订阅" : "订阅"}
        </Button>
      </div>

      {actionError !== null && (
        <p className="relative line-clamp-1 text-xs text-destructive">{actionError}</p>
      )}
    </article>
  );
}

function entityPageURL(item: Item): string | null {
  if (item.url === undefined || item.url === "") return null;
  return item.url.startsWith("https://podcasts.apple.com/") ? item.url : null;
}
