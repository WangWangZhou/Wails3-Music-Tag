// Package trash 把文件移入系统回收站。
//
// 删除音乐文件是本工具里唯一可能造成不可逆损失的操作，所以这里只提供
// "可撤销"的删除路径。永久删除由调用方在用户二次确认后直接用 os.Remove
// 完成，不进这个包——少一个入口就少一次误删的机会。
package trash

import "errors"

var (
	// ErrUnavailable 表示回收站调用失败：可能是桌面环境缺失，
	// 也可能是文件被占用、路径不可写。调用方应询问用户是否永久删除。
	ErrUnavailable = errors.New("无法移入回收站")

	// ErrUnsupported 表示当前平台没有回收站概念（例如 Android）。
	ErrUnsupported = errors.New("当前平台不支持回收站")
)
