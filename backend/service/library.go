package service

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/platform/trash"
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

	// 扫描只做了格式嗅探，标签还是空的。不在这里补齐的话，列表里标题/艺术家/
	// 专辑这些列全是「—」，用户必须逐行点开才看得到，关键词搜索也只能命中文件名。
	//
	// 必须另起一个任务而不是复用 h：
	//  1. 进度条总数要按"待读标签数"算，塞进扫描任务会把百分比算错；
	//  2. h.Finish 已经 cancel 了它的 Context，拿它去读盘会立刻返回取消。
	// 已有同种任务在跑（比如用户刚点了标签列排序）时 Begin 返回 ErrBusy，
	// 直接跳过即可——那个任务本来就会把标签读完。
	if pending := s.store.PendingTags(); pending > 0 {
		if th, terr := s.tasks.Begin(task.KindTags, pending); terr == nil {
			s.store.LoadAllTags(th.Context(), th)
			th.Finish(model.TaskStatusDone, "")
		}
	}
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

// DeleteFiles 删除磁盘文件并把成功的条目移出列表。
//
// permanent 为假时走系统回收站，这是唯一"可撤销"的路径，也是界面的默认值。
// 回收站不可用时只标记 TrashUnavailable，不擅自改成永久删除——
// 用户的原始意图可能是"先留着，回头还能找回来"。
func (s *LibraryService) DeleteFiles(ids []string, permanent bool) (*model.DeleteReport, error) {
	if len(ids) == 0 {
		return nil, model.NewError(model.CodeInvalidInput, "", "没有选中任何曲目")
	}
	report := &model.DeleteReport{Errors: []model.SaveItemError{}}
	removed := make([]string, 0, len(ids))

	for _, id := range ids {
		track, ok := s.store.Get(id)
		if !ok {
			report.Failed++
			report.Errors = append(report.Errors, model.SaveItemError{
				ID: id, Code: model.CodeNotFound, Reason: "曲目已不在列表中",
			})
			continue
		}

		if err := s.deleteOne(track.Path, permanent); err != nil {
			var appErr *model.AppError
			if errors.As(err, &appErr) && appErr.Code == model.CodeUnsupported {
				report.TrashUnavailable = true
			}
			report.Failed++
			report.Errors = append(report.Errors, model.SaveItemError{
				ID: track.ID, Path: track.Path, Code: codeOf(err), Reason: reasonOf(err),
			})
			continue
		}

		if permanent {
			report.Deleted++
		} else {
			report.Trashed++
		}
		removed = append(removed, id)
	}

	// 磁盘上已经删掉的条目必须从列表里清掉：留着会让用户对着
	// 一个不存在的文件继续编辑，保存时才收到"文件已不存在"。
	if len(removed) > 0 {
		s.store.Remove(removed)
	}
	if s.logger != nil {
		s.logger.Info("删除文件", "trashed", report.Trashed, "deleted", report.Deleted, "failed", report.Failed)
	}
	return report, nil
}

// deleteOne 删除单个文件。文件本来就不存在时视为成功：
// 用户要的结果是"它别在这儿了"，报错只会让他卡在一个无解的提示上。
func (s *LibraryService) deleteOne(path string, permanent bool) error {
	if permanent {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			if errors.Is(err, os.ErrPermission) {
				return model.WrapError(model.CodePermission, path, "没有删除权限，文件可能被占用或只读", err)
			}
			return model.WrapError(model.CodeInternal, path, "删除文件失败", err)
		}
		return nil
	}

	err := trash.Move(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, trash.ErrUnsupported):
		return model.WrapError(model.CodeUnsupported, path, "当前平台不支持回收站", err)
	case errors.Is(err, os.ErrNotExist):
		return nil
	default:
		return model.WrapError(model.CodeUnsupported, path, "无法移入回收站", err)
	}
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

// codeOf / reasonOf 把内部错误压成前端可直接展示的一对字段。
// 保留 AppError 的 Code 是为了让界面能区分"回收站不可用（可询问改用永久删除）"
// 和"真的删失败了"这两种完全不同的后续动作。
func codeOf(err error) string {
	var appErr *model.AppError
	if errors.As(err, &appErr) && appErr.Code != "" {
		return appErr.Code
	}
	return model.CodeInternal
}

func reasonOf(err error) string {
	var appErr *model.AppError
	if errors.As(err, &appErr) && appErr.Reason != "" {
		return appErr.Reason
	}
	return err.Error()
}
