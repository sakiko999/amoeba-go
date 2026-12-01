/** 子组件设置分区：平台抓取方案（严格执行无回退）与浏览器载具生命周期配置。 */

import type { ReactElement } from "react";
import { Badge, Button, Label, RadioGroup, RadioGroupItem, SectionHeader } from "@demo/ui";
import { Globe, Power } from "lucide-react";
import { PlatformIcon, platformColor } from "platform-icons";
import type { BrowserRuntimeStatus, BrowserSettings, FetchMode, PlatformOption } from "./host";

interface ComponentsSectionProps {
  platforms: PlatformOption[];
  browser: BrowserSettings;
  browserStatus: BrowserRuntimeStatus;
  busy: boolean;
  onPlatformModeChange: (platformId: string, mode: FetchMode) => void;
  onBrowserChange: (next: BrowserSettings) => void;
  onStopBrowsers: () => void;
}

interface PresetOption {
  value: number;
  label: string;
  isDefault?: boolean;
}

const INSTANCE_OPTIONS: PresetOption[] = [
  { value: 1, label: "1 个" },
  { value: 2, label: "2 个" },
  { value: 3, label: "3 个" },
  { value: 4, label: "4 个", isDefault: true },
];

const WARM_TTL_OPTIONS: PresetOption[] = [
  { value: 0, label: "立即停止" },
  { value: 60, label: "1 分钟" },
  { value: 180, label: "3 分钟", isDefault: true },
  { value: 300, label: "5 分钟" },
];

const SESSION_TTL_OPTIONS: PresetOption[] = [
  { value: 30, label: "30 秒" },
  { value: 90, label: "90 秒", isDefault: true },
  { value: 180, label: "3 分钟" },
  { value: 300, label: "5 分钟" },
];

const MAX_SESSION_OPTIONS: PresetOption[] = [
  { value: 1, label: "1 个" },
  { value: 2, label: "2 个", isDefault: true },
  { value: 3, label: "3 个" },
  { value: 4, label: "4 个" },
];

export function ComponentsSection({
  platforms,
  browser,
  browserStatus,
  busy,
  onPlatformModeChange,
  onBrowserChange,
  onStopBrowsers,
}: ComponentsSectionProps): ReactElement {
  return (
    <>
      <section className="space-y-4">
        <SectionHeader
          eyebrow="Platform Fetch Strategy"
          title="平台抓取方案"
          description="支持双方案的平台严格按所选方式执行，失败不自动回退"
        />
        <div className="grid gap-4 md:grid-cols-3">
          {platforms.map((pf) => (
            <PlatformModeCard
              key={pf.id}
              option={pf}
              busy={busy}
              onChange={(mode) => onPlatformModeChange(pf.id, mode)}
            />
          ))}
        </div>
      </section>

      <section className="space-y-4">
        <SectionHeader
          eyebrow="Browser Carrier"
          icon={<Globe className="size-4" aria-hidden="true" />}
          title="浏览器载具（service-browser）"
          count={`运行中 ${browserStatus.running} · 热备 ${browserStatus.warm}`}
          action={
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={busy || browserStatus.running === 0}
              onClick={onStopBrowsers}
              className="h-8 gap-1.5 rounded-xl text-xs"
            >
              <Power className="size-3.5" aria-hidden="true" />
              停止全部载具
            </Button>
          }
        />

        <div className="grid gap-4 md:grid-cols-2">
          <PresetRadioCard
            idPrefix="max-inst"
            legend="最大并发载具进程数"
            description="不同平台独立进程上限，超出时淘汰最久未用的热备进程。"
            value={browser.maxInstances}
            options={INSTANCE_OPTIONS}
            disabled={busy}
            onChange={(v) => onBrowserChange({ ...browser, maxInstances: v })}
          />
          <PresetRadioCard
            idPrefix="warm-ttl"
            legend="空闲进程热备时长"
            description="所有任务与会话释放后保留空壳进程的时间，超时自动退出释放内存。"
            value={browser.warmTtlSec}
            options={WARM_TTL_OPTIONS}
            disabled={busy}
            onChange={(v) => onBrowserChange({ ...browser, warmTtlSec: v })}
          />
          <PresetRadioCard
            idPrefix="session-ttl"
            legend="滚动翻页会话空闲超时"
            description="个人主页滚动翻页停顿超过该时长后自动关闭页面 Target 释放内存。"
            value={browser.sessionIdleTtlSec}
            options={SESSION_TTL_OPTIONS}
            disabled={busy}
            onChange={(v) => onBrowserChange({ ...browser, sessionIdleTtlSec: v })}
          />
          <PresetRadioCard
            idPrefix="max-sess"
            legend="同时保活翻页会话上限"
            description="最多同时保留的个人主页滚动 Target 数量，超出按 LRU 关闭最旧会话。"
            value={browser.maxSessions}
            options={MAX_SESSION_OPTIONS}
            disabled={busy}
            onChange={(v) => onBrowserChange({ ...browser, maxSessions: v })}
          />
        </div>
      </section>
    </>
  );
}

