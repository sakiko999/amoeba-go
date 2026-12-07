import { LiveCategoryPage, mountThemedPage } from "@demo/ui/live";

import "./styles.css";

mountThemedPage(
  <LiveCategoryPage namespace="twitch" title="Twitch 直播分区" categoryKey="twitch:categories" />,
);
