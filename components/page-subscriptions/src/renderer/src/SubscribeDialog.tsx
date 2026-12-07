/**
 * 添加订阅弹窗：基于 @demo/ui Dialog，支持「搜站内实体」与「手动输入房号/链接」两种方式。
 */

import {
  useEffect,
  useId,
  useRef,
  useState,
  type FormEvent,
  type ReactElement,
} from "react";
import {
  Badge,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  ErrorBanner,
  Input,
  LiveStatusBadge,
  PlatformFilterChips,
  ProgressBar,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@demo/ui";
import { Check, Plus, Search } from "lucide-react";
import { PlatformIcon } from "platform-icons";
import {
  displayPlatform,
  MANUAL_PLATFORMS,
  matchEntityForSearch,
  searchEntities,
  searchSources,
  subscribeFromItem,
  subscribeManual,
  unsubscribe,
  type PlatformGroup,
  type SearchItem,
  type SearchSource,
  type SubscribedEntity,
} from "./api";

interface SubscribeDialogProps {
  open: boolean;
  entities: SubscribedEntity[];
  onClose: () => void;
  onFeedback: (message: string) => void;
}

type Mode = "search" | "manual";

export function SubscribeDialog({
  open,
  entities,
  onClose,
  onFeedback,
}: SubscribeDialogProps): ReactElement {
  const [mode, setMode] = useState<Mode>("search");

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    >
      <DialogContent className="flex max-h-[85dvh] w-[min(92vw,44rem)] max-w-none flex-col gap-0 overflow-hidden bg-background p-0 sm:max-w-none">
        <DialogHeader className="gap-1 border-b border-border/70 px-5 py-4 pr-11 text-left">
          <DialogTitle className="text-base font-semibold tracking-tight">
            添加订阅实体
          </DialogTitle>
          <DialogDescription className="text-xs text-muted-foreground">
            跨平台搜索主播/UP 主/频道，或直接输入房间号与个人主页链接
          </DialogDescription>
        </DialogHeader>

        <div className="flex gap-2 border-b border-border/60 bg-background/40 px-5 py-2.5">
          <Button
            type="button"
            size="sm"
            variant={mode === "search" ? "default" : "ghost"}
            className="h-7 rounded-xl px-3 text-xs"
            onClick={() => setMode("search")}
          >
            <Search className="size-3.5" />
            搜索实体订阅
          </Button>
          <Button
            type="button"
            size="sm"
            variant={mode === "manual" ? "default" : "ghost"}
            className="h-7 rounded-xl px-3 text-xs"
            onClick={() => setMode("manual")}
          >
            <Plus className="size-3.5" />
            手动输入房号 / 链接
          </Button>
        </div>

        <div className="ui-scrollbar min-h-0 flex-1 overflow-y-auto px-5 py-4">
          {mode === "search" ? (
            <SearchSubscribePane entities={entities} onFeedback={onFeedback} dialogOpen={open} />
          ) : (
            <ManualSubscribePane onDone={onClose} onFeedback={onFeedback} />
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}

function SearchSubscribePane({
  entities,
  onFeedback,
  dialogOpen,
}: {
  entities: SubscribedEntity[];
  onFeedback: (message: string) => void;
  dialogOpen: boolean;
}): ReactElement {
  const inputId = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const [keyword, setKeyword] = useState("");
  const [sources, setSources] = useState<SearchSource[]>([]);
  const [selectedNs, setSelectedNs] = useState<string | null>(null);
  const [searching, setSearching] = useState(false);
  const [groups, setGroups] = useState<PlatformGroup[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const cancelRef = useRef<(() => void) | null>(null);
  const genRef = useRef(0);

  useEffect(() => {
    if (dialogOpen) {
      inputRef.current?.focus();
    }
  }, [dialogOpen]);

  useEffect(() => {
    void searchSources()
      .then(setSources)
      .catch(() => {});
    return () => cancelRef.current?.();
  }, []);

  const runSearch = (e: FormEvent): void => {
    e.preventDefault();
    const kw = keyword.trim();
    if (kw === "") return;
    genRef.current += 1;
    const gen = genRef.current;
    cancelRef.current?.();
    setError(null);
    setGroups([]);
    setSearching(true);
    const handle = searchEntities(
      kw,
      selectedNs ? [selectedNs] : undefined,
      (group) => {
        if (gen !== genRef.current) return;
        setGroups((prev) => {
          const idx = prev.findIndex((g) => g.namespace === group.namespace);
          if (idx < 0) return [...prev, group];
          const copy = prev.slice();
          copy[idx] = group;
          return copy;
        });
      },
    );
    cancelRef.current = handle.cancel;
    handle.done
      .then((res) => {
        if (gen !== genRef.current) return;
        setGroups(res.groups);
        setSearching(false);
      })
      .catch((err: unknown) => {
        if (gen !== genRef.current) return;
        setError(err instanceof Error ? err.message : String(err));
        setSearching(false);
      });
  };

  const toggleItem = async (ns: string, item: SearchItem): Promise<void> => {
    const existing = matchEntityForSearch(entities, ns, item);
    setBusyId(`${ns}:${item.id}`);
    setError(null);
    try {
      if (existing) {
        await unsubscribe(existing.key);
        onFeedback(`已取消订阅 ${existing.name}`);
      } else {
        const saved = await subscribeFromItem(ns, item);
        onFeedback(`已订阅 ${saved.name}`);
      }
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="space-y-4">
      <form onSubmit={runSearch} className="space-y-2.5">
        <label htmlFor={inputId} className="block text-xs font-medium text-foreground">
          实体关键词（主播名、UP 主、频道或房号）
        </label>
        <div className="flex gap-2">
          <Input
            ref={inputRef}
            id={inputId}
            type="search"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder="输入名称搜索各平台创作者..."
            className="h-9 min-w-0 flex-1 rounded-xl bg-background text-sm"
          />
          <Button type="submit" size="sm" className="h-9 rounded-xl px-4" disabled={keyword.trim() === "" || searching}>
            <Search className="size-3.5" />
            {searching ? "搜索中…" : "搜索"}
          </Button>
        </div>
        {sources.length > 0 && (
          <PlatformFilterChips
            items={sources.map((src) => ({
              namespace: src.namespace,
              label: displayPlatform(src.namespace, src.label),
            }))}
            value={selectedNs}
            onChange={setSelectedNs}
            size="sm"
            showCheck={false}
            ariaLabel="指定搜索平台"
          />
        )}
      </form>

      {searching && <ProgressBar label="正在搜索各平台实体" />}
      {error && <ErrorBanner message={error} />}

      <div className="space-y-4">
        {groups
          .filter((g) => g.items.length > 0)
          .map((group) => (
            <div key={group.namespace} className="space-y-2">
              <div className="flex items-center gap-2 text-xs font-semibold text-muted-foreground">
                <PlatformIcon namespace={group.namespace} />
                <span>{displayPlatform(group.namespace, group.label)}</span>
                <Badge variant="secondary" className="h-4 px-1.5 text-[10px]">
                  {group.items.length}
                </Badge>
              </div>
              <ul className="space-y-2">
                {group.items.slice(0, 8).map((item) => {
                  const sub = matchEntityForSearch(entities, group.namespace, item);
                  const pending = busyId === `${group.namespace}:${item.id}`;
                  return (
                    <li
                      key={item.id}
                      className="flex items-center justify-between gap-3 rounded-xl border border-border/70 bg-background/60 px-3 py-2"
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2">
                          <span className="truncate text-sm font-medium">
                            {item.author?.name || item.title}
                          </span>
                          <LiveStatusBadge status={item.liveStatus} />
                        </div>
                        <p className="truncate text-xs text-muted-foreground">
                          {item.title}
                          {item.roomId ? ` · 房号 ${item.roomId}` : ""}
                        </p>
                      </div>
                      <Button
                        type="button"
                        size="sm"
                        variant={sub ? "secondary" : "default"}
                        className="h-7 shrink-0 gap-1 rounded-xl px-2.5 text-xs"
                        disabled={pending}
                        onClick={() => void toggleItem(group.namespace, item)}
                      >
                        {sub ? <Check className="size-3" /> : <Plus className="size-3" />}
                        {sub ? "已订阅" : "订阅"}
                      </Button>
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
      </div>
    </div>
  );
}

function ManualSubscribePane({
  onDone,
  onFeedback,
}: {
  onDone: () => void;
  onFeedback: (message: string) => void;
}): ReactElement {
  const platformId = useId();
  const valueId = useId();
  const hintId = useId();
  const nameId = useId();

  const [platform, setPlatform] = useState<string>(MANUAL_PLATFORMS[0].id);
  const [input, setInput] = useState("");
  const [name, setName] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const meta =
    MANUAL_PLATFORMS.find((p) => p.id === platform) ?? MANUAL_PLATFORMS[0];

  const handleSubmit = async (e: FormEvent): Promise<void> => {
    e.preventDefault();
    setSubmitting(true);
    setError(null);
    try {
      const saved = await subscribeManual(platform, input, name.trim() || undefined);
      onFeedback(`已订阅 ${saved.name}`);
      onDone();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
      <div className="space-y-1.5">
        <label htmlFor={platformId} className="block text-xs font-medium">
          所属平台
        </label>
        <Select value={platform} onValueChange={setPlatform}>
          <SelectTrigger
            id={platformId}
            className="h-9 w-full rounded-xl bg-background text-sm"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {MANUAL_PLATFORMS.map((p) => (
              <SelectItem key={p.id} value={p.id}>
                {p.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      <div className="space-y-1.5">
        <label htmlFor={valueId} className="block text-xs font-medium">
          房间号 / 频道 ID / 主页链接
        </label>
        <p id={hintId} className="text-[11px] text-muted-foreground">
          支持示例：{meta.placeholder}
        </p>
        <Input
          id={valueId}
          type="text"
          required
          aria-describedby={hintId}
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder="粘贴链接或直接输入 ID"
          className="h-9 w-full rounded-xl bg-background text-sm"
        />
      </div>

      <div className="space-y-1.5">
        <label htmlFor={nameId} className="block text-xs font-medium">
          备注名称（可选）
        </label>
        <Input
          id={nameId}
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="留空时将在刷新状态后自动补全主播名"
          className="h-9 w-full rounded-xl bg-background text-sm"
        />
      </div>

      {error && <ErrorBanner message={error} />}

      <div className="flex justify-end gap-2 pt-2">
        <Button type="submit" size="sm" className="h-8 rounded-xl px-4" disabled={submitting}>
          <Plus className="size-3.5" />
          {submitting ? "订阅中…" : "确认订阅"}
        </Button>
      </div>
    </form>
  );
}
