// 平台 cookie provider(对齐 platform-kit/runtime/platform/credentials.ts):
// 调用点显式 cookie > 显式空串(强制匿名)> 宿主注册的平台默认(storage.db credentials 表)。

package platform

import (
	"context"
	"sync"
	"time"
)

// Credentials 平台默认 cookie 存储与解析(并发安全)。
type Credentials struct {
	mu    sync.Mutex
	store SQLStore
	data  map[string]string // platform id → cookie("k=v; k2=v2")
	// anonymous 为 true 时 Lookup 一律未命中(强制匿名,高频测试防风控)。
	anonymous bool
}

// NewCredentials 建存储;store 为 nil 时仅存内存(单测兜底)。
func NewCredentials(store SQLStore) *Credentials {
	c := &Credentials{store: store, data: map[string]string{}}
	if store != nil {
		if rows, err := store.Query(context.Background(), "SELECT platform, value FROM credentials"); err == nil {
			for _, row := range rows.Values {
				if len(row) < 2 {
					continue
				}
				p := SQLString(row[0])
				if p != "" {
					c.data[p] = SQLString(row[1])
				}
			}
		}
	}
	return c
}

// Lookup 平台默认 cookie(未注册/无值 → false)。
func (c *Credentials) Lookup(platformID string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.anonymous {
		return "", false
	}
	v, ok := c.data[platformID]
	return v, ok
}

// StoredLookup 同 Lookup,但忽略匿名模式:只给登录态展示/登录流程判断用,
// 平台请求仍必须走 Lookup,避免 -anon 失效。
func (c *Credentials) StoredLookup(platformID string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.data[platformID]
	return v, ok
}

// Set 写平台默认 cookie 并持久化到 storage.db(空串 = 清除该平台)。
func (c *Credentials) Set(platformID, cookie string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.store != nil {
		ctx := context.Background()
		if cookie == "" {
			if _, err := c.store.Execute(ctx, "DELETE FROM credentials WHERE platform = ?", platformID); err != nil {
				return err
			}
		} else {
			if _, err := c.store.Execute(
				ctx,
				"INSERT OR REPLACE INTO credentials(platform, value, updated_at) VALUES(?, ?, ?)",
				platformID, cookie, time.Now().UnixMilli(),
			); err != nil {
				return err
			}
		}
	}
	if cookie == "" {
		delete(c.data, platformID)
	} else {
		c.data[platformID] = cookie
	}
	return nil
}

// ResolveCookie 统一入口:显式非空 > 显式空串(强制匿名,false)> 平台默认。
// 各平台 client 拿到显式 cookie 参数后先过这里,禁止手写 fallback。
// explicit 为 nil 表示调用点未传(TS undefined);&"" 强制匿名。
func (c *Credentials) ResolveCookie(explicit *string, platformID string) (string, bool) {
	if explicit != nil {
		if *explicit == "" {
			return "", false
		}
		return *explicit, true
	}
	if c == nil {
		return "", false
	}
	return c.Lookup(platformID)
}

// SetAnonymous 切换强制匿名模式:开启后平台默认 cookie 一律视为未登录,
// 直到关闭。显式传入的 cookie 参数仍生效(调用方自己给的凭证自己负责)。
func (c *Credentials) SetAnonymous(on bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.anonymous = on
	c.mu.Unlock()
}

// Anonymous 报告是否处于强制匿名模式。
func (c *Credentials) Anonymous() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.anonymous
}
