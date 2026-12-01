/** 首页：Broadcast Studio / Bento Command Hub 入口画布。 */

import { useEffect, useState, type ReactElement } from "react";
import {
  CardGridSkeleton,
  ErrorBanner,
  PageShell,
  ProgressBar,
  SectionHeader,
} from "@demo/ui";
import { ArrowUpRight } from "lucide-react";
import { FeatureBento, HomeTopRail, SpotlightHero } from "./HeroBento";
import {
  filterKinds,
  groupKinds,
  listKinds,
  onSubscriptionsChanged,
  openPage,
  readCredentials,
  readSubscriptions,
  type PageKind,
  type PlatformCredential,
  type SubscribedPreview,
} from "./host";
import { PlatformStage, QuickMatchResults } from "./PlatformStage";

export function App(): ReactElement {
  const [kinds, setKinds] = useState<PageKind[] | null>(null);
  const [credentials, setCredentials] = useState<PlatformCredential[] | null>(null);
  const [subscriptions, setSubscriptions] = useState<SubscribedPreview[] | null>(null);
  const [query, setQuery] = useState("");
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    listKinds()
      .then((raw) => {
        if (alive) setKinds(raw);
      })
      .catch((err: unknown) => {
        if (alive) setError(err instanceof Error ? err.message : String(err));
      });
    void readCredentials().then((creds) => {
      if (alive) setCredentials(creds);
    });
    void readSubscriptions().then((subs) => {
      if (alive) setSubscriptions(subs);
    });
    const offSubs = onSubscriptionsChanged((subs) => {
      if (alive) setSubscriptions(subs);
    });
    return () => {
      alive = false;
      offSubs();
    };
  }, []);

  const handleOpen = (id: string): void => {
    void openPage(id).catch((err: unknown) => {
      setError(err instanceof Error ? err.message : String(err));
    });
  };

  const { tools, hubs, others } = groupKinds(kinds ?? []);
  const hasSearch = (kinds ?? []).some((k) => k.id === "search");
  const hasCredentials = (kinds ?? []).some((k) => k.id === "credentials");
  const hasSettings = (kinds ?? []).some((k) => k.id === "settings");
  const matches = filterKinds(kinds ?? [], query);
  const filtering = query.trim() !== "";

  return (
    <PageShell innerClassName="gap-7 pb-10">
      <HomeTopRail
        platformCount={hubs.length}
        credentials={credentials}
        hasCredentialsPage={hasCredentials}
        hasSettingsPage={hasSettings}
        onOpen={handleOpen}
      />

      <SpotlightHero
        query={query}
        onQueryChange={setQuery}
        hasSearch={hasSearch}
        firstMatchId={matches[0]?.id ?? null}
        onOpen={handleOpen}
      />

      {error !== null && <ErrorBanner title="操作失败" message={error} />}

      {kinds === null && error === null && (
        <div className="space-y-4">
          <ProgressBar label="正在加载内置页面清单" />
          <CardGridSkeleton count={6} columns={3} itemHeightClass="h-36" />
        </div>
      )}

      {kinds !== null &&
        (filtering ? (
          <QuickMatchResults
            query={query}
            matches={matches}
            onOpen={handleOpen}
            onClear={() => setQuery("")}
          />
        ) : (
          <>
            <FeatureBento
              tools={tools}
              credentials={credentials}
              subscriptions={subscriptions}
              onOpen={handleOpen}
            />
            <PlatformStage hubs={hubs} onOpen={handleOpen} />
            {others.length > 0 && (
              <section aria-label="其他页面" className="space-y-3">
                <SectionHeader title="其他页面" count={others.length} />
                <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                  {others.map((kind) => (
                    <article
                      key={kind.id}
                      className="group relative flex items-center justify-between gap-3 rounded-2xl border bg-card p-4 shadow-xs transition-all hover:border-primary/45"
                    >
                      <h3 className="truncate text-sm font-semibold">
                        <button
                          type="button"
                          onClick={() => handleOpen(kind.id)}
                          className="text-left after:absolute after:inset-0 focus-visible:outline-none"
                        >
                          {kind.title}
                        </button>
                      </h3>
                      <ArrowUpRight className="size-4 shrink-0 text-muted-foreground" />
                    </article>
                  ))}
                </div>
              </section>
            )}
          </>
        ))}
    </PageShell>
  );
}
