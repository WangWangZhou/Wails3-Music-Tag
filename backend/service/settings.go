package service

import (
	"log/slog"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/settings"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// SettingsService 暴露设置的读写。
//
// 唯一的写入口是 UpdateSettings：前端只提交改过的项（局部补丁），
// 后端合并、校验、落盘后返回全量设置，前端以返回值覆盖本地状态。
// 这样就不存在"前端拼错了合并逻辑导致某个分组被清空"这类问题。
type SettingsService struct {
	mgr    *settings.Manager
	emit   task.Emitter
	logger *slog.Logger
}

func NewSettingsService(mgr *settings.Manager, emit task.Emitter, logger *slog.Logger) *SettingsService {
	return &SettingsService{mgr: mgr, emit: emit, logger: logger}
}

// GetSettings 返回当前生效的全量设置。
func (s *SettingsService) GetSettings() (*model.Settings, error) {
	out := s.mgr.Get()
	return &out, nil
}

// UpdateSettings 应用局部补丁。patch 只包含需要修改的键，
// 嵌套分组会做深合并，未提交的字段保持原值。
func (s *SettingsService) UpdateSettings(patch map[string]any) (*model.Settings, error) {
	next, err := s.mgr.Update(patch)
	if err != nil {
		return nil, err
	}
	s.emitChanged(next)
	return &next, nil
}

// ResetSettings 恢复默认值。group 为空表示全部重置。
func (s *SettingsService) ResetSettings(group string) (*model.Settings, error) {
	next, err := s.mgr.Reset(group)
	if err != nil {
		return nil, err
	}
	s.emitChanged(next)
	return &next, nil
}

// GetSettingsPath 返回配置文件路径，设置页需要展示"配置文件在哪"。
func (s *SettingsService) GetSettingsPath() string {
	return s.mgr.Path()
}

func (s *SettingsService) emitChanged(next model.Settings) {
	if s.emit != nil {
		s.emit("settings:changed", next)
	}
	if s.logger != nil {
		s.logger.Info("设置已更新", "locale", next.UI.Locale, "theme", next.UI.Theme)
	}
}
