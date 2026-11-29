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
