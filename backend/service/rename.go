package service

import (
	"log/slog"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/rename"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// RenameService 负责文件名与标签之间的双向转换。
//
// 与 TagService 的边界：这里只改文件名或只改内存字段，
// 绝不直接写盘。需要落盘时由前端再调 SaveTracks，
// 保证"写盘只有一条路"这条约束不被 M3 打破。
type RenameService struct {
	store  *library.Store
	tasks  *task.Manager
	logger *slog.Logger
}

func NewRenameService(store *library.Store, tasks *task.Manager, logger *slog.Logger) *RenameService {
	return &RenameService{store: store, tasks: tasks, logger: logger}
}

// GetPlaceholders 返回占位符清单，避免前端再抄一份导致两边不一致。
func (s *RenameService) GetPlaceholders() []model.Placeholder {
	return rename.PlaceholderList()
}

// CheckTemplate 校验模板并给出一条样例。输入过程中调用，必须是纯计算。
func (s *RenameService) CheckTemplate(template string) *model.TemplateCheck {
	out := rename.Check(template)
	return &out
}

// PreviewRename 返回改名预演，不修改文件。
func (s *RenameService) PreviewRename(req model.RenameRequest) ([]model.RenamePreview, error) {
	return s.store.PreviewRename(req)
}

// ApplyRename 执行改名，返回逐条结果。
func (s *RenameService) ApplyRename(req model.RenameRequest) (*model.RenameReport, error) {
	if len(req.IDs) == 0 {
		return nil, model.NewError(model.CodeInvalidInput, "", "没有选中任何曲目")
	}
	h, err := s.tasks.Begin(task.KindRename, len(req.IDs))
	if err != nil {
		return nil, busyError(err)
	}

	report := s.store.ApplyRename(h.Context(), req, h)
	status := model.TaskStatusDone
	if h.Context().Err() != nil {
		status = model.TaskStatusCancelled
	}
	h.Finish(status, "")

	if s.logger != nil {
		s.logger.Info("批量重命名完成", "renamed", report.Renamed, "failed", len(report.Errors), "skipped", len(report.Skipped))
	}
	return &report, nil
}

// RenameDirect 按用户输入的名字直接改名，供表格行内编辑使用。
//
// 仍然复用 ApplyRename：预览与执行必须是同一份实现，
// 否则会出现"界面上看到的名字"和"实际写进磁盘的名字"不一致。
// 连带改名的开关在这里强制打开——行内改名只改一首歌，
// 留下孤立的同名 .lrc 比多改一个文件更麻烦。
func (s *RenameService) RenameDirect(req model.RenameRequest) (*model.RenameReport, error) {
	if len(req.IDs) == 0 {
		return nil, model.NewError(model.CodeInvalidInput, "", "没有选中任何曲目")
	}
	if len(req.Names) == 0 {
		return nil, model.NewError(model.CodeInvalidInput, "", "没有提供新文件名")
	}
	req.Mode = model.RenameDirect
	req.FollowFiles = true
	return s.ApplyRename(req)
}

// PreviewParse 从文件名反解标签，不修改任何数据。
func (s *RenameService) PreviewParse(req model.RenameRequest) ([]model.ParsePreview, error) {
	return s.store.PreviewParse(req)
}

// ApplyParse 把反解结果写回内存。用户确认后仍需调用 SaveTracks 才落盘。
func (s *RenameService) ApplyParse(req model.RenameRequest) (*model.BatchResult, error) {
	return s.store.ApplyParse(req)
}
