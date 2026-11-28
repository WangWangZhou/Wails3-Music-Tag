//go:build android

package trash

// Move 在 Android 上不可用：应用通过 SAF 只拿到文件描述符，
// 系统没有回收站这个概念，删除就是永久删除。
// 因此移动端必须让用户自己确认，不能静默走永久删除。
func Move(string) error { return ErrUnsupported }
