package service

import (
	"log/slog"
	"runtime"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/platform"
)

// AppService 提供应用级信息，是前端启动自检与关于页的入口。
// 绑定层只负责把 core 与 platform 的能力翻译成前端可消费的 DTO。
type AppService struct {
	paths  platform.Paths
	logger *slog.Logger
}

func NewAppService(paths platform.Paths, logger *slog.Logger) *AppService {
	return &AppService{paths: paths, logger: logger}
}

// GetAppInfo 返回版本、平台与目录信息。
func (s *AppService) GetAppInfo() (*model.AppInfo, error) {
	return &model.AppInfo{
		Version:  model.Version,
		Product:  platform.ProductName,
		Platform: runtime.GOOS,
		Arch:     runtime.GOARCH,
		Paths: model.RuntimePaths{
			Data:  s.paths.Data,
			Log:   s.paths.Log,
			Cache: s.paths.Cache,
		},
	}, nil
}

// Ping 供前端启动自检使用，确认绑定链路可用。
func (s *AppService) Ping() string {
	s.logger.Info("前端自检通过")
	return "pong"
}
