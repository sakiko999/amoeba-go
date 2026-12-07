import { LiveCategoryPage, mountThemedPage } from "@demo/ui/live";

import "./styles.css";

mountThemedPage(
  <LiveCategoryPage namespace="douyu" title="斗鱼直播分区" categoryKey="live:douyu:categories" />,
);
