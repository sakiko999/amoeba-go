import { LiveCategoryPage, mountThemedPage } from "@demo/ui/live";

import "./styles.css";

mountThemedPage(
  <LiveCategoryPage namespace="douyin" title="抖音直播分区" categoryKey="live:douyin:categories" />,
);
