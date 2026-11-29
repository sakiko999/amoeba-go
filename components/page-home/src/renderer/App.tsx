import { useEffect, useState } from "react";
import { Home } from "lucide-react";
import { PlatformIcon } from "platform-icons";

type PageKind = {
  id: string;
  title: string;
  color: string;
};

type Section = {
  title: string;
  description: string;
  kinds: PageKind[];
};

function bridge(): NonNullable<Window["mygo"]> {
  if (window.mygo === undefined) {
    throw new Error("window.mygo 未注入（页面不是 trusted page？）");
  }
  return window.mygo;
}

export function App(): React.ReactElement {
  const [kinds, setKinds] = useState<PageKind[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    bridge()
      .call("Tabs.Kinds")
      .then((raw) => {
        if (alive) setKinds(raw as PageKind[]);
      })
      .catch((err: unknown) => {
        if (alive) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      alive = false;
    };
  }, []);

  const sections = groupKinds(kinds ?? []);
  const open = (id: string): void => {
    void bridge().call("Tabs.Create", id).catch((err: unknown) => {
      setError(err instanceof Error ? err.message : String(err));
    });
  };

  return (
    <main className="mx-auto max-w-5xl space-y-6 p-6">
      <header className="flex items-center gap-3">
        <span className="flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary">
          <Home className="size-5" />
        </span>
        <div className="min-w-0">
          <h1 className="text-lg font-semibold">首页</h1>
          <p className="text-xs text-muted-foreground">按栏目打开内置页面</p>
        </div>
      </header>
      {error !== null && <p className="text-sm text-destructive">{error}</p>}
      {kinds === null && error === null ? (
        <p className="text-sm text-muted-foreground">页面加载中…</p>
      ) : null}
      {sections.map((section) => {
        return (
          <section key={section.title} className="space-y-3" aria-label={section.title}>
            <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
              <h2 className="text-sm font-semibold">{section.title}</h2>
              <p className="text-xs text-muted-foreground">{section.description}</p>
            </div>
            <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
              {section.kinds.map((kind) => (
                <PageCard
                  key={kind.id}
                  kind={kind}
                  onOpen={() => open(kind.id)}
                />
              ))}
            </div>
          </section>
        );
      })}
    </main>
  );
}

function groupKinds(kinds: PageKind[]): Section[] {
  const tools: PageKind[] = [];
  const platforms: PageKind[] = [];
  const others: PageKind[] = [];
  for (const kind of kinds) {
    if (kind.id === "home") continue;
    if (kind.id === "search" || kind.id === "credentials" || kind.id === "profile") {
      tools.push(kind);
    } else if (kind.id.endsWith("-hot") || kind.id.endsWith("-category")) {
      platforms.push(kind);
    } else {
      others.push(kind);
    }
  }
  return [
    { title: "常用工具", description: "搜索、主页与账号管理", kinds: tools },
    { title: "直播平台", description: "各平台热门与分区直播", kinds: platforms },
    { title: "其他页面", description: "尚未归类的页面组件", kinds: others },
  ].filter((section) => section.kinds.length > 0);
}

function PageCard({
  kind,
  onOpen,
}: {
  kind: PageKind;
  onOpen: () => void;
}): React.ReactElement {
  return (
    <article className="relative flex flex-col gap-3 rounded-xl border bg-card p-4 transition-colors hover:border-primary/50 focus-within:border-primary focus-within:outline-1 focus-within:outline-primary">
      <div className="flex min-w-0 items-center gap-3">
        <span
          className="size-2.5 shrink-0 rounded-full"
          style={{ backgroundColor: kind.color }}
        />
        <h3 className="min-w-0 truncate text-sm font-medium">
          <button
            type="button"
            onClick={onOpen}
            className="rounded-sm after:absolute after:inset-0 focus-visible:outline-none"
          >
            {kind.title}
            <span className="sr-only">：{descriptionOf(kind.id)}</span>
          </button>
        </h3>
        <PlatformIcon namespace={namespaceOf(kind.id)} />
      </div>
      <p className="line-clamp-2 text-xs text-muted-foreground">
        {descriptionOf(kind.id)}
      </p>
    </article>
  );
}

function namespaceOf(kind: string): string {
  const namespace = kind.split("-")[0] ?? "all";
  return namespace === "home" ? "all" : namespace;
}

function descriptionOf(kind: string): string {
  if (kind.endsWith("-hot")) return "查看平台热门直播间";
  if (kind.endsWith("-category")) return "浏览平台分区并进入直播间列表";
  switch (kind) {
    case "search":
      return "跨平台聚合搜索主播与频道";
    case "credentials":
      return "管理扫码登录态与平台密钥";
    case "player-h5":
      return "H5 播放器与候选流选择";
    case "profile":
      return "查看主播主页、直播间与回看";
    default:
      return "打开页面";
  }
}
