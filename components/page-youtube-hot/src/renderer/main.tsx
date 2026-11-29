import { LivePage } from "@demo/ui/live";
import { mountPage } from "./mount";

import "./styles.css";

mountPage(
  <LivePage namespace="youtube" title="YouTube 直播热门" hotKey="youtube:live-hot" />,
);
