// 跨宿主的载具 profile 互斥锁:WebView2 user data folder 同一时刻只能被一个
// 载具进程使用。dev 与正式宿主会共享 profile,必须靠操作系统文件锁互斥。

package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const profileLockPoll = 100 * time.Millisecond

var errProfileLocked = errors.New("browser: profile 已被另一个宿主占用")

type profileLock struct {
	file *os.File
}

func acquireProfileLock(ctx context.Context, profileDir string) (*profileLock, error) {
	path := filepath.Join(profileDir, ".amoeba-profile.lock")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	ticker := time.NewTicker(profileLockPoll)
	defer ticker.Stop()
	for {
		err := tryLockProfile(file)
		if err == nil {
			return &profileLock{file: file}, nil
		}
		if !isProfileLocked(err) {
			file.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
			file.Close()
			return nil, fmt.Errorf("%w: %v", errProfileLocked, ctx.Err())
		case <-ticker.C:
		}
	}
}

func (l *profileLock) release() {
	if l == nil || l.file == nil {
		return
	}
	_ = unlockProfile(l.file)
	_ = l.file.Close()
}

func isProfileLocked(err error) bool {
	return errors.Is(err, os.ErrPermission) || strings.Contains(err.Error(), "locked a portion of the file")
}
