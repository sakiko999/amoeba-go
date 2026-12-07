/** 一个平台的结果分组：磨砂平台图标徽章 + 计数/耗时胶囊 + 双列卡片网格。 */

import type { ReactElement } from "react";
import { BrandIconBox, EmptyState, ErrorBanner, SectionHeader } from "@demo/ui";
import { PlatformIcon, platformCssColor } from "platform-icons";
import type { PlatformGroup, SubscribedEntity } from "./api";
import { platformName } from "./platforms";
import { ResultItem } from "./ResultItem";

const ERROR_HINTS: Record<string, string> = {
  timeout: "超时",
  canceled: "已取消",
  platform: "平台错误",
  internal: "内部错误",
};

export function ResultGroup({
  group,
  subscriptions,
}: {
  group: PlatformGroup;
  subscriptions: SubscribedEntity[];
}): ReactElement {
  const name = platformName(group.namespace, group.label);
  const color = platformCssColor(group.namespace);

  return (
    <section
      data-testid={`group-${group.namespace}`}
      className="space-y-3"
      aria-label={name}
    >
      <SectionHeader
        icon={
          <BrandIconBox size="sm" accentColor={color}>
            <PlatformIcon namespace={group.namespace} />
          </BrandIconBox>
        }
        title={name}
        count={group.error === undefined ? `${group.items.length} 条` : undefined}
        meta={
          <span className="rounded-full border border-border/70 bg-card/70 px-2.5 py-0.5 text-[11px] tabular-nums">
            {group.elapsedMs}ms
          </span>
        }
      />

      {group.error !== undefined && (
        <div data-testid="group-error">
          <ErrorBanner
            title={ERROR_HINTS[group.error.code] ?? group.error.code}
            message={group.error.message}
          />
        </div>
      )}

      {group.error === undefined && group.items.length === 0 && (
        <EmptyState variant="compact" title="该平台无匹配结果" />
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
