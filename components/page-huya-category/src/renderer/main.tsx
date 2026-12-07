import { LiveCategoryPage, mountThemedPage } from "@demo/ui/live";

import "./styles.css";

mountThemedPage(
  <LiveCategoryPage namespace="huya" title="虎牙直播分区" categoryKey="live:huya:categories" />,
);
