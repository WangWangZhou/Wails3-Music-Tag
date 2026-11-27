//go:build !windows

package diskfree

import "golang.org/x/sys/unix"

// Free 返回 path 所在文件系统对当前用户可用的字节数。
//
// 用 Bavail 而不是 Bfree：Bfree 包含只有 root 能用的保留块，
// 拿它判断"够不够写"会让普通用户在还差几百 MB 时就被拒绝。
func Free(path string) (int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}
