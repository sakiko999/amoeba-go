//go:build release

// release 构建内嵌的 native 库(sqlite 插件的 Sqlitecore.dll)。mygo 的 ffi 在
// packaged 构建里只认「环境变量 → resources → exe 同目录」且不下载
// (mygo_nodownload),单文件发布没有 exe 旁的 dll,只能内嵌后启动时解包到缓存,
// 再经 MYGO_NATIVE_<NAME> 指给 ffi。文件由 scripts/fetch-native.ts 在编译前下载。

package main

import (
	"embed"
	"io/fs"
)

//go:embed all:tmp/native
var nativeFiles embed.FS

// nativeEntries 内嵌的 native 库(文件名 → 内容)。
func nativeEntries() (fs.FS, bool) {
	sub, err := fs.Sub(nativeFiles, "tmp/native")
	return sub, err == nil
}
