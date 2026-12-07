/** 正在直播的实体直播间分区：凸显 Live Cover、实时人气、进入直播间与主页直达。 */

import type { ReactElement } from "react";
import {
  Badge,
  Button,
  EmptyState,
  formatCompactCount,
  MediaCover,
  SectionHeader,
  StudioCard,
  UserAvatar,
} from "@demo/ui";
import { Play, Radio, Trash2, UserRound, Users } from "lucide-react";
import { PlatformIcon, platformCssColor } from "platform-icons";
import {
  displayPlatform,
  supportsProfile,
  type SubscribedEntity,
} from "./api";

interface LiveRoomsSectionProps {
  liveEntities: SubscribedEntity[];
  totalSubscribed: number;
  refreshing: boolean;
  onPlay: (entity: SubscribedEntity) => void;
  onOpenProfile: (entity: SubscribedEntity) => void;
  onUnsubscribe: (entity: SubscribedEntity) => void;
  onRefresh: () => void;
  onSwitchToEntities: () => void;
}

export function LiveRoomsSection({
  liveEntities,
  totalSubscribed,
  refreshing,
  onPlay,
  onOpenProfile,
  onUnsubscribe,
  onRefresh,
  onSwitchToEntities,
}: LiveRoomsSectionProps): ReactElement {
  return (
    <section aria-label="正在直播的实体直播间" className="space-y-4">
      <SectionHeader
        eyebrow="On Air Now"
        icon={<Radio className="size-4 text-red-500" aria-hidden="true" />}
        title="直播间"
        count={liveEntities.length}
        description={
          liveEntities.length > 0
            ? "按实时人气排序，点击封面或按钮直达播放"
            : totalSubscribed > 0
              ? "当前筛选范围内暂无主播开播"
              : undefined
        }
      />

      {liveEntities.length === 0 ? (
        <EmptyState
          variant="compact"
          icon={<Radio className="size-4" aria-hidden="true" />}
          title="暂时没有正在直播的订阅主播"
          description="可刷新检测最新开播状态，或前往「订阅实体列表」查看全部关注对象。"
          action={
            <div className="flex flex-wrap items-center justify-center gap-2">
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={refreshing}
                onClick={onRefresh}
                className="h-8 rounded-xl text-xs"
              >
                刷新状态
              </Button>
              <Button
                type="button"
                size="sm"
                variant="secondary"
                onClick={onSwitchToEntities}
                className="h-8 rounded-xl text-xs"
              >
                查看订阅实体列表
              </Button>
            </div>
          }
        />
      ) : (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {liveEntities.map((entity) => (
            <LiveRoomCard
              key={entity.key}
              entity={entity}
              onPlay={onPlay}
              onOpenProfile={onOpenProfile}
              onUnsubscribe={onUnsubscribe}
            />
          ))}
        </div>
      )}
    </section>
  );
}

function LiveRoomCard({
  entity,
  onPlay,
  onOpenProfile,
  onUnsubscribe,
}: {
  entity: SubscribedEntity;
  onPlay: (entity: SubscribedEntity) => void;
  onOpenProfile: (entity: SubscribedEntity) => void;
  onUnsubscribe: (entity: SubscribedEntity) => void;
}): ReactElement {
  const accent = platformCssColor(entity.platform);
  const label = displayPlatform(entity.platform);
  const canPlay = Boolean(entity.url);
  const cover = entity.liveCover || entity.avatar;

  return (
    <StudioCard
      glow
      glowSize="lg"
      accentColor={accent}
      tone="live"
      className="flex flex-col gap-3 p-3.5 hover:border-red-500/50 hover:shadow-md"
    >
      <button
        type="button"
        disabled={!canPlay}
        onClick={() => onPlay(entity)}
        className="relative block w-full rounded-xl text-left focus-visible:outline-2 focus-visible:outline-primary disabled:cursor-default"
      >
        <MediaCover
          src={cover}
          alt={entity.liveTitle || entity.name}
          fallbackText={entity.name || label}
          accentColor={accent}
          liveStatus="live"
          showPlayOverlay={canPlay}
          topRight={
            <span className="inline-flex items-center gap-1 rounded-full bg-black/70 px-2 py-0.5 text-[10px] font-medium text-white backdrop-blur-xs">
              <PlatformIcon namespace={entity.platform} />
              {label}
            </span>
          }
          className="w-full"
        />
      </button>

      <div className="relative flex min-w-0 flex-1 flex-col gap-2">
        <div className="flex items-start gap-2.5">
          <UserAvatar
            src={entity.avatar}
            name={entity.name}
            fallbackText="?"
            accentColor={accent}
            size="md"
            ringTone="live"
          />
          <div className="min-w-0 flex-1">
            <h3 className="line-clamp-2 text-sm font-semibold leading-snug">
              {entity.liveTitle || entity.name}
            </h3>
            <div className="mt-1 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs text-muted-foreground">
              <span className="truncate font-medium text-foreground/90">{entity.name}</span>
              {entity.liveOnline !== undefined && entity.liveOnline > 0 && (
                <span className="inline-flex items-center gap-1 tabular-nums">
                  <Users className="size-3" />
                  {formatCompactCount(entity.liveOnline)}
                </span>
              )}
              {entity.isRecord && (
                <Badge variant="outline" className="h-4 px-1.5 text-[10px]">
                  轮播
                </Badge>
              )}
            </div>
          </div>
        </div>

        <div className="mt-auto flex items-center gap-1.5 border-t border-border/50 pt-2.5">
          <Button
            type="button"
            size="sm"
            className="h-7 flex-1 gap-1.5 rounded-xl text-xs"
            disabled={!canPlay}
            onClick={() => onPlay(entity)}
          >
            <Play className="size-3 fill-current" />
            进入直播间
          </Button>
          {(supportsProfile(entity.platform) || entity.url) && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="h-7 gap-1 rounded-xl px-2.5 text-xs"
              onClick={() => onOpenProfile(entity)}
            >
              <UserRound className="size-3" />
              {supportsProfile(entity.platform) ? "主页" : "外链"}
            </Button>
          )}
          <Button
            type="button"
            size="icon"
            variant="ghost"
            className="size-7 shrink-0 rounded-xl text-muted-foreground hover:text-destructive"
            aria-label={`取消订阅 ${entity.name}`}
            onClick={() => onUnsubscribe(entity)}
          >
            <Trash2 className="size-3.5" />
          </Button>
        </div>
      </div>
    </StudioCard>
  );
}
