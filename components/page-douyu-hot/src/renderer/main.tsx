import { LivePage } from "@demo/ui/live";
import { mountPage } from "./mount";

import "./styles.css";

mountPage(<LivePage namespace="douyu" title="斗鱼直播热门" hotKey="live:douyu:hot" />);
