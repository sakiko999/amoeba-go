import { LiveCategoryPage, mountThemedPage } from "@demo/ui/live";

import "./styles.css";

mountThemedPage(
  <LiveCategoryPage namespace="bili" title="B站直播分区" categoryKey="bili:live:areas" />,
);
