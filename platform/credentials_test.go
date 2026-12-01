// 凭据存储:写入立即对同进程可见、持久化可重载、匿名只影响 Lookup。

package platform

import (
	"context"
	"strings"
	"sync"
	"testing"
)

type fakeSQLStore struct {
	mu    sync.Mutex
	kv    map[string]string
	creds map[string]string
}

func newFakeSQLStore() *fakeSQLStore {
	return &fakeSQLStore{
		kv:    map[string]string{},
		creds: map[string]string{},
	}
}

func (f *fakeSQLStore) Query(_ context.Context, sql string, _ ...any) (SQLRows, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.Contains(sql, "FROM credentials") {
		rows := make([][]any, 0, len(f.creds))
		for p, v := range f.creds {
			rows = append(rows, []any{p, v})
		}
		return SQLRows{Columns: []string{"platform", "value"}, Values: rows}, nil
	}
	return SQLRows{}, nil
}

func (f *fakeSQLStore) Execute(_ context.Context, sql string, args ...any) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.Contains(sql, "DELETE FROM credentials") && len(args) >= 1 {
		delete(f.creds, SQLString(args[0]))
		return 1, nil
	}
	if strings.Contains(sql, "INSERT OR REPLACE INTO credentials") && len(args) >= 2 {
		f.creds[SQLString(args[0])] = SQLString(args[1])
		return 1, nil
	}
	return 0, nil
}

func (f *fakeSQLStore) Transaction(context.Context, []SQLStatement) error { return nil }
func (f *fakeSQLStore) KVGet(_ context.Context, key string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.kv[key]
	return v, ok, nil
}
func (f *fakeSQLStore) KVSet(_ context.Context, key, value string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kv[key] = value
	return nil
}
func (f *fakeSQLStore) KVDelete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.kv, key)
	return nil
}
func (f *fakeSQLStore) SizeBytes() int64            { return 0 }
func (f *fakeSQLStore) Vacuum(context.Context) error { return nil }
func (f *fakeSQLStore) Close() error                 { return nil }

func TestSetPersistsAcrossInstances(t *testing.T) {
	store := newFakeSQLStore()
	creds := NewCredentials(store)
	if err := creds.Set("douyin", "sessionid=shared"); err != nil {
		t.Fatal(err)
	}
	if got, ok := NewCredentials(store).Lookup("douyin"); !ok || got != "sessionid=shared" {
		t.Fatalf("重载失败: %q/%v", got, ok)
	}
	if err := creds.Set("douyin", ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := NewCredentials(store).Lookup("douyin"); ok {
		t.Error("清除后重载不应仍有 cookie")
	}
}

func TestAnonymousOnlyAffectsLookup(t *testing.T) {
	store := newFakeSQLStore()
	store.creds["douyin"] = "sessionid=x"
	creds := NewCredentials(store)
	creds.SetAnonymous(true)
	if _, ok := creds.Lookup("douyin"); ok {
		t.Fatal("匿名模式 Lookup 应未命中")
	}
	if got, ok := creds.StoredLookup("douyin"); !ok || got != "sessionid=x" {
		t.Fatalf("展示读取应不受匿名影响: %q/%v", got, ok)
	}
}
