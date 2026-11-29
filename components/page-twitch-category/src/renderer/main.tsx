import { LiveCategoryPage } from "@demo/ui/live";
import { mountPage } from "./mount";

import "./styles.css";

mountPage(
  <LiveCategoryPage namespace="twitch" title="Twitch 直播分区" categoryKey="twitch:categories" />,
);
