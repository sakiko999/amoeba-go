/**
 * 响应式最短列瀑布流：根据容器宽度动态计算列数并估算首图与文案高度分配到最短列，
 * 同时通过列分配缓存避免「加载更多」追加时已有卡片发生跳列重排。
 */

import { useEffect, useMemo, useRef, useState, type ReactElement } from "react";
import { socialRatio, type SocialEntry } from "./api";

const GUTTER = 16;

function columnsForWidth(w: number): number {
  if (w >= 1180) return 4;
  if (w >= 860) return 3;
  if (w >= 560) return 2;
  return 1;
}

function estimateEntryHeight(entry: SocialEntry, colWidth: number): number {
  const cover = entry.item.images?.[0];
  const imgH = cover !== undefined ? colWidth / socialRatio(cover) : 0;
  const text = (entry.item.content ?? entry.item.summary ?? entry.item.title ?? "").trim();
  const estLines = text === "" ? 0 : Math.min(3, Math.max(1, Math.ceil((text.length * 12) / Math.max(120, colWidth - 28))));
  return imgH + 28 + estLines * 19 + 34;
}

interface MasonryWaterfallProps {
  entries: SocialEntry[];
  filterKey: string;
  getKey: (entry: SocialEntry) => string;
  renderEntry: (entry: SocialEntry) => ReactElement;
}

export function MasonryWaterfall({
  entries,
  filterKey,
  getKey,
  renderEntry,
}: MasonryWaterfallProps): ReactElement {
  const containerRef = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(920);
  const assignedColRef = useRef<{ sig: string; map: Map<string, number> }>({
    sig: "",
    map: new Map(),
  });

  useEffect(() => {
    const el = containerRef.current;
    if (el === null) return;
    const sync = () => {
      if (el.clientWidth > 0) setWidth(el.clientWidth);
    };
    sync();
    const ro = new ResizeObserver(sync);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const colCount = columnsForWidth(width);
  const colWidth = Math.max(200, (width - GUTTER * (colCount - 1)) / colCount);

  const columns = useMemo(() => {
    const sig = `${colCount}:${filterKey}`;
    if (assignedColRef.current.sig !== sig) {
      assignedColRef.current = { sig, map: new Map() };
    }
    const assigned = assignedColRef.current.map;
    const buckets = Array.from({ length: colCount }, (_, index) => ({
      id: `col-${colCount}-${index}`,
      items: [] as SocialEntry[],
    }));
    const heights = new Array<number>(colCount).fill(0);

    for (const entry of entries) {
      const key = getKey(entry);
      const cachedCol = assigned.get(key);
      let targetCol: number;
      if (cachedCol !== undefined && cachedCol >= 0 && cachedCol < colCount) {
        targetCol = cachedCol;
      } else {
        targetCol = 0;
        for (let c = 1; c < colCount; c++) {
          if ((heights[c] ?? 0) < (heights[targetCol] ?? 0)) targetCol = c;
        }
        assigned.set(key, targetCol);
      }
      buckets[targetCol]?.items.push(entry);
      heights[targetCol] = (heights[targetCol] ?? 0) + estimateEntryHeight(entry, colWidth) + GUTTER;
    }
    return buckets;
  }, [colCount, colWidth, entries, filterKey, getKey]);

  return (
    <div
      ref={containerRef}
      className="grid items-start gap-4"
      style={{ gridTemplateColumns: `repeat(${colCount}, minmax(0, 1fr))` }}
    >
      {columns.map((col) => (
        <div key={col.id} className="flex min-w-0 flex-col gap-4">
          {col.items.map((entry) => (
            <div key={getKey(entry)}>{renderEntry(entry)}</div>
          ))}
        </div>
      ))}
    </div>
  );
}
