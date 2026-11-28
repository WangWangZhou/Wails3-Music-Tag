//go:build !windows && !darwin && !linux && !android

package trash

// Move 在未适配的平台上直接拒绝，避免出现"以为进了回收站、
// 其实已经永久删除"的最坏情况。
func Move(string) error { return ErrUnsupported }
