// 平台 cookie provider(对齐 platform-kit/runtime/platform/credentials.ts):
// 调用点显式 cookie > 显式空串(强制匿名)> 宿主注册的平台默认(settings 里
// 扫码/手填的登录态)。文件落 <userData>/credentials.json。

package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Credentials 平台默认 cookie 存储与解析(并发安全)。
type Credentials struct {
	mu   sync.Mutex
	path string
	data map[string]string // platform id → cookie("k=v; k2=v2")
	// anonymous 为 true 时 Lookup 一律未命中(强制匿名,高频测试防风控)。
	anonymous bool
}

// NewCredentials 建存储;path 形如 <userData>/credentials.json。
func NewCredentials(path string) *Credentials {
	c := &Credentials{path: path, data: map[string]string{}}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &c.data)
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

// Set 写平台默认 cookie 并持久化(空串 = 清除该平台)。
func (c *Credentials) Set(platformID, cookie string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cookie == "" {
		delete(c.data, platformID)
	} else {
		c.data[platformID] = cookie
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(c.data, "", "  ")
	if err != nil {
		return err
	}
	// 0600 在 Unix 上限制为当前用户读写;Windows 的 Go 实现不落 ACL,
	// 依赖 userData 目录本身的用户级权限。
	return os.WriteFile(c.path, raw, 0o600)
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
