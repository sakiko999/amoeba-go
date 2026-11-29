// Windows profile 锁实现:LockFileEx 允许冲突时立即返回,便于带 ctx 重试。

package browser

import (
	"os"

	"golang.org/x/sys/windows"
)

const profileLockAllBytes = ^uint32(0)

func tryLockProfile(file *os.File) error {
	var overlapped windows.Overlapped
	return windows.LockFileEx(
		windows.Handle(file.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0,
		profileLockAllBytes,
		profileLockAllBytes,
		&overlapped,
	)
}

func unlockProfile(file *os.File) error {
	var overlapped windows.Overlapped
	return windows.UnlockFileEx(
		windows.Handle(file.Fd()),
		0,
		profileLockAllBytes,
		profileLockAllBytes,
		&overlapped,
	)
}
