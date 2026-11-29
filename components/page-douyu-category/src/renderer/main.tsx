import { LiveCategoryPage } from "@demo/ui/live";
import { mountPage } from "./mount";

import "./styles.css";

mountPage(
  <LiveCategoryPage namespace="douyu" title="斗鱼直播分区" categoryKey="live:douyu:categories" />,
);
