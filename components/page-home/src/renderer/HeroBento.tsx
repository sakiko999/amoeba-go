/** 首页顶部状态栏、Spotlight 快捷启动栏与 12 列非对称 Bento 核心工作区。 */

import { useEffect, useRef, type ReactElement } from "react";
import {
  Badge,
  Button,
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
  Kbd,
} from "@demo/ui";
import {
  ArrowRight,
  ArrowUpRight,
  BellRing,
  KeyRound,
  Search,
  Settings,
  ShieldCheck,
  Sparkles,
  UserRound,
  X,
} from "lucide-react";
import { PlatformIcon } from "platform-icons";
import type { PageKind, PlatformCredential, SubscribedPreview } from "./host";
import { greetingOf } from "./host";

const SEARCH_PREVIEW_PLATFORMS = [
  "bili",
  "douyu",
  "huya",
  "douyin",
  "twitch",
  "youtube",
  "apple",
  "weibo",
  "xhs",
  "douban",
] as const;

export function HomeTopRail({
  platformCount,
  credentials,
  hasCredentialsPage,
  hasSettingsPage,
  onOpen,
}: {
  platformCount: number;
  credentials: PlatformCredential[] | null;
  hasCredentialsPage: boolean;
  hasSettingsPage: boolean;
  onOpen: (id: string) => void;
}): ReactElement {
  const loggedInList = (credentials ?? []).filter((c) => c.loggedIn);
  const totalCreds = credentials?.length ?? 0;

  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="flex flex-wrap items-center gap-2.5">
        <span className="inline-flex items-center gap-2 rounded-full border border-border/70 bg-card/80 px-3 py-1 text-xs font-medium text-foreground shadow-2xs backdrop-blur-xs">
          <span className="size-2 animate-pulse rounded-full bg-emerald-500" />
          <span>{greetingOf()}</span>
          {platformCount > 0 && (
            <span className="text-muted-foreground tabular-nums">
              · 已接入 {platformCount} 个直播平台
            </span>
          )}
        </span>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {hasCredentialsPage && (
          <button
            type="button"
            onClick={() => onOpen("credentials")}
            className="inline-flex items-center gap-2 rounded-full border border-border/70 bg-card/80 px-3 py-1 text-xs text-muted-foreground shadow-2xs backdrop-blur-xs transition-colors hover:border-primary/45 hover:text-foreground"
          >
            <ShieldCheck className="size-3.5 text-primary" />
            {credentials === null ? (
              <span>账号与密钥管理</span>
            ) : (
              <>
                <span className="tabular-nums">
                  已登录 {loggedInList.length}/{totalCreds}
                </span>
                {loggedInList.length > 0 && (
                  <span className="flex items-center gap-1 border-l border-border/70 pl-2">
                    {loggedInList.slice(0, 4).map((item) => (
                      <PlatformIcon key={item.id} namespace={item.id} />
                    ))}
                  </span>
                )}
              </>
            )}
          </button>
        )}
        {hasSettingsPage && (
          <button
            type="button"
            onClick={() => onOpen("settings")}
            className="inline-flex items-center gap-1.5 rounded-full border border-border/70 bg-card/80 px-3 py-1 text-xs text-muted-foreground shadow-2xs backdrop-blur-xs transition-colors hover:border-primary/45 hover:text-foreground"
          >
            <Settings className="size-3.5 text-primary" />
            <span>设置</span>
          </button>
        )}
      </div>
    </div>
  );
}

