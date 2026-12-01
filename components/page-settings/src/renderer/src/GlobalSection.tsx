/** 全局设置分区：统一分组面板展示外观主题与请求匿名模式。 */

import type { ReactElement } from "react";
import { Badge, Label, RadioGroup, RadioGroupItem, SectionHeader, Switch } from "@demo/ui";
import { Moon, SlidersHorizontal, Sun } from "lucide-react";
import type { ThemeMode } from "./host";

interface GlobalSectionProps {
  theme: ThemeMode;
  anonymous: boolean;
  busy: boolean;
  onThemeChange: (theme: ThemeMode) => void;
  onAnonymousChange: (anonymous: boolean) => void;
}

const THEME_OPTIONS: { value: ThemeMode; label: string; Icon: typeof Moon }[] = [
  { value: "dark", label: "深色", Icon: Moon },
  { value: "light", label: "浅色", Icon: Sun },
];

export function GlobalSection({
  theme,
  anonymous,
  busy,
  onThemeChange,
  onAnonymousChange,
}: GlobalSectionProps): ReactElement {
  return (
    <section className="space-y-4">
      <SectionHeader
        eyebrow="Global"
        icon={<SlidersHorizontal className="size-4" aria-hidden="true" />}
        title="全局设置"
        description="作用于宿主窗口与全部内置组件的通用偏好"
      />

      <div className="divide-y divide-border/60 rounded-2xl border border-border/80 bg-card/90 shadow-xs">
        <fieldset className="m-0 min-w-0 border-0 p-0">
          <legend className="sr-only">外观主题</legend>
          <div className="flex flex-col gap-3 p-5 sm:flex-row sm:items-center sm:justify-between sm:gap-6">
            <div className="min-w-0 space-y-1">
              <span aria-hidden="true" className="block text-sm font-semibold text-foreground">
                外观主题
              </span>
              <p id="theme-help" className="text-xs leading-relaxed text-muted-foreground">
                同步控制主窗口标题栏与全部内嵌页面配色方案，立即生效。
              </p>
            </div>
            <RadioGroup
              value={theme}
              disabled={busy}
              aria-describedby="theme-help"
              onValueChange={(value) => {
                if (value === "dark" || value === "light") onThemeChange(value);
              }}
              className="grid-cols-2 gap-2 sm:w-52 sm:shrink-0"
            >
              {THEME_OPTIONS.map(({ value, label, Icon }) => {
                const itemId = `theme-${value}`;
                return (
                  <Label
                    key={value}
                    htmlFor={itemId}
                    className="flex cursor-pointer items-center gap-2 rounded-xl border border-border/70 bg-background/60 px-3 py-2 text-xs font-medium text-muted-foreground transition-colors hover:border-border hover:bg-background/90 has-[[data-state=checked]]:border-primary/50 has-[[data-state=checked]]:bg-primary/10 has-[[data-state=checked]]:text-foreground has-[[data-disabled]]:cursor-not-allowed has-[[data-disabled]]:opacity-65"
                  >
                    <RadioGroupItem id={itemId} value={value} />
                    <Icon className="size-3.5 shrink-0" aria-hidden="true" />
                    <span>{label}</span>
                  </Label>
                );
              })}
            </RadioGroup>
          </div>
        </fieldset>

        <div className="flex flex-col gap-3 p-5 sm:flex-row sm:items-center sm:justify-between sm:gap-6">
          <div className="min-w-0 space-y-1">
            <Label htmlFor="global-anonymous" className="cursor-pointer text-sm font-semibold text-foreground">
              强制匿名模式
            </Label>
            <p id="anonymous-help" className="text-xs leading-relaxed text-muted-foreground">
              开启后 HTTP 请求忽略已保存的平台登录 Cookie 镜像；不影响浏览器载具自身 Profile 与登录页显示。
            </p>
          </div>
          <div className="flex shrink-0 items-center gap-3">
            {anonymous ? (
              <Badge className="border-amber-500/25 bg-amber-500/15 text-amber-600 hover:bg-amber-500/15 dark:text-amber-400">
                匿名请求
              </Badge>
            ) : (
              <Badge variant="outline" className="text-muted-foreground">
                携带凭证
              </Badge>
            )}
            <Switch
              id="global-anonymous"
              checked={anonymous}
              disabled={busy}
              aria-describedby="anonymous-help"
              onCheckedChange={onAnonymousChange}
            />
          </div>
        </div>
      </div>
    </section>
  );
}
