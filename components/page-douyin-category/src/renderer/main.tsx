import { LiveCategoryPage } from "@demo/ui/live";
import { mountPage } from "./mount";

import "./styles.css";

mountPage(
  <LiveCategoryPage namespace="douyin" title="抖音直播分区" categoryKey="live:douyin:categories" />,
);
