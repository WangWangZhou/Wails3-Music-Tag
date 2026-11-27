package service

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// LibraryService 是曲库对外的唯一入口。
// 绑定层只做三件事：参数校验、把 core 结果投影成 DTO、把错误转成 AppError。
type LibraryService struct {
	store  *library.Store
	tasks  *task.Manager
	logger *slog.Logger

	// 首次查询说明前端已经跑起来了。这条日志是排查"白屏但进程还在"的
	// 第一手证据：有它说明 JS 正常执行且绑定通了，没有就说明卡在前端。
	firstList sync.Once
}

func NewLibraryService(store *library.Store, tasks *task.Manager, logger *slog.Logger) *LibraryService {
	return &LibraryService{store: store, tasks: tasks, logger: logger}
}

// ImportPaths 扫描并导入路径。
//
// 方法本身同步返回扫描汇总，但它注册成了一个可取消的任务：
// 进度通过 task:progress 事件推送，用户可以在界面上取消。
// 对前端而言这就是一次普通的异步调用，不会阻塞渲染。
func (s *LibraryService) ImportPaths(req model.ImportRequest) (*model.ScanReport, error) {
	h, err := s.tasks.Begin(task.KindScan, 0)
	if err != nil {
		return nil, busyError(err)
	}

	report, scanErr := s.store.Import(h.Context(), req, h)
	switch {
	case errors.Is(scanErr, context.Canceled):
		h.Finish(model.TaskStatusCancelled, "")
		return nil, model.NewError(model.CodeCancelled, "", "扫描已取消")
	case scanErr != nil:
		h.Finish(model.TaskStatusFailed, scanErr.Error())
		return nil, scanErr
	}

	h.Finish(model.TaskStatusDone, "")
	report.TaskID = h.ID()
	return &report, nil
}

// ListTracks 返回一页曲目。
//
// 排序字段一旦依赖音频属性（时长 / 码率 / 采样率），就先补齐所有未探测的条目。
// 这是"点了排序却看不出顺序"的唯一根治办法：不补探测，未解析的行只能排在末尾，
// 用户会以为排序坏了。补探测结果会写入缓存，第二次打开同一目录时几乎瞬时完成。
func (s *LibraryService) ListTracks(q model.ListQuery) (*model.ListResult, error) {
	s.firstList.Do(func() {
		stats := s.store.Stats()
		s.logger.Info("前端已就绪", "tracks", stats.Total)
	})

	didProbe := false
	if model.SortField(q.SortBy).RequiresProbe() {
		if pending := s.store.PendingProbe(); pending > 0 {
			h, err := s.tasks.Begin(task.KindProbe, pending)
			if err == nil {
				didProbe = true
				_, _, probeErr := s.store.ProbeAll(h.Context(), h)
				if probeErr != nil && !errors.Is(probeErr, context.Canceled) {
					h.Finish(model.TaskStatusFailed, probeErr.Error())
				} else {
					h.Finish(model.TaskStatusDone, "")
				}
			}
			// 已有探测在跑时不排队等待，直接返回当前结果：
			// 未探测的行排在末尾，等事件到达后前端自行刷新。
		}
	}

	// 标签类排序同理：标题/年份/风格这些列在没打开过详情的行上
	// 全是空值，不先补齐就读不出正确顺序。
	didLoadTags := false
	if model.SortField(q.SortBy).RequiresTags() {
		if pending := s.store.PendingTags(); pending > 0 {
			h, err := s.tasks.Begin(task.KindTags, pending)
			if err == nil {
				didLoadTags = true
				s.store.LoadAllTags(h.Context(), h)
				h.Finish(model.TaskStatusDone, "")
			}
		}
	}

	res := s.store.Query(q)
	res.Probing = didProbe || didLoadTags
	return &res, nil
}

// GetTrack 返回单条详情，首次访问时补做属性探测与标签读取。
func (s *LibraryService) GetTrack(id string) (*model.TrackDetail, error) {
	return s.store.Detail(id)
}

// RemoveTracks 只把曲目移出列表，不删除磁盘文件。
func (s *LibraryService) RemoveTracks(ids []string) (int, error) {
	return s.store.Remove(ids), nil
}

// ClearLibrary 清空列表，同样不动磁盘。
func (s *LibraryService) ClearLibrary() error {
	s.store.Clear()
	return nil
}

// ReloadTracks 丢弃内存中的标签缓存，下次访问时重新读盘。
func (s *LibraryService) ReloadTracks(ids []string) error {
	s.store.ReloadTags(ids)
	return nil
}

// GetStats 返回顶栏统计。
func (s *LibraryService) GetStats() (*model.LibraryStats, error) {
	st := s.store.Stats()
	return &st, nil
}

func busyError(err error) error {
	var busy *task.ErrBusy
	if errors.As(err, &busy) {
		return model.NewError(model.CodeConflict, busy.TaskID, "同类任务正在进行").
			WithHint("请等待当前任务结束，或先取消它")
	}
	return err
}
