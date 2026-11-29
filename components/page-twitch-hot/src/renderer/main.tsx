import { LivePage } from "@demo/ui/live";
import { mountPage } from "./mount";

import "./styles.css";

mountPage(<LivePage namespace="twitch" title="Twitch 热门直播" hotKey="twitch:hot" />);
