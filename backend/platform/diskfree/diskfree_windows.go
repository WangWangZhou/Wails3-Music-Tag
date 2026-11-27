//go:build windows

// Package diskfree 查询目录所在卷的可用空间。
//
// 单独成包是因为历史快照的"磁盘不足"保护必须在写之前判断，
// 而 Go 标准库没有跨平台实现：Windows 走 GetDiskFreeSpaceEx，
// Unix 走 statfs。两套实现分别放在带构建标签的文件里。
package diskfree

import "golang.org/x/sys/windows"

// Free 返回 path 所在卷对当前用户可用的字节数。
func Free(path string) (int64, error) {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var freeToCaller, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &freeToCaller, &total, &totalFree); err != nil {
		return 0, err
	}
	if freeToCaller > 1<<62 {
		// 配额异常时不要返回一个荒谬的大数，宁可让调用方走"未知"分支。
		return 0, nil
	}
	return int64(freeToCaller), nil
}
