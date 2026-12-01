/** 全部订阅实体状态网格：清晰呈现每条实体的在线状态、标识、最近检查时间与快捷操作。 */

import { useState, type ReactElement } from "react";
import {
  Badge,
  Button,
  formatCompactCount,
  LiveStatusBadge,
  SectionHeader,
} from "@demo/ui";
import { Play, RefreshCw, Trash2, UserRound, Users } from "lucide-react";
import { PlatformIcon } from "platform-icons";
import {
  displayPlatform,
  formatTime,
  resolveAccent,
  supportsProfile,
  type SubscribedEntity,
} from "./api";

export type EntityStatusFilter = "all" | "live" | "offline" | "other";

export interface EntityStatusCounts {
  all: number;
  live: number;
  offline: number;
  other: number;
}

interface EntityGridProps {
  entities: SubscribedEntity[];
  statusFilter: EntityStatusFilter;
  counts: EntityStatusCounts;
  isDark: boolean;
  refreshingKey: string | null;
  onStatusFilterChange: (next: EntityStatusFilter) => void;
  onPlay: (entity: SubscribedEntity) => void;
  onOpenProfile: (entity: SubscribedEntity) => void;
  onRefreshOne: (entity: SubscribedEntity) => void;
  onUnsubscribe: (entity: SubscribedEntity) => void;
}

const STATUS_PILLS: { id: EntityStatusFilter; label: string }[] = [
  { id: "all", label: "全部" },
  { id: "live", label: "正在直播" },
  { id: "offline", label: "未开播" },
  { id: "other", label: "仅关注" },
];

export function EntityGrid({
  entities,
  statusFilter,
  counts,
  isDark,
  refreshingKey,
  onStatusFilterChange,
  onPlay,
  onOpenProfile,
  onRefreshOne,
  onUnsubscribe,
}: EntityGridProps): ReactElement {
  return (
    <section aria-label="订阅实体列表" className="space-y-4">
      <SectionHeader
        eyebrow="All Subscriptions"
        title="订阅实体列表"
        count={entities.length}
        description="支持单条检测状态、查看主页或移除订阅"
        action={
          <fieldset aria-label="按开播状态筛选" className="m-0 flex flex-wrap items-center gap-1.5 border-0 p-0">
            {STATUS_PILLS.map((pill) => {
              const active = statusFilter === pill.id;
              return (
                <button
                  key={pill.id}
                  type="button"
                  aria-pressed={active}
                  onClick={() => onStatusFilterChange(pill.id)}
                  className={
                    "inline-flex items-center gap-1 rounded-full border px-2.5 py-1 text-xs transition-colors focus-visible:outline-2 focus-visible:outline-primary " +
                    (active
                      ? "border-primary/50 bg-primary/12 font-semibold text-foreground"
                      : "border-border/80 bg-card/80 text-muted-foreground hover:text-foreground")
                  }
                >
                  <span>{pill.label}</span>
                  <span className="text-[11px] opacity-75 tabular-nums">{counts[pill.id]}</span>
                </button>
              );
            })}
          </fieldset>
        }
      />

      {entities.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-border/80 bg-card/40 px-5 py-8 text-center text-xs text-muted-foreground">
          当前筛选条件下没有匹配的订阅实体
        </div>
      ) : (
        <div className="grid gap-3.5 md:grid-cols-2 xl:grid-cols-3">
          {entities.map((entity) => (
            <EntityStatusCard
              key={entity.key}
              entity={entity}
              isDark={isDark}
              busy={refreshingKey === entity.key}
              onPlay={onPlay}
              onOpenProfile={onOpenProfile}
              onRefreshOne={onRefreshOne}
              onUnsubscribe={onUnsubscribe}
            />
          ))}
        </div>
      )}
    </section>
  );
}