function RadioTile({
  id,
  value,
  label,
  isDefault,
}: {
  id: string;
  value: string;
  label: string;
  isDefault?: boolean;
}): ReactElement {
  return (
    <Label
      htmlFor={id}
      className="flex cursor-pointer items-center justify-between gap-2 rounded-xl border border-border/70 bg-background/60 px-3 py-2 text-xs font-medium text-muted-foreground transition-colors hover:border-border hover:bg-background/90 has-[[data-state=checked]]:border-primary/50 has-[[data-state=checked]]:bg-primary/10 has-[[data-state=checked]]:text-foreground has-[[data-disabled]]:cursor-not-allowed has-[[data-disabled]]:opacity-65"
    >
      <span className="flex min-w-0 items-center gap-2">
        <RadioGroupItem id={id} value={value} />
        <span className="truncate tabular-nums">{label}</span>
      </span>
      {isDefault === true && (
        <span className="shrink-0 text-[11px] font-normal text-muted-foreground/80">默认</span>
      )}
    </Label>
  );
}

function PlatformModeCard({
  option,
  busy,
  onChange,
}: {
  option: PlatformOption;
  busy: boolean;
  onChange: (mode: FetchMode) => void;
}): ReactElement {
  const color = platformColor(option.id);
  const switchable = option.supportedModes.length > 1;
  const descId = `pf-desc-${option.id}`;

  return (
    <article className="group relative flex h-full flex-col gap-3.5 overflow-hidden rounded-2xl border border-border/80 bg-card/90 p-5 shadow-xs transition-all hover:border-border hover:shadow-md">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-14 -right-14 size-40 rounded-full opacity-20 blur-2xl transition-opacity duration-300 group-hover:opacity-35"
        style={{
          background: `radial-gradient(circle, ${color}, transparent 70%)`,
        }}
      />

      <div className="relative flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2.5">
          <span
            className="flex size-9 shrink-0 items-center justify-center rounded-xl border"
            style={{
              backgroundColor: `color-mix(in oklab, ${color} 14%, transparent)`,
              borderColor: `color-mix(in oklab, ${color} 30%, transparent)`,
            }}
          >
            <PlatformIcon namespace={option.id} />
          </span>
          <div className="min-w-0">
            <h3 className="truncate text-sm font-semibold">{option.label}</h3>
            <p className="truncate text-[11px] text-muted-foreground">{option.scope}</p>
          </div>
        </div>
        <Badge variant="outline" className="shrink-0 text-[11px]">
          {switchable ? "双方案" : "仅载具"}
        </Badge>
      </div>

      <p id={descId} className="relative text-xs leading-relaxed text-muted-foreground">
        {option.note}
      </p>

      <fieldset className="relative mt-auto m-0 min-w-0 border-0 p-0 pt-1">
        <legend className="sr-only">{option.label}抓取方案</legend>
        <RadioGroup
          value={option.fetchMode}
          disabled={busy || !switchable}
          aria-describedby={descId}
          onValueChange={(value) => {
            if (value === "http" || value === "browser") onChange(value);
          }}
          className={switchable ? "grid-cols-2 gap-2" : "grid-cols-1"}
        >
          {option.supportedModes.map((mode) => (
            <RadioTile
              key={mode}
              id={`mode-${option.id}-${mode}`}
              value={mode}
              label={mode === "http" ? "HTTP 直连" : "浏览器载具"}
            />
          ))}
        </RadioGroup>
      </fieldset>
    </article>
  );
}

function PresetRadioCard({
  idPrefix,
  legend,
  description,
  value,
  options,
  disabled,
  onChange,
}: {
  idPrefix: string;
  legend: string;
  description: string;
  value: number;
  options: PresetOption[];
  disabled: boolean;
  onChange: (value: number) => void;
}): ReactElement {
  const descId = `${idPrefix}-desc`;
  const effectiveValue = options.some((o) => o.value === value) ? String(value) : "";

  return (
    <div className="flex flex-col rounded-2xl border border-border/80 bg-card/90 p-5 shadow-xs">
      <fieldset className="m-0 min-w-0 flex-1 border-0 p-0">
        <legend className="text-sm font-semibold text-foreground">{legend}</legend>
        <p id={descId} className="mt-1 text-xs leading-relaxed text-muted-foreground">
          {description}
        </p>
        <RadioGroup
          value={effectiveValue}
          disabled={disabled}
          aria-describedby={descId}
          onValueChange={(v) => {
            const n = Number(v);
            if (Number.isFinite(n)) onChange(n);
          }}
          className="mt-3.5 grid-cols-2 gap-2.5"
        >
          {options.map((opt) => (
            <RadioTile
              key={opt.value}
              id={`${idPrefix}-${opt.value}`}
              value={String(opt.value)}
              label={opt.label}
              isDefault={opt.isDefault}
            />
          ))}
        </RadioGroup>
      </fieldset>
    </div>
  );
}
