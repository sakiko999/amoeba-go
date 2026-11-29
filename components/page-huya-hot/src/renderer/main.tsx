import { LivePage } from "@demo/ui/live";
import { mountPage } from "./mount";

import "./styles.css";

mountPage(<LivePage namespace="huya" title="虎牙直播热门" hotKey="live:huya:hot" />);