function EntityStatusCard({
  entity,
  isDark,
  busy,
  onPlay,
  onOpenProfile,
  onRefreshOne,
  onUnsubscribe,
}: {
  entity: SubscribedEntity;
  isDark: boolean;
  busy: boolean;
  onPlay: (entity: SubscribedEntity) => void;
  onOpenProfile: (entity: SubscribedEntity) => void;
  onRefreshOne: (entity: SubscribedEntity) => void;
  onUnsubscribe: (entity: SubscribedEntity) => void;
}): ReactElement {
  const [avatarFailed, setAvatarFailed] = useState(false);
  const accent = resolveAccent(entity.platform, isDark);
  const label = displayPlatform(entity.platform);
  const isLive = entity.liveStatus === "live";
  const idLabel = entity.roomId
    ? `房号 ${entity.roomId}`
    : entity.uid
      ? `ID ${entity.uid}`
      : null;

  return (
    <article
      className={
        "group relative flex flex-col gap-3 overflow-hidden rounded-2xl border bg-card/90 p-4 shadow-xs transition-all hover:shadow-md " +
        (isLive ? "border-red-500/35" : "border-border/80 hover:border-border")
      }
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-12 -right-12 size-32 rounded-full opacity-15 blur-2xl transition-opacity duration-300 group-hover:opacity-30"
        style={{
          background: `radial-gradient(circle, ${accent}, transparent 70%)`,
        }}
      />

      <div className="relative flex items-start gap-3">
        <div
          className={
            "flex size-11 shrink-0 items-center justify-center overflow-hidden rounded-full text-sm font-bold text-white " +
            (isLive ? "ring-2 ring-red-500/70" : "ring-1 ring-border")
          }
          style={{ backgroundColor: accent }}
        >
          {entity.avatar && !avatarFailed ? (
            <img
              src={entity.avatar}
              alt={entity.name}
              referrerPolicy="no-referrer"
              className="size-full object-cover"
              onError={() => setAvatarFailed(true)}
            />
          ) : (
            (entity.name || label).slice(0, 1)
          )}
        </div>

        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="truncate text-sm font-semibold">{entity.name}</h3>
            <StatusBadge entity={entity} />
          </div>

          <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs text-muted-foreground">
            <span className="inline-flex items-center gap-1 font-medium text-foreground/85">
              <PlatformIcon namespace={entity.platform} />
              {label}
            </span>
            {idLabel !== null && (
              <span className="truncate tabular-nums">{idLabel}</span>
            )}
            {isLive && entity.liveOnline !== undefined && entity.liveOnline > 0 && (
              <span className="inline-flex items-center gap-1 text-red-500 tabular-nums dark:text-red-400">
                <Users className="size-3" />
                {formatCompactCount(entity.liveOnline)}
              </span>
            )}
          </div>
        </div>
      </div>

      {(entity.liveTitle || entity.summary) && (
        <p className="relative line-clamp-1 text-xs text-muted-foreground">
          {entity.liveTitle || entity.summary}
        </p>
      )}

      {entity.lastError && (
        <p className="relative line-clamp-1 text-[11px] text-destructive">
          上次同步失败：{entity.lastError}
        </p>
      )}

      <div className="relative mt-auto flex flex-wrap items-center justify-between gap-2 border-t border-border/50 pt-2.5">
        <span className="text-[11px] text-muted-foreground tabular-nums">
          检查于 {formatTime(entity.checkedAt)}
        </span>
        <div className="flex items-center gap-1.5">
          {isLive && entity.url && (
            <Button
              type="button"
              size="sm"
              variant="secondary"
              className="h-7 gap-1 rounded-xl px-2.5 text-xs"
              onClick={() => onPlay(entity)}
            >
              <Play className="size-3 fill-current" />
              看直播
            </Button>
          )}
          {(supportsProfile(entity.platform) || entity.url) && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="h-7 gap-1 rounded-xl px-2.5 text-xs"
              onClick={() => onOpenProfile(entity)}
            >
              <UserRound className="size-3" />
              {supportsProfile(entity.platform) ? "主页" : "打开"}
            </Button>
          )}
          <Button
            type="button"
            size="icon"
            variant="ghost"
            className="size-7 rounded-xl text-muted-foreground"
            aria-label={`刷新 ${entity.name} 的状态`}
            disabled={busy}
            onClick={() => onRefreshOne(entity)}
          >
            <RefreshCw className={`size-3.5${busy ? " animate-spin" : ""}`} />
          </Button>
          <Button
            type="button"
            size="icon"
            variant="ghost"
            className="size-7 rounded-xl text-muted-foreground hover:text-destructive"
            aria-label={`取消订阅 ${entity.name}`}
            onClick={() => onUnsubscribe(entity)}
          >
            <Trash2 className="size-3.5" />
          </Button>
        </div>
      </div>
    </article>
  );
}

function StatusBadge({ entity }: { entity: SubscribedEntity }): ReactElement {
  if (entity.liveStatus === "live" || entity.liveStatus === "offline") {
    return <LiveStatusBadge status={entity.liveStatus} />;
  }
  if (entity.liveStatus === "unsupported") {
    return (
      <Badge variant="outline" className="text-muted-foreground">
        仅关注
      </Badge>
    );
  }
  return (
    <Badge variant="outline" className="text-muted-foreground">
      待检测
    </Badge>
  );
}
