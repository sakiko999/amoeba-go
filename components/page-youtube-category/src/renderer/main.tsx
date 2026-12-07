import { LiveCategoryPage, mountThemedPage } from "@demo/ui/live";

import "./styles.css";

mountThemedPage(
  <LiveCategoryPage
    namespace="youtube"
    title="YouTube 直播分区"
    categoryKey="youtube:live-categories"
  />,
);
