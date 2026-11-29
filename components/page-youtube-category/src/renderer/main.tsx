import { LiveCategoryPage } from "@demo/ui/live";
import { mountPage } from "./mount";

import "./styles.css";

mountPage(
  <LiveCategoryPage
    namespace="youtube"
    title="YouTube 直播分区"
    categoryKey="youtube:live-categories"
  />,
);