export function SpotlightHero({
  query,
  onQueryChange,
  hasSearch,
  firstMatchId,
  onOpen,
}: {
  query: string;
  onQueryChange: (value: string) => void;
  hasSearch: boolean;
  firstMatchId: string | null;
  onOpen: (id: string) => void;
}): ReactElement {
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    const onGlobalKey = (e: KeyboardEvent): void => {
      if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey) return;
      const target = e.target as HTMLElement | null;
      const tag = target?.tagName ?? "";
      if (tag === "INPUT" || tag === "TEXTAREA" || target?.isContentEditable) {
        return;
      }
      e.preventDefault();
      inputRef.current?.focus();
    };
    window.addEventListener("keydown", onGlobalKey);
    return () => window.removeEventListener("keydown", onGlobalKey);
  }, []);

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>): void => {
    if (e.nativeEvent.isComposing) return;
    if (e.key === "Escape") {
      onQueryChange("");
      return;
    }
    if (e.key === "Enter") {
      if (firstMatchId !== null) onOpen(firstMatchId);
      else if (query.trim() === "" && hasSearch) onOpen("search");
    }
  };

  return (
    <section className="space-y-4">
      <div className="space-y-1.5">
        <h1 className="text-2xl font-bold tracking-tight sm:text-3xl">
          全网直播与创作者中心
        </h1>
        <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">
          在一个原生多标签工作台里直达跨平台聚合搜索、主播主页、热门直播间与账号登录态。
        </p>
      </div>

      <div className="flex flex-wrap items-center gap-2.5 rounded-2xl border border-border/80 bg-card/75 p-2 shadow-sm backdrop-blur-sm">
        <InputGroup className="h-10 min-w-56 flex-1 rounded-xl border-transparent bg-transparent shadow-none focus-within:border-transparent">
          <InputGroupAddon align="inline-start">
            <Search className="size-4 text-primary" />
          </InputGroupAddon>
          <InputGroupInput
            ref={inputRef}
            value={query}
            onChange={(e) => onQueryChange(e.target.value)}
            onKeyDown={handleKeyDown}
            placeholder="快速跳转：输入平台名、热门、分区或工具（按 / 聚焦）"
          />
          <InputGroupAddon align="inline-end" className="gap-1.5">
            {query !== "" && (
              <InputGroupButton
                size="icon-xs"
                aria-label="清空跳转词"
                onClick={() => onQueryChange("")}
              >
                <X className="size-3.5" />
              </InputGroupButton>
            )}
            <Kbd className="hidden sm:inline-flex">/</Kbd>
          </InputGroupAddon>
        </InputGroup>

        {hasSearch && (
          <Button
            size="sm"
            className="h-9 rounded-xl px-4 shadow-xs"
            onClick={() => onOpen("search")}
          >
            <Sparkles className="size-3.5" />
            打开聚合搜索
          </Button>
        )}
      </div>
    </section>
  );
}

export function FeatureBento({
  tools,
  credentials,
  subscriptions,
  onOpen,
}: {
  tools: PageKind[];
  credentials: PlatformCredential[] | null;
  subscriptions: SubscribedPreview[] | null;
  onOpen: (id: string) => void;
}): ReactElement | null {
  const searchKind = tools.find((t) => t.id === "search");
  const subKind = tools.find((t) => t.id === "subscriptions");
  const credKind = tools.find((t) => t.id === "credentials");
  const profileKind = tools.find((t) => t.id === "profile");
  const others = tools.filter(
    (t) =>
      t.id !== "search" &&
      t.id !== "subscriptions" &&
      t.id !== "credentials" &&
      t.id !== "profile",
  );
  const row1Both = searchKind !== undefined && subKind !== undefined;
  const row2Both = credKind !== undefined && profileKind !== undefined;

  if (tools.length === 0) return null;

  return (
    <section aria-label="核心工作区" className="space-y-4">
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-12">
        {searchKind !== undefined && (
          <SearchBentoCard
            kind={searchKind}
            className={row1Both ? "lg:col-span-7" : "sm:col-span-2 lg:col-span-12"}
            onOpen={() => onOpen(searchKind.id)}
          />
        )}
        {subKind !== undefined && (
          <SubscriptionsBentoCard
            kind={subKind}
            subscriptions={subscriptions}
            className={row1Both ? "lg:col-span-5" : "sm:col-span-2 lg:col-span-12"}
            onOpen={() => onOpen(subKind.id)}
          />
        )}
        {credKind !== undefined && (
          <CredentialsBentoCard
            kind={credKind}
            credentials={credentials}
            className={row2Both ? "lg:col-span-7" : "sm:col-span-2 lg:col-span-12"}
            onOpen={() => onOpen(credKind.id)}
          />
        )}
        {profileKind !== undefined && (
          <ProfileBentoCard
            kind={profileKind}
            className={row2Both ? "lg:col-span-5" : "sm:col-span-2 lg:col-span-12"}
            onOpen={() => onOpen(profileKind.id)}
          />
        )}
      </div>

      {others.length > 0 && (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {others.map((kind) => (
            <article
              key={kind.id}
              className="group relative flex items-center justify-between gap-3 rounded-2xl border bg-card/85 p-4 shadow-xs transition-all hover:border-primary/45 hover:shadow-sm"
            >
              <div className="min-w-0">
                <h3 className="truncate text-sm font-semibold">
                  <button
                    type="button"
                    onClick={() => onOpen(kind.id)}
                    className="text-left after:absolute after:inset-0 focus-visible:outline-none"
                  >
                    {kind.title}
                  </button>
                </h3>
              </div>
              <ArrowUpRight className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-foreground" />
            </article>
          ))}
        </div>
      )}
    </section>
  );
}

