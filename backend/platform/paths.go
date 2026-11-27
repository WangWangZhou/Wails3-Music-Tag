package platform

import (
	"os"
	"path/filepath"
)

const (
	// ProductName 是展示名，用于窗口标题与关于页。
	ProductName = "Melotag"
	// AppDirName 是磁盘目录名，刻意使用小写，避免 Linux 与 Windows 大小写敏感差异。
	AppDirName = "melotag"
)

// Paths 是应用在磁盘上的三类目录。
type Paths struct {
	Data  string
	Log   string
	Cache string
}

// ResolvePaths 依据操作系统约定解析目录：
// Windows 使用 %AppData%\melotag，Linux 使用 ~/.config/melotag，缓存目录与配置目录分离。
// Android 无法使用用户级目录，将在移动端适配阶段以构建标签提供独立实现。
func ResolvePaths() (Paths, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, err
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return Paths{}, err
	}

	data := filepath.Join(configDir, AppDirName)
	return Paths{
		Data:  data,
		Log:   filepath.Join(data, "logs"),
		Cache: filepath.Join(cacheDir, AppDirName),
	}, nil
}

// Ensure 创建目录，重复调用安全。
func (p Paths) Ensure() error {
	for _, dir := range []string{p.Data, p.Log, p.Cache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}
