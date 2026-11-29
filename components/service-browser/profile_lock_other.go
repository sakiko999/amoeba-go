//go:build !windows

package browser

import "os"

func tryLockProfile(*os.File) error { return nil }

func unlockProfile(*os.File) error { return nil }