function SearchBentoCard({
  kind,
  className = "",
  onOpen,
}: {
  kind: PageKind;
  className?: string;
  onOpen: () => void;
}): ReactElement {
  return (
    <article
      className={
        "group relative flex flex-col justify-between gap-4 overflow-clip rounded-2xl border bg-card p-5 shadow-xs transition-all hover:border-primary/50 hover:shadow-md focus-within:border-primary focus-within:ring-2 focus-within:ring-ring/40 " +
        className
      }
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-20 -right-20 size-64 rounded-full opacity-25 blur-2xl transition-opacity duration-300 group-hover:opacity-45"
        style={{
          background: `radial-gradient(circle, ${kind.color}, transparent 70%)`,
        }}
      />

      <div className="relative space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <Badge variant="secondary" className="gap-1.5 font-normal">
            <Search className="size-3 text-primary" />
            多平台并发检索
          </Badge>
          <span className="inline-flex size-8 items-center justify-center rounded-full border border-border/70 bg-background/70 text-muted-foreground transition-all group-hover:translate-x-0.5 group-hover:border-primary/40 group-hover:text-primary">
            <ArrowRight className="size-4" />
          </span>
        </div>

        <div className="space-y-1">
          <h2 className="text-lg font-semibold tracking-tight">
            <button
              type="button"
              onClick={onOpen}
              className="rounded-sm text-left after:absolute after:inset-0 focus-visible:outline-none"
            >
              {kind.title}
            </button>
          </h2>
          <p className="max-w-lg text-xs leading-relaxed text-muted-foreground">
            流式聚合检索全网主播、UP 主、频道与播客，实时展示开播状态与直达个人主页。
          </p>
        </div>
      </div>

      <div className="relative flex flex-wrap items-center gap-2">
        {SEARCH_PREVIEW_PLATFORMS.map((ns) => (
          <span
            key={ns}
            className="flex size-8 items-center justify-center rounded-xl border border-border/70 bg-background/80 shadow-2xs transition-transform duration-200 group-hover:-translate-y-0.5"
          >
            <PlatformIcon namespace={ns} />
          </span>
        ))}
      </div>
    </article>
  );
}

function SubscriptionsBentoCard({
  kind,
  subscriptions,
  className = "",
  onOpen,
}: {
  kind: PageKind;
  subscriptions: SubscribedPreview[] | null;
  className?: string;
  onOpen: () => void;
}): ReactElement {
  const total = subscriptions?.length ?? 0;
  const liveList = (subscriptions ?? []).filter((s) => s.liveStatus === "live");

  return (
    <article
      className={
        "group relative flex flex-col justify-between gap-3 overflow-clip rounded-2xl border bg-card p-5 shadow-xs transition-all hover:border-primary/45 hover:shadow-sm focus-within:border-primary focus-within:ring-2 focus-within:ring-ring/40 " +
        className
      }
    >
      <div className="flex items-start justify-between gap-3">
        <span
          className="flex size-9 shrink-0 items-center justify-center rounded-xl border border-border/70"
          style={{
            backgroundColor: `color-mix(in oklab, ${kind.color} 14%, transparent)`,
            color: kind.color,
          }}
        >
          <BellRing className="size-4" />
        </span>
        <ArrowUpRight className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-foreground" />
      </div>

      <div className="space-y-1">
        <div className="flex flex-wrap items-center gap-2">
          <h3 className="text-sm font-semibold">
            <button
              type="button"
              onClick={onOpen}
              className="rounded-sm text-left after:absolute after:inset-0 focus-visible:outline-none"
            >
              {kind.title}
            </button>
          </h3>
          {subscriptions !== null && (
            <Badge variant="outline" className="text-[11px] font-normal tabular-nums">
              {total} 关注
            </Badge>
          )}
          {liveList.length > 0 && (
            <Badge className="gap-1 border-red-500/20 bg-red-500/15 text-[11px] text-red-600 hover:bg-red-500/15 dark:text-red-400">
              <span className="size-1.5 animate-pulse rounded-full bg-current" />
              {liveList.length} 直播中
            </Badge>
          )}
        </div>
        <p className="text-xs leading-relaxed text-muted-foreground">
          查看全部订阅实体状态，直达正在直播的实体直播间
        </p>
      </div>

      {liveList.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
          {liveList.slice(0, 3).map((item) => (
            <span
              key={item.key}
              className="inline-flex max-w-32 items-center gap-1 rounded-full border border-red-500/25 bg-red-500/8 px-2 py-0.5 text-[11px] text-foreground"
            >
              <PlatformIcon namespace={item.platform} />
              <span className="truncate">{item.name}</span>
            </span>
          ))}
        </div>
      )}
    </article>
  );
}

