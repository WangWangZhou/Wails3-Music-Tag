//go:build darwin

package trash

import "os/exec"

// Move 交给 Finder 删除，等价于用户按 Cmd+Delete：进废纸篓，可还原。
// 参数通过 argv 传而不是拼进脚本字符串，避免文件名里的引号破坏脚本。
func Move(path string) error {
	script := `on run argv
tell application "Finder" to delete POSIX file (item 1 of argv)
end run`
	if err := exec.Command("osascript", "-e", script, path).Run(); err != nil {
		return ErrUnavailable
	}
	return nil
}
