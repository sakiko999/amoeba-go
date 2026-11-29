import { LiveCategoryPage } from "@demo/ui/live";
import { mountPage } from "./mount";

import "./styles.css";

mountPage(
  <LiveCategoryPage namespace="bili" title="B站直播分区" categoryKey="bili:live:areas" />,
);