function CredentialsBentoCard({
  kind,
  credentials,
  className = "",
  onOpen,
}: {
  kind: PageKind;
  credentials: PlatformCredential[] | null;
  className?: string;
  onOpen: () => void;
}): ReactElement {
  const loggedInCount = (credentials ?? []).filter((c) => c.loggedIn).length;
  return (
    <article
      className={
        "group relative flex flex-col justify-between gap-3 overflow-clip rounded-2xl border bg-card p-5 shadow-xs transition-all hover:border-primary/45 hover:shadow-sm focus-within:border-primary focus-within:ring-2 focus-within:ring-ring/40 " +
        className
      }
    >
      <div className="flex items-start justify-between gap-3">
        <span
          className="flex size-9 shrink-0 items-center justify-center rounded-xl border border-border/70"
          style={{
            backgroundColor: `color-mix(in oklab, ${kind.color} 14%, transparent)`,
            color: kind.color,
          }}
        >
          <KeyRound className="size-4" />
        </span>
        <ArrowUpRight className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-foreground" />
      </div>

      <div className="space-y-1">
        <div className="flex items-center gap-2">
          <h3 className="text-sm font-semibold">
            <button
              type="button"
              onClick={onOpen}
              className="rounded-sm text-left after:absolute after:inset-0 focus-visible:outline-none"
            >
              {kind.title}
            </button>
          </h3>
          {credentials !== null && (
            <Badge variant="outline" className="text-[11px] font-normal tabular-nums">
              {loggedInCount} 已登录
            </Badge>
          )}
        </div>
        <p className="text-xs leading-relaxed text-muted-foreground">
          扫码登录与平台 Cookie 镜像同步、API 密钥托管
        </p>
      </div>

      {credentials !== null && credentials.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
          {credentials.slice(0, 6).map((item) => (
            <span
              key={item.id}
              className="inline-flex items-center gap-1 rounded-full border border-border/70 bg-background/70 px-2 py-0.5 text-[11px] text-muted-foreground"
            >
              <span
                className={
                  item.loggedIn
                    ? "size-1.5 rounded-full bg-emerald-500"
                    : "size-1.5 rounded-full bg-muted-foreground/35"
                }
              />
              {item.label}
            </span>
          ))}
        </div>
      )}
    </article>
  );
}

function ProfileBentoCard({
  kind,
  className = "",
  onOpen,
}: {
  kind: PageKind;
  className?: string;
  onOpen: () => void;
}): ReactElement {
  return (
    <article
      className={
        "group relative flex flex-col justify-between gap-3 overflow-clip rounded-2xl border bg-card p-5 shadow-xs transition-all hover:border-primary/45 hover:shadow-sm focus-within:border-primary focus-within:ring-2 focus-within:ring-ring/40 " +
        className
      }
    >
      <div className="flex items-start justify-between gap-3">
        <span
          className="flex size-9 shrink-0 items-center justify-center rounded-xl border border-border/70"
          style={{
            backgroundColor: `color-mix(in oklab, ${kind.color} 14%, transparent)`,
            color: kind.color,
          }}
        >
          <UserRound className="size-4" />
        </span>
        <ArrowUpRight className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-foreground" />
      </div>

      <div className="space-y-1">
        <h3 className="text-sm font-semibold">
          <button
            type="button"
            onClick={onOpen}
            className="rounded-sm text-left after:absolute after:inset-0 focus-visible:outline-none"
          >
            {kind.title}
          </button>
        </h3>
        <p className="text-xs leading-relaxed text-muted-foreground">
          查看主播资料卡、实时开播房间与过往视频 / 回看列表
        </p>
      </div>
    </article>
  );
}
