//go:build release

// release 构建的 native 库解包链:内嵌 dll → 解包到缓存 → MYGO_NATIVE_* 环境变量
// → sqlite 插件的 ffi 能找到并加载。缺任一环,packaged 构建的 sqlite 就不可用。

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/plugins/sqlite"
)

func TestInstallNativeLibs(t *testing.T) {
	// ⚠️ 不能 t.TempDir():dll 被 ffi 加载后进程内锁定,测试结束删不掉会 fail。
	// 用独立目录,清理尽力而为。
	cache, err := os.MkdirTemp("", "mygo-native-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(cache) })
	installNativeLibs(cache)

	value := os.Getenv(nativeEnvName("Sqlitecore.dll"))
	if value == "" {
		t.Fatal("未设置 MYGO_NATIVE_SQLITECORE")
	}
	if !strings.HasPrefix(value, cache) {
		t.Errorf("解包路径不在缓存目录: %s", value)
	}
	if info, err := os.Stat(value); err != nil || info.Size() == 0 {
		t.Fatalf("解包的 dll 不可用: %v", err)
	}
	if filepath.Ext(value) != ".dll" {
		t.Errorf("扩展名 = %s", filepath.Ext(value))
	}
	// 端到端:ffi 经环境变量找到 dll 并加载出 SQLite。
	if err := sqlite.Load(); err != nil {
		t.Fatalf("sqlite.Load: %v", err)
	}
}
