package service

import (
	"os/exec"
	"runtime"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// openExternal 用系统默认程序打开一个文件。
//
// 用 Start 而不是 Run：看图软件会一直开着窗口，
// 等它退出会把调用方（进而整个界面）卡住。
func openExternal(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		// start 会把第一个带引号的参数当成窗口标题，
		// 必须显式给一个空标题，否则路径带空格时会开出空窗口。
		cmd = exec.Command("cmd", "/c", "start", "", path)
	case "darwin":
		cmd = exec.Command("open", path)
	case "linux":
		cmd = exec.Command("xdg-open", path)
	default:
		return model.NewError(model.CodeUnsupportedFormat, runtime.GOOS, "当前系统不支持打开外部程序")
	}
	return cmd.Start()
}
