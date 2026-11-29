import { LiveCategoryPage } from "@demo/ui/live";
import { mountPage } from "./mount";

import "./styles.css";

mountPage(
  <LiveCategoryPage namespace="huya" title="虎牙直播分区" categoryKey="live:huya:categories" />,
);
