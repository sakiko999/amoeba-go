/** 平台直播热门页骨架。 */

import { Loader2 } from "lucide-react";
import { useEffect, useState } from "react";
import { channels } from "./api";
import { LiveList } from "./LiveList";
import type { ChannelMeta } from "./types";

export function LivePage({
  namespace,
  title,
  hotKey,
}: {
  namespace: string;
  title: string;
  hotKey: string;
}): React.ReactElement {
  const [hot, setHot] = useState<ChannelMeta | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    channels(namespace)
      .then((list) => {
        if (!alive) return;
        const found = list.find((channel) => channel.key === hotKey);
        if (found === undefined) {
          throw new Error(`平台渠道 ${hotKey} 不可用`);
        }
        setHot(found);
      })
      .catch((err: unknown) => {
        if (alive) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      alive = false;
    };
  }, [hotKey, namespace]);

  return (
    <main className="mx-auto max-w-5xl space-y-4 p-6">
      <header className="flex items-center gap-2">
        <h1 className="text-lg font-semibold">{title}</h1>
        {hot === null && error === null ? (
          <Loader2 className="size-4 animate-spin text-muted-foreground" />
        ) : null}
      </header>
      {error !== null && <p className="text-sm text-destructive">{error}</p>}
      {hot !== null && (
        <LiveList namespace={namespace} channel={hot.key} info={hot.defaultInfo} label={title} />
      )}
    </main>
  );
}

