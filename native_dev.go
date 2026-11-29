//go:build !release

// 开发构建不内嵌 native 库:ffi 会从 .mygo/native 或用户缓存按需下载
// (go run / go test 的常规路径),无需解包。

package main

import "io/fs"

func nativeEntries() (fs.FS, bool) { return nil, false }
