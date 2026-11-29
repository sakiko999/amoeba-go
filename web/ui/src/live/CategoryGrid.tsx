/** 分区目录网格。 */

import type { ReactElement } from "react";
import { CategoryCard } from "./CategoryCard";
import type { FeedItem } from "./types";

export function CategoryGrid({
  items,
  namespace,
}: {
  items: FeedItem[];
  namespace: string;
}): ReactElement {
  return (
    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
      {items.map((item) => (
        <CategoryCard key={item.id} item={item} namespace={namespace} />
      ))}
    </div>
  );
}
