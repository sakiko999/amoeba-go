// subscriptions 服务的 DTO 与类型契约定义。

package subscriptions

import "mygo-host/platform"

// Entity 表示一条已订阅实体的持久化记录与最新直播状态快照。
type Entity struct {
	Key        string `json:"key"`
	Platform   string `json:"platform"`
	Name       string `json:"name"`
	Avatar     string `json:"avatar,omitempty"`
	RoomID     string `json:"roomId,omitempty"`
	UID        string `json:"uid,omitempty"`
	URL        string `json:"url,omitempty"`
	Summary    string `json:"summary,omitempty"`
	LiveTitle  string `json:"liveTitle,omitempty"`
	LiveStatus string `json:"liveStatus,omitempty"` // live | offline | unknown | unsupported | ""
	LiveOnline int    `json:"liveOnline,omitempty"`
	LiveCover  string `json:"liveCover,omitempty"`
	IsRecord   bool   `json:"isRecord,omitempty"`
	ShowTime   string `json:"showTime,omitempty"`
	AddedAt    int64  `json:"addedAt"`
	CheckedAt  int64  `json:"checkedAt,omitempty"`
	LastError  string `json:"lastError,omitempty"`
}

// SubscribeItemParams 从搜索结果或热门列表条目订阅实体时的入参。
type SubscribeItemParams struct {
	Namespace string        `json:"namespace"`
	Item      platform.Item `json:"item"`
}

// EntityInput 从 ProfileTarget 或显式实体字段直接订阅时的入参。
type EntityInput struct {
	Key        string `json:"key,omitempty"`
	Platform   string `json:"platform"`
	Name       string `json:"name"`
	Avatar     string `json:"avatar,omitempty"`
	RoomID     string `json:"roomId,omitempty"`
	UID        string `json:"uid,omitempty"`
	URL        string `json:"url,omitempty"`
	Summary    string `json:"summary,omitempty"`
	LiveTitle  string `json:"liveTitle,omitempty"`
	LiveStatus string `json:"liveStatus,omitempty"`
	LiveOnline int    `json:"liveOnline,omitempty"`
	LiveCover  string `json:"liveCover,omitempty"`
}

// ManualParams 手动粘贴链接或输入房号/ID 添加订阅时的入参。
type ManualParams struct {
	Platform string `json:"platform"`
	Input    string `json:"input"`
	Name     string `json:"name,omitempty"`
}

// RefreshError 记录一次刷新中单平台或单批次的失败信息。
type RefreshError struct {
	Platform string `json:"platform"`
	Message  string `json:"message"`
}

// RefreshResult 返回一次状态刷新的完整实体快照与平台级错误摘要。
type RefreshResult struct {
	Items     []Entity       `json:"items"`
	CheckedAt int64          `json:"checkedAt"`
	LiveCount int            `json:"liveCount"`
	Errors    []RefreshError `json:"errors,omitempty"`
}

// SocialFeedParams 聚合拉取已订阅实体社交媒体动态的入参。
type SocialFeedParams struct {
	EntityKeys []string `json:"entityKeys,omitempty"`
	Force      bool     `json:"force,omitempty"`
}

// SocialEntry 表示社交媒体信息流中的单条内容及其所属订阅实体。
type SocialEntry struct {
	EntityKey    string        `json:"entityKey"`
	EntityName   string        `json:"entityName"`
	EntityAvatar string        `json:"entityAvatar,omitempty"`
	Platform     string        `json:"platform"`
	Item         platform.Item `json:"item"`
}

// SocialSource 记录聚合结果中各已订阅作者的拉取摘要、分页游标与错误状态。
type SocialSource struct {
	EntityKey string `json:"entityKey"`
	Platform  string `json:"platform"`
	Name      string `json:"name"`
	Avatar    string `json:"avatar,omitempty"`
	Count     int    `json:"count"`
	HasMore   bool   `json:"hasMore"`
	Cursor    string `json:"cursor,omitempty"`
	Error     string `json:"error,omitempty"`
}

// SocialFeedResult 返回多平台社交动态聚合结果与各作者来源状态。
type SocialFeedResult struct {
	Items     []SocialEntry  `json:"items"`
	Sources   []SocialSource `json:"sources"`
	FetchedAt int64          `json:"fetchedAt"`
	Errors    []RefreshError `json:"errors,omitempty"`
}

// SocialMoreParams 按单个实体游标加载更多社交动态的入参。
type SocialMoreParams struct {
	EntityKey string `json:"entityKey"`
	Cursor    string `json:"cursor,omitempty"`
}

// SocialMoreResult 返回单实体追加加载的一页社交条目与最新游标。
type SocialMoreResult struct {
	EntityKey string        `json:"entityKey"`
	Items     []SocialEntry `json:"items"`
	HasMore   bool          `json:"hasMore"`
	Cursor    string        `json:"cursor,omitempty"`
}

// SocialDetailParams 补全单条社交动态全文及全量图集的参数。
type SocialDetailParams struct {
	Platform string        `json:"platform"`
	Item     platform.Item `json:"item"`
}
