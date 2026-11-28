//go:build windows

package trash

import (
	"syscall"
	"unsafe"
)

var (
	shell32              = syscall.NewLazyDLL("shell32.dll")
	procSHFileOperationW = shell32.NewProc("SHFileOperationW")
)

// shFileOpStruct 对应 Win32 的 SHFILEOPSTRUCTW。
// 字段顺序与对齐必须严格一致，否则 SHFileOperation 只会返回一个
// 含糊的 0x7C（参数错误），排查起来非常费时间。
type shFileOpStruct struct {
	hwnd                 uintptr
	wFunc                uint32
	from                 *uint16
	to                   *uint16
	flags                uint16
	anyOperationsAborted int32
	nameMappings         uintptr
	progressTitle        *uint16
}

const (
	foDelete     = 0x0003
	fofSilent    = 0x0004
	fofNoConfirm = 0x0010
	// fofAllowUndo 是关键：没有它 SHFileOperation 会直接永久删除。
	fofAllowUndo = 0x0040
	fofNoErrorUI = 0x0400
)

// Move 把单个文件移入回收站，等价于资源管理器里的删除。
func Move(path string) error {
	from, err := syscall.UTF16FromString(path)
	if err != nil {
		return ErrUnavailable
	}
	// from 必须是双 null 结尾的路径列表，否则会把内存里的乱七八糟
	// 当成第二个文件继续删。
	from = append(from, 0)

	op := shFileOpStruct{
		wFunc: foDelete,
		from:  &from[0],
		flags: fofAllowUndo | fofNoConfirm | fofSilent | fofNoErrorUI,
	}
	ret, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	if ret != 0 || op.anyOperationsAborted != 0 {
		return ErrUnavailable
	}
	return nil
}
