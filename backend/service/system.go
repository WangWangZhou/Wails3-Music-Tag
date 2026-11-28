package service

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// SystemService 封装平台能力。
// 平台差异只允许出现在这里和 backend/platform，业务层不得出现 if 平台 分支。
type SystemService struct {
	// getApp 而不是保存 *application.App：服务必须先于 app 构造
	// （app 的 Options 里要列出服务），用取值函数可以避开循环依赖，
	// 也避免把一个内部 setter 暴露成前端可调用的方法。
	getApp func() *application.App
}

func NewSystemService(getApp func() *application.App) *SystemService {
	return &SystemService{getApp: getApp}
}

// 音频扩展名过滤器。Wails 会把 ";" 分隔的模式翻译成各平台原生写法。
const audioPattern = "*.mp3;*.flac;*.m4a;*.mp4;*.wav;*.aiff;*.aif;*.ogg;*.opus;*.ape;*.wma;*.aac"

// OpenFilesDialog 让用户选择音频文件。
// Android 上 Wails 会把文件复制到缓存目录再返回缓存路径，这是平台行为，不是缺陷。
func (s *SystemService) OpenFilesDialog() ([]string, error) {
	app := s.getApp()
	if app == nil {
		return nil, model.NewError(model.CodeInternal, "", "应用尚未初始化")
	}
	paths, err := app.Dialog.OpenFile().
		SetTitle("选择音频文件").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("音频文件", audioPattern).
		PromptForMultipleSelection()
	if err != nil {
		return nil, model.WrapError(model.CodeInternal, "", "打开文件对话框失败", err)
	}
	return paths, nil
}

// OpenFileWithFilter 选择单个任意类型文件，用于导入 LRC 或封面图。
// pattern 用 ";" 分隔，各平台实现会取自己认识的形式。
func (s *SystemService) OpenFileWithFilter(title, pattern string) (string, error) {
	app := s.getApp()
	if app == nil {
		return "", model.NewError(model.CodeInternal, "", "应用尚未初始化")
	}
	path, err := app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter(title, pattern).
		PromptForSingleSelection()
	if err != nil {
		return "", model.WrapError(model.CodeInternal, "", "打开文件对话框失败", err)
	}
	return path, nil
}

// SaveFileDialog 让用户选择保存位置。
// defaultName 是预填的文件名，导出封面与歌词时用它带上"艺术家 - 专辑"。
func (s *SystemService) SaveFileDialog(title, defaultName, pattern string) (string, error) {
	app := s.getApp()
	if app == nil {
		return "", model.NewError(model.CodeInternal, "", "应用尚未初始化")
	}
	path, err := app.Dialog.SaveFile().
		SetMessage(title).
		SetFilename(defaultName).
		AddFilter(title, pattern).
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return "", model.WrapError(model.CodeInternal, "", "打开保存对话框失败", err)
	}
	// 用户在对话框里没写扩展名时补上，否则导出的文件双击打不开。
	if path != "" && !strings.Contains(strings.ToLower(filepath.Base(path)), ".") {
		if ext := firstExt(pattern); ext != "" {
			path += ext
		}
	}
	return path, nil
}

// firstExt 从 "*.jpg;*.png" 里取第一个扩展名。
func firstExt(pattern string) string {
	p := strings.TrimSpace(strings.Split(pattern, ";")[0])
	p = strings.TrimPrefix(p, "*")
	return p
}

// OpenDirectoryDialog 选择文件夹并递归导入。
// Android 不提供目录选择，直接返回不支持 —— 前端应隐藏入口而不是弹窗后报错。
func (s *SystemService) OpenDirectoryDialog() (string, error) {
	if runtime.GOOS == "android" {
		return "", model.NewError(model.CodeUnsupported, "", "移动端不支持选择文件夹").
			WithHint("请改用“添加文件”，或通过系统分享把音乐发送到本应用")
	}
	app := s.getApp()
	if app == nil {
		return "", model.NewError(model.CodeInternal, "", "应用尚未初始化")
	}
	path, err := app.Dialog.OpenFile().
		SetTitle("选择音乐文件夹").
		CanChooseFiles(false).
		CanChooseDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return "", model.WrapError(model.CodeInternal, "", "打开文件夹对话框失败", err)
	}
	return path, nil
}

// RevealInFolder 在系统文件管理器里定位并选中该文件。
//
// 用户经常要"去文件夹里看看还有什么"，让他复制路径再自己粘贴
// 是把应用的活推给用户。这里只做定位，不做任何文件操作。
// OpenPath 用系统默认程序打开一个文件（"打开封面"走这里）。
func (s *SystemService) OpenPath(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return model.NewError(model.CodeInvalidInput, "", "路径为空")
	}
	if _, err := os.Stat(path); err != nil {
		return model.WrapError(model.CodeNotFound, path, "文件已不存在", err)
	}
	return openExternal(path)
}

func (s *SystemService) RevealInFolder(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return model.NewError(model.CodeInvalidInput, "", "路径为空")
	}
	if _, err := os.Stat(path); err != nil {
		return model.WrapError(model.CodeNotFound, path, "文件已不存在，可能被移动或删除", err)
	}

	switch runtime.GOOS {
	case "windows":
		// explorer 的 /select 必须和路径同处一个参数（"/select,C:\a.mp3"），
		// 分开传会被当成两个参数而只打开"文档"。
		if err := exec.Command("explorer.exe", "/select,"+path).Start(); err != nil {
			return model.WrapError(model.CodeInternal, path, "无法打开文件管理器", err)
		}
	case "darwin":
		if err := exec.Command("open", "-R", path).Run(); err != nil {
			return model.WrapError(model.CodeInternal, path, "无法打开访达", err)
		}
	case "android":
		return model.NewError(model.CodeUnsupported, "", "移动端不支持打开文件目录")
	default:
		if err := exec.Command("xdg-open", filepath.Dir(path)).Run(); err != nil {
			return model.WrapError(model.CodeInternal, path, "无法打开文件管理器", err)
		}
	}
	return nil
}
