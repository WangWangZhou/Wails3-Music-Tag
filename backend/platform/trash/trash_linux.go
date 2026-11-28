//go:build linux

package trash

import "os/exec"

// Move 优先用 gio（GNOME 系默认自带），退回 trash-cli 的 trash-put。
// 两者都没有时返回 ErrUnavailable，由调用方询问是否永久删除：
// 自己搬到 ~/.local/share/Trash 需要处理 .trashinfo 与跨挂载点，
// 出错时反而会留下半删除的烂摊子。
func Move(path string) error {
	candidates := [][]string{
		{"gio", "trash", "--", path},
		{"trash-put", "--", path},
	}
	for _, cmd := range candidates {
		if _, err := exec.LookPath(cmd[0]); err != nil {
			continue
		}
		if err := exec.Command(cmd[0], cmd[1:]...).Run(); err == nil {
			return nil
		}
	}
	return ErrUnavailable
}
