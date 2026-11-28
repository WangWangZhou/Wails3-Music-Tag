package service

import (
	"context"
	"errors"
	"log/slog"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/tag"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// TagService 负责标签的读取与写入。
//
// 关键约束：编辑只改内存，写盘只有一个出口 SaveTracks。
// 这样"未知帧保留"只需在写入层实现一次，也不会出现半写状态。
type TagService struct {
	store  *library.Store
	tasks  *task.Manager
	logger *slog.Logger
}

func NewTagService(store *library.Store, tasks *task.Manager, logger *slog.Logger) *TagService {
	return &TagService{store: store, tasks: tasks, logger: logger}
}

// GetTags 返回单条完整标签，等同 GetTrack，单独暴露是为了让前端语义清晰。
func (s *TagService) GetTags(id string) (*model.TrackDetail, error) {
	return s.store.Detail(id)
}

// SetFields 批量把补丁应用到内存。ids 只有一个时就是单文件编辑。
//
// 多选时先并发预读标签：ApplyPatch 内部是同步读盘的，
// 直接循环 500 条会变成 500 次串行 IO 且没有进度，界面会静默卡住。
func (s *TagService) SetFields(ids []string, patch model.FieldPatch) (*model.BatchResult, error) {
	if len(ids) == 0 {
		return nil, model.NewError(model.CodeInvalidInput, "", "没有选中任何曲目")
	}
	if len(ids) > 1 {
		s.loadTags(ids)
	}

	res := &model.BatchResult{Items: make([]model.Track, 0, len(ids)), Skipped: []model.SkipItem{}}
	for _, id := range ids {
		_, dirty, err := s.store.ApplyPatch(id, patch)
		if err != nil {
			res.Skipped = append(res.Skipped, skipOf(id, err))
			continue
		}
		res.Items = append(res.Items, trackOf(s.store, id))
		if dirty {
			res.DirtyCount++
		}
	}
	return res, nil
}

// loadTags 尽力而为地预读，失败不阻断编辑：
// 读不出来的条目会在 ApplyPatch 里再次失败并进入 Skipped，用户仍能看到完整结果。
func (s *TagService) loadTags(ids []string) {
	h, err := s.tasks.Begin(task.KindTags, len(ids))
	if err != nil {
		// 已有读标签任务在跑，直接等它是没有意义的（绑定调用是同步的），
		// 退回逐条读取，慢一点但不影响正确性。
		return
	}
	defer h.Finish(model.TaskStatusDone, "")
	s.store.LoadTags(h.Context(), ids, h)
}

// ClearFields 显式清空指定字段。
// 与 SetFields 分开是刻意的：清空必须是明确的动作，
// 绝不能靠"传空串"隐式发生。
func (s *TagService) ClearFields(ids []string, fields []string) (*model.BatchResult, error) {
	patch, err := emptyPatch(fields)
	if err != nil {
		return nil, err
	}
	return s.SetFields(ids, patch)
}

// clearableFields 是"清除标签"覆盖的字段全集。
// 封面与歌词刻意不在其中：它们在写入层是独立的两项，传 nil 就不会被碰，
// 用户清标签时不该顺手丢掉封面和图吧。
var clearableFields = []string{
	"title", "artist", "album", "albumArtist", "composer", "lyricist",
	"genre", "comment", "year", "trackNumber", "trackTotal",
	"discNumber", "discTotal",
}

// ClearTags 清空全部文本与编号字段，保留封面与歌词。
//
// 字段清单放在后端而不是让前端传：前端漏一个字段，界面上完全看不出来，
// 用户只会发现"怎么清都还留着流派"。
func (s *TagService) ClearTags(ids []string) (*model.BatchResult, error) {
	return s.ClearFields(ids, clearableFields)
}

// PreviewSave 在真正写盘前告诉用户会发生什么。
// 前端应当先展示这份结果，再让用户确认。
func (s *TagService) PreviewSave(ids []string) (*model.PreviewSave, error) {
	out := &model.PreviewSave{WillWrite: []model.Track{}, Skipped: []model.SkipItem{}}
	for _, id := range ids {
		track, ok := s.store.Get(id)
		if !ok {
			out.Skipped = append(out.Skipped, model.SkipItem{ID: id, Reason: "曲目已不在列表中"})
			continue
		}
		if !track.Dirty {
			out.Skipped = append(out.Skipped, model.SkipItem{ID: id, Path: track.Path, Reason: "没有改动"})
			continue
		}
		if cap := tag.CapabilitiesOf(track.Format); !cap.Writable {
			out.Skipped = append(out.Skipped, model.SkipItem{ID: id, Path: track.Path, Reason: cap.Reason})
			continue
		}
		// 只读与占用必须在预检里暴露，否则用户确认"写入 100 条"之后
		// 才会在进度条中途收获一堆失败。
		if err := s.store.Writable(id); err != nil {
			reason := err.Error()
			var appErr *model.AppError
			if errors.As(err, &appErr) {
				reason = appErr.Reason
			}
			out.Skipped = append(out.Skipped, model.SkipItem{ID: id, Path: track.Path, Reason: reason})
			continue
		}
		out.WillWrite = append(out.WillWrite, track)
	}
	return out, nil
}

// SaveTracks 批量写盘。失败不中断，返回逐条原因。
func (s *TagService) SaveTracks(ids []string, opts model.SaveOptions) (*model.SaveReport, error) {
	if len(ids) == 0 {
		return nil, model.NewError(model.CodeInvalidInput, "", "没有要保存的曲目")
	}
	h, err := s.tasks.Begin(task.KindSave, len(ids))
	if err != nil {
		return nil, busyError(err)
	}

	report := s.store.SaveMany(h.Context(), ids, opts, h)
	if errors.Is(h.Context().Err(), context.Canceled) {
		h.Finish(model.TaskStatusCancelled, "")
	} else if report.Failed > 0 {
		h.Finish(model.TaskStatusDone, "")
	} else {
		h.Finish(model.TaskStatusDone, "")
	}
	return &report, nil
}

func trackOf(store *library.Store, id string) model.Track {
	t, _ := store.Get(id)
	return t
}

func skipOf(id string, err error) model.SkipItem {
	item := model.SkipItem{ID: id, Reason: err.Error()}
	var appErr *model.AppError
	if errors.As(err, &appErr) {
		item.Reason = appErr.Reason
	}
	return item
}

// emptyPatch 把字段名列表翻译成"全部置空"的补丁。
func emptyPatch(fields []string) (model.FieldPatch, error) {
	empty := ""
	zero := 0
	var p model.FieldPatch
	for _, f := range fields {
		switch f {
		case "title":
			p.Title = &empty
		case "artist":
			p.Artist = &empty
		case "album":
			p.Album = &empty
		case "albumArtist":
			p.AlbumArtist = &empty
		case "composer":
			p.Composer = &empty
		case "lyricist":
			p.Lyricist = &empty
		case "genre":
			p.Genre = &empty
		case "comment":
			p.Comment = &empty
		case "year":
			p.Year = &zero
		case "trackNumber":
			p.TrackNumber = &zero
		case "trackTotal":
			p.TrackTotal = &zero
		case "discNumber":
			p.DiscNumber = &zero
		case "discTotal":
			p.DiscTotal = &zero
		default:
			return p, model.NewError(model.CodeInvalidInput, f, "未知字段名")
		}
	}
	return p, nil
}
