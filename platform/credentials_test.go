// 凭据存储:写入立即对同进程可见、持久化可重载、匿名只影响 Lookup。

package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeCreds(t *testing.T, dir string, data map[string]string) string {
	t.Helper()
	path := filepath.Join(dir, "credentials.json")
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSetPersistsAcrossInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	creds := NewCredentials(path)
	if err := creds.Set("douyin", "sessionid=shared"); err != nil {
		t.Fatal(err)
	}
	// 同一文件的新实例(dev/正式版共用)立即可见。
	if got, ok := NewCredentials(path).Lookup("douyin"); !ok || got != "sessionid=shared" {
		t.Fatalf("重载失败: %q/%v", got, ok)
	}
	if err := creds.Set("douyin", ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := NewCredentials(path).Lookup("douyin"); ok {
		t.Error("清除后重载不应仍有 cookie")
	}
}

func TestAnonymousOnlyAffectsLookup(t *testing.T) {
	path := writeCreds(t, t.TempDir(), map[string]string{"douyin": "sessionid=x"})
	creds := NewCredentials(path)
	creds.SetAnonymous(true)
	if _, ok := creds.Lookup("douyin"); ok {
		t.Fatal("匿名模式 Lookup 应未命中")
	}
	if got, ok := creds.StoredLookup("douyin"); !ok || got != "sessionid=x" {
		t.Fatalf("展示读取应不受匿名影响: %q/%v", got, ok)
	}
}
