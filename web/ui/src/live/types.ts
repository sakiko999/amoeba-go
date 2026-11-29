/** feed 协议页面侧类型镜像，字段与 Go platform.ChannelMeta / PageItems 对齐。 */

export interface SourceInfoField {
  key: string;
  label?: string;
  required?: boolean;
  placeholder?: string;
}

export interface ChannelMeta {
  key: string;
  name: string;
  kind: "live" | "category" | string;
  passive?: boolean;
  sourceInfoTpl?: SourceInfoField[];
  defaultInfo?: Record<string, string>;
}

export interface Author {
  name?: string;
  avatar?: string;
}

export interface FeedItem {
  id: string;
  kind: string;
  title: string;
  fetchedAt: number;
  sourceId?: string;
  url?: string;
  summary?: string;
  thumbnail?: string;
  author?: Author;
  platform?: string;
  roomId?: string;
  liveStatus?: "live" | "offline" | "unknown" | string;
  online?: number;
  categoryChannel?: string;
  categoryInfo?: Record<string, string>;
}

export interface LiveListProps {
  namespace: string;
  channel: string;
  info?: Record<string, string>;
  label?: string;
}

export interface FetchPage {
  items: FeedItem[];
  total?: number;
  cursor?: string;
  hasMore?: boolean;
}

