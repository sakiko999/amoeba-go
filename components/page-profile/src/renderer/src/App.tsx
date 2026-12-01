/**
 * 个人主页：Broadcast Studio 创作者主页视图。
 * 数据面：Profile.Target 给进入现场快照（资料 + 直播间），Profile.Videos 按
 * 平台映射到 <ns>.fetch 渠道分页取视频/回看；播放统一经 Player.Play。
 */

import { useCallback, useEffect, useState, type ReactElement } from "react";
import {
  Badge,
  Button,
  EmptyState,
  ErrorBanner,
  formatCompactCount,
  LiveStatusBadge,
  MediaCover,
  PageShell,
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@demo/ui";
import { Check, Play, Plus, Radio, Search, UserRound, Users } from "lucide-react";
import { PlatformIcon } from "platform-icons";
import {
  listSubscriptions,
  matchSubscription,
  onOpen,
  onSubscriptionsChanged,
  openSearch,
  play,
  subscribeTarget,
  target,
  unsubscribe,
  type ProfileSectionKind,
  type ProfileTarget,
  type SubscribedEntity,
} from "./host";
import { platformColor, platformName } from "./platforms";
import { SocialSection } from "./SocialSection";
import { VideoSection } from "./VideoSection";

function resolveSections(t: ProfileTarget): ProfileSectionKind[] {
  if (t.sections !== undefined && t.sections.length > 0) return t.sections;
  switch (t.platform) {
    case "bili":
    case "douyin":
      return ["live", "video", "social"];
    case "douyu":
    case "twitch":
    case "youtube":
      return ["live", "video"];
    case "huya":
      return ["live"];
    case "weibo":
    case "xhs":
      return ["social"];
    default:
      return ["live", "video"];
  }
}

export function App(): ReactElement {
  const [current, setCurrent] = useState<ProfileTarget | null>(null);

  useEffect(() => {
    let alive = true;
    void target()
      .then((t) => {
        if (alive && t) setCurrent(t);
      })
      .catch((err: unknown) => console.warn("profile: 取主页目标失败", err));
    onOpen((t) => setCurrent(t));
    return () => {
      alive = false;
    };
  }, []);

  if (current === null) {
    return (
      <PageShell innerClassName="justify-center min-h-dvh py-12">
        <EmptyState
          icon={<UserRound />}
          title="从搜索结果进入个人主页"
          description="在「聚合搜索」或直播列表中点击主播卡片或作者名，即可查看该创作者的资料、实时直播间与往期回看。"
          className="border-border/80 bg-card/80 shadow-xs backdrop-blur-sm"
          action={
            <Button size="sm" onClick={() => void openSearch()}>
              <Search className="size-3.5" />
              打开聚合搜索
            </Button>
          }
        />
      </PageShell>
    );
  }

  return (
    <ProfileView
      key={`${current.instanceId}:${current.platform}:${current.roomId}:${current.uid}`}
      target={current}
    />
  );
}

function ProfileView({ target }: { target: ProfileTarget }): ReactElement {
  const [actionError, setActionError] = useState<string | null>(null);
  const [subscriptions, setSubscriptions] = useState<SubscribedEntity[]>([]);
  const [subBusy, setSubBusy] = useState(false);

  useEffect(() => {
    let alive = true;
    void listSubscriptions()
      .then((list) => {
        if (alive) setSubscriptions(list);
      })
      .catch(() => {});
    const off = onSubscriptionsChanged((list) => {
      if (alive) setSubscriptions(list);
    });
    return () => {
      alive = false;
      off();
    };
  }, []);

  const matchedSub = matchSubscription(subscriptions, target);

  const toggleSubscribe = async (): Promise<void> => {
    setSubBusy(true);
    setActionError(null);
    try {
      if (matchedSub !== undefined) {
        await unsubscribe(matchedSub.key);
      } else {
        await subscribeTarget(target);
      }
    } catch (e: unknown) {
      setActionError(e instanceof Error ? e.message : String(e));
    } finally {
      setSubBusy(false);
    }
  };

  const onPlay = useCallback(
    (url: string | undefined, title: string, kind: "live" | "video") => {
      if (url === undefined || url === "") return;
      setActionError(null);
      play({ namespace: target.platform, url, title, kind }).catch((e: unknown) => {
        setActionError(e instanceof Error ? e.message : String(e));
      });
    },
    [target.platform],
  );

  const name = platformName(target.platform);
  const color = platformColor(target.platform);
  const sections = resolveSections(target);
  const supportsLive = sections.includes("live");
  const supportsVideo = sections.includes("video");
  const supportsSocial = sections.includes("social");
  const hasLiveCard =
    supportsLive &&
    ((target.roomId !== undefined && target.roomId !== "") ||
      target.liveStatus === "live" ||
      target.liveStatus === "offline");

  return (
    <PageShell accentColor={color} innerClassName="gap-7 pb-10">
      <ProfileHero
        target={target}
        platformLabel={name}
        accentColor={color}
        subscribed={matchedSub !== undefined}
        subBusy={subBusy}
        onToggleSubscribe={() => void toggleSubscribe()}
      />
      {hasLiveCard && (
        <LiveRoomCard target={target} platformLabel={name} accentColor={color} onPlay={onPlay} />
      )}
      {actionError !== null && (
        <ErrorBanner title="播放启动失败" message={actionError} />
      )}
      {supportsVideo && supportsSocial ? (
        <Tabs defaultValue="video" activationMode="manual" className="gap-5">
          <TabsList variant="line" className="flex-nowrap border-b border-border/70 pb-1">
            <TabsTrigger
              value="video"
              className="flex-none px-3 py-1.5 after:border-b-2 after:border-current after:bg-transparent"
            >
              个人投稿
            </TabsTrigger>
            <TabsTrigger
              value="social"
              className="flex-none px-3 py-1.5 after:border-b-2 after:border-current after:bg-transparent"
            >
              动态
            </TabsTrigger>
          </TabsList>
          <TabsContent value="video">
            <VideoSection
              platform={target.platform}
              platformName={name}
              accentColor={color}
              onPlay={onPlay}
            />
          </TabsContent>
          <TabsContent value="social">
            <SocialSection platform={target.platform} accentColor={color} />
          </TabsContent>
        </Tabs>
      ) : (
        <>
          {supportsVideo && (
            <VideoSection
              platform={target.platform}
              platformName={name}
              accentColor={color}
              onPlay={onPlay}
            />
          )}
          {supportsSocial && (
            <SocialSection platform={target.platform} accentColor={color} />
          )}
        </>
      )}
    </PageShell>
  );
}

function ProfileHero({
  target,
  platformLabel,
  accentColor,
  subscribed,
  subBusy,
  onToggleSubscribe,
}: {
  target: ProfileTarget;
  platformLabel: string;
  accentColor: string;
  subscribed: boolean;
  subBusy: boolean;
  onToggleSubscribe: () => void;
}): ReactElement {
  const [failedSrc, setFailedSrc] = useState<string | null>(null);

  const showAvatar =
    target.avatar !== undefined &&
    target.avatar !== "" &&
    failedSrc !== target.avatar;
  const idLabel =
    target.roomId !== undefined && target.roomId !== ""
      ? `房号 ${target.roomId}`
      : target.uid !== undefined && target.uid !== ""
        ? `ID ${target.uid}`
        : null;

  return (
    <header className="relative overflow-hidden rounded-2xl border border-border/80 bg-card/90 p-5 shadow-xs backdrop-blur-xs sm:p-6">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-20 -right-16 size-64 rounded-full opacity-25 blur-3xl"
        style={{
          background: `radial-gradient(circle, ${accentColor}, transparent 70%)`,
        }}
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 opacity-75"
        style={{
          background: `linear-gradient(135deg, color-mix(in oklab, ${accentColor} 14%, transparent), transparent 60%)`,
        }}
      />

      <div className="relative flex flex-wrap items-center gap-4 sm:gap-5">
        <div
          className="flex size-20 shrink-0 items-center justify-center overflow-hidden rounded-full text-2xl font-bold text-white/95 ring-2 ring-background shadow-md"
          style={{ backgroundColor: accentColor }}
        >
          {showAvatar ? (
            <img
              src={target.avatar}
              alt={target.name}
              referrerPolicy="no-referrer"
              className="size-full object-cover"
              onError={() => setFailedSrc(target.avatar ?? null)}
            />
          ) : (
            target.name.slice(0, 1)
          )}
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-2">
          <p className="text-[11px] font-semibold tracking-wider text-primary uppercase">
            Creator Profile
          </p>
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="truncate text-2xl font-bold tracking-tight">
              {target.name}
            </h1>
            <LiveStatusBadge status={target.liveStatus} />
          </div>
          <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
            <span
              className="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium text-foreground"
              style={{
                backgroundColor: `color-mix(in oklab, ${accentColor} 12%, transparent)`,
                borderColor: `color-mix(in oklab, ${accentColor} 30%, transparent)`,
              }}
            >
              <PlatformIcon namespace={target.platform} />
              {platformLabel}
            </span>
            {idLabel !== null && (
              <Badge variant="outline" className="font-normal text-muted-foreground tabular-nums">
                {idLabel}
              </Badge>
            )}
          </div>
        </div>
        <Button
          type="button"
          size="sm"
          variant={subscribed ? "secondary" : "default"}
          className="h-9 shrink-0 gap-1.5 rounded-xl px-4"
          disabled={subBusy}
          aria-pressed={subscribed}
          onClick={onToggleSubscribe}
        >
          {subscribed ? <Check className="size-3.5" /> : <Plus className="size-3.5" />}
          {subscribed ? "已订阅" : "订阅"}
        </Button>
      </div>
    </header>
  );
}

function LiveRoomCard({
  target,
  platformLabel,
  accentColor,
  onPlay,
}: {
  target: ProfileTarget;
  platformLabel: string;
  accentColor: string;
  onPlay: (url: string | undefined, title: string, kind: "live" | "video") => void;
}): ReactElement | null {
  if (target.liveTitle === undefined && target.url === undefined) return null;
  const canPlay = target.url !== undefined && target.url !== "";
  const isLive = target.liveStatus === "live";

  return (
    <section
      aria-label="直播间"
      className={
        "group relative flex flex-col gap-4 overflow-hidden rounded-2xl border p-4 shadow-xs transition-all sm:flex-row sm:items-stretch sm:p-5 " +
        (isLive
          ? "border-red-500/35 bg-card/90 shadow-sm"
          : "border-border/80 bg-card/90")
      }
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-16 -right-16 size-56 rounded-full blur-3xl"
        style={{
          background: isLive
            ? "radial-gradient(circle, rgb(239 68 68 / 0.22), transparent 70%)"
            : `radial-gradient(circle, color-mix(in oklab, ${accentColor} 16%, transparent), transparent 70%)`,
        }}
      />

      <MediaCover
        src={target.liveCover}
        fallbackText={target.name || platformLabel}
        accentColor={accentColor}
        liveStatus={target.liveStatus}
        showPlayOverlay={canPlay}
        className="relative w-full shrink-0 sm:w-64"
      />
      <div className="relative flex min-w-0 flex-1 flex-col gap-2">
        <div className="flex items-center gap-2 text-xs font-medium">
          <span
            className={
              isLive
                ? "inline-flex items-center gap-1.5 text-[11px] font-semibold tracking-wider text-red-500 uppercase"
                : "inline-flex items-center gap-1.5 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase"
            }
          >
            <Radio className="size-3.5" />
            {isLive ? "On Air · 正在直播" : "Live Room · 直播间"}
          </span>
        </div>
        <p className="line-clamp-2 text-lg font-semibold leading-snug tracking-tight">
          {target.liveTitle !== undefined && target.liveTitle !== ""
            ? target.liveTitle
            : target.name}
        </p>
        {target.liveOnline !== undefined && target.liveOnline > 0 && (
          <p className="inline-flex items-center gap-1.5 text-xs text-muted-foreground tabular-nums">
            <Users className="size-3.5" />
            {formatCompactCount(target.liveOnline)} 人气
          </p>
        )}
        <div className="mt-auto pt-2">
          <Button
            size="sm"
            variant={isLive ? "default" : "outline"}
            className="h-8 gap-1.5 rounded-xl px-4"
            disabled={!canPlay}
            onClick={() => onPlay(target.url, target.liveTitle ?? target.name, "live")}
          >
            <Play className="size-3.5" />
            {isLive || target.liveStatus === "" || target.liveStatus === undefined
              ? "进入直播间"
              : "进入直播间（未开播）"}
          </Button>
        </div>
      </div>
    </section>
  );
}
