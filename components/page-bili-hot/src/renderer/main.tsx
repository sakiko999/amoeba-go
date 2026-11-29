import { LivePage } from "@demo/ui/live";
import { mountPage } from "./mount";

import "./styles.css";

mountPage(<LivePage namespace="bili" title="B站直播热门" hotKey="bili:live:hot" />);
