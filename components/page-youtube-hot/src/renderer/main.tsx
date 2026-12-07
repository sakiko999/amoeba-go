import { LivePage, mountThemedPage } from "@demo/ui/live";

import "./styles.css";

mountThemedPage(
  <LivePage namespace="youtube" title="YouTube 直播热门" hotKey="youtube:live-hot" />,
);
