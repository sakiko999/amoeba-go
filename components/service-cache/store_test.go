package cache

import (
	"context"
	"path/filepath"
	"testing"

	"mygo-host/components/service-storage"
	"mygo-host/platform"
)

func openTestCache(t *testing.T) (*storage.DB, *Store, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "storage.db")
	db, _, err := storage.NewService(dbPath, t.Logf)
	if err != nil {
		t.Fatalf("storage.NewService: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	st, comp, err := NewService(db, t.Logf)
	if err != nil {
		t.Fatalf("cache.NewService: %v", err)
	}
	if comp.Manifest().ID != "cache" {
		t.Fatalf("manifest ID = %q, want cache", comp.Manifest().ID)
	}
	return db, st, dbPath
}

func TestStoreCRUDTTLEntityCleanupAndReopen(t *testing.T) {
	db, st, dbPath := openTestCache(t)
	nowMs := int64(1_000_000)
	st.now = func() int64 { return nowMs }
	ctx := context.Background()

	if err := st.Set(ctx, platform.CacheEntry{
		Key:       "sub:social:weibo:1001",
		Scope:     platform.CacheScopeFeed,
		Platform:  "weibo",
		EntityKey: "weibo:1001",
		Payload:   []byte(`{"items":["a"]}`),
		FetchedAt: nowMs,
		ExpiresAt: nowMs + 60_000,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.Set(ctx, platform.CacheEntry{
		Key:       "social:detail:weibo:999",
		Scope:     platform.CacheScopeDetail,
		Platform:  "weibo",
		EntityKey: "weibo:1001",
		Payload:   []byte(`{"content":"full"}`),
		FetchedAt: nowMs,
		ExpiresAt: nowMs + 600_000,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.Set(ctx, platform.CacheEntry{
		Key:       "kv:tmdb/movie/1",
		Scope:     platform.CacheScopeKV,
		Payload:   []byte(`{"title":"demo"}`),
		FetchedAt: nowMs,
		ExpiresAt: nowMs + 600_000,
	}); err != nil {
		t.Fatal(err)
	}

	got, ok, err := st.Get(ctx, "sub:social:weibo:1001")
	if err != nil || !ok || string(got.Payload) != `{"items":["a"]}` {
		t.Fatalf("Get = (%+v, %v, %v)", got, ok, err)
	}

	stats, err := st.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalEntries != 3 || stats.FeedEntries != 1 || stats.DetailEntries != 1 || stats.KVEntries != 1 || stats.SizeBytes <= 0 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	nowMs += 120_000
	if _, ok, err := st.Get(ctx, "sub:social:weibo:1001"); err != nil || ok {
		t.Fatalf("expected expired feed entry miss, got ok=%v err=%v", ok, err)
	}
	pruned, err := st.PruneExpired(ctx)
	if err != nil || pruned != 1 {
		t.Fatalf("PruneExpired = (%d, %v), want 1", pruned, err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db2, _, err := storage.NewService(dbPath, t.Logf)
	if err != nil {
		t.Fatalf("reopen storage: %v", err)
	}
	defer func() { _ = db2.Close() }()
	st2, _, err := NewService(db2, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	st2.now = func() int64 { return nowMs }

	if _, ok, err := st2.Get(ctx, "social:detail:weibo:999"); err != nil || !ok {
		t.Fatalf("expected persisted detail after reopen, got ok=%v err=%v", ok, err)
	}

	deleted, err := st2.DeleteByEntity(ctx, "weibo:1001")
	if err != nil || deleted != 1 {
		t.Fatalf("DeleteByEntity = (%d, %v), want 1", deleted, err)
	}

	cleared, err := st2.Clear(ctx)
	if err != nil || cleared != 1 {
		t.Fatalf("Clear = (%d, %v), want 1", cleared, err)
	}
	finalStats, err := st2.Stats(ctx)
	if err != nil || finalStats.TotalEntries != 0 || finalStats.SizeBytes != 0 {
		t.Fatalf("finalStats = %+v, err=%v", finalStats, err)
	}
}
