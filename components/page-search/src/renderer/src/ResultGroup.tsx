/** 一个平台的结果分组：磨砂平台图标徽章 + 计数/耗时胶囊 + 双列卡片网格。 */

import type { ReactElement } from "react";
import { Badge } from "@demo/ui";
import { AlertTriangle } from "lucide-react";
import { PlatformIcon, platformColor } from "platform-icons";
import type { GroupError, PlatformGroup, SubscribedEntity } from "./api";
import { platformName } from "./platforms";
import { ResultItem } from "./ResultItem";

const ERROR_HINTS: Record<string, string> = {
  timeout: "超时",
  canceled: "已取消",
  platform: "平台错误",
  internal: "内部错误",
};

function GroupErrorNote({ error }: { error: GroupError }): ReactElement {
  const hint = ERROR_HINTS[error.code] ?? error.code;
  return (
    <p
      data-testid="group-error"
      className="flex items-center gap-2 rounded-2xl border border-destructive/25 bg-destructive/10 px-4 py-3 text-xs text-destructive"
    >
      <AlertTriangle className="size-3.5 shrink-0" />
      <span className="font-medium">{hint}</span>
      <span className="min-w-0 flex-1 truncate opacity-85">{error.message}</span>
    </p>
  );
}

export function ResultGroup({
  group,
  subscriptions,
}: {
  group: PlatformGroup;
  subscriptions: SubscribedEntity[];
}): ReactElement {
  const name = platformName(group.namespace, group.label);
  const color = platformColor(group.namespace);

  return (
    <section
      data-testid={`group-${group.namespace}`}
      className="space-y-3"
      aria-label={name}
    >
      <header className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2.5">
          <span
            className="flex size-8 shrink-0 items-center justify-center rounded-xl border"
            style={{
              backgroundColor: `color-mix(in oklab, ${color} 14%, transparent)`,
              borderColor: `color-mix(in oklab, ${color} 30%, transparent)`,
            }}
          >
            <PlatformIcon namespace={group.namespace} />
          </span>
          <h3 className="text-base font-semibold tracking-tight">{name}</h3>
          {group.error === undefined && (
            <Badge variant="secondary" className="tabular-nums">
              {group.items.length} 条
            </Badge>
          )}
        </div>
        <span className="rounded-full border border-border/70 bg-card/70 px-2.5 py-0.5 text-[11px] text-muted-foreground tabular-nums">
          {group.elapsedMs}ms
        </span>
      </header>

      {group.error !== undefined && <GroupErrorNote error={group.error} />}

      {group.error === undefined && group.items.length === 0 && (
        <p className="rounded-2xl border border-dashed bg-card/40 px-4 py-3 text-xs text-muted-foreground">
          该平台无匹配结果
        </p>
      )}

      {group.items.length > 0 && (
        <div className="grid gap-3.5 md:grid-cols-2">
          {group.items.map((item) => (
            <ResultItem
              key={item.id}
              item={item}
              namespace={group.namespace}
              label={group.label}
              subscriptions={subscriptions}
            />
          ))}
        </div>
      )}
    </section>
  );
}
