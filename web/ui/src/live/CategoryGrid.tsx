/** 分区目录网格。 */

import { CategoryCard } from "./CategoryCard";
import type { FeedItem } from "./types";

export function CategoryGrid({
  items,
  namespace,
}: {
  items: FeedItem[];
  namespace: string;
}): React.ReactElement {
  return (
    <div className="grid gap-2 md:grid-cols-2">
      {items.map((item) => (
        <CategoryCard key={item.id} item={item} namespace={namespace} />
      ))}
    </div>
  );
}

