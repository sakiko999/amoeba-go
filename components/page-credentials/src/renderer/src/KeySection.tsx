/** API 密钥区：Broadcast Studio 风格密钥卡，只展示脱敏值，明文仅上行。 */

import { useCallback, useEffect, useState, type ReactElement } from "react";
import { Badge, Button, Input } from "@demo/ui";
import { KeyRound, Trash2 } from "lucide-react";
import { errText, keys, setKey, type KeyStatus } from "./host";

export function KeySection(): ReactElement {
  const [items, setItems] = useState<KeyStatus[]>([]);
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState<string | null>(null);
  const [note, setNote] = useState<string | null>(null);

  const load = useCallback(async () => setItems(await keys()), []);
  useEffect(() => {
    load().catch((e: unknown) => setNote(errText(e)));
  }, [load]);

  const run = async (name: string, value: string, done: string) => {
    setBusy(name);
    setNote(null);
    try {
      await setKey(name, value);
      setDrafts((d) => ({ ...d, [name]: "" }));
      await load();
      setNote(done);
    } catch (e) {
      setNote(errText(e));
    } finally {
      setBusy(null);
    }
  };

  return (
    <section
      aria-label="API 密钥管理"
      className="space-y-4 rounded-2xl border border-border/80 bg-card/90 p-5 shadow-xs"
    >
      <div className="flex items-center gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-border/70 bg-background/70 text-primary">
          <KeyRound className="size-4" />
        </span>
        <div className="space-y-0.5">
          <p className="text-[11px] font-semibold tracking-wider text-primary uppercase">
            API Tokens
          </p>
          <h2 className="text-base font-semibold tracking-tight">API 密钥</h2>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-2">
        {items.map((k) => {
          const draft = drafts[k.name] ?? "";
          return (
            <div
              key={k.name}
              className="flex flex-col gap-2.5 rounded-xl border border-border/65 bg-background/55 p-3.5"
            >
              <div className="flex items-center justify-between gap-2 text-sm">
                <span className="font-medium">{k.label}</span>
                <Badge variant={k.set ? "secondary" : "outline"} className="text-[11px]">
                  {k.set ? `已设置 ${k.masked ?? ""}` : "未设置"}
                </Badge>
              </div>
              <div className="flex gap-2">
                <Input
                  type="password"
                  autoComplete="off"
                  aria-label={k.label}
                  className="h-8 rounded-lg bg-background/80 text-xs"
                  placeholder={k.set ? "输入新值以替换" : "粘贴 token"}
                  value={draft}
                  onChange={(e) =>
                    setDrafts((d) => ({ ...d, [k.name]: e.target.value }))
                  }
                />
                <Button
                  size="sm"
                  className="h-8 rounded-lg px-3 text-xs"
                  onClick={() => void run(k.name, draft.trim(), "已保存")}
                  disabled={busy === k.name || draft.trim() === ""}
                >
                  保存
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  className="h-8 rounded-lg px-2.5"
                  aria-label={`清除 ${k.label}`}
                  onClick={() => void run(k.name, "", "已清除")}
                  disabled={busy === k.name || !k.set}
                >
                  <Trash2 className="size-3.5" />
                </Button>
              </div>
            </div>
          );
        })}
      </div>

      {note !== null && <p className="text-xs text-primary">{note}</p>}
      <p className="text-xs leading-relaxed text-muted-foreground">
        TMDB Token 也可用 TMDB_TOKEN 环境变量兜底；Bangumi Token 可选，仅提升请求配额。
      </p>
    </section>
  );
}
