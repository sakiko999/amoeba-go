package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAcquireProfileLockConflict(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "douyin")
	if err := os.MkdirAll(profile, 0o755); err != nil {
		t.Fatal(err)
	}
	first, err := acquireProfileLock(context.Background(), profile)
	if err != nil {
		t.Fatal(err)
	}
	defer first.release()

	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	_, err = acquireProfileLock(ctx, profile)
	if err == nil {
		t.Fatal("冲突时不应取得 profile 锁")
	}
	if !errors.Is(err, errProfileLocked) {
		t.Fatalf("err = %v, want errProfileLocked", err)
	}
}
