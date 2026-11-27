package service

import (
	"log/slog"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/cover"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/history"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/settings"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// HistoryService 暴露历史快照的浏览与还原。
//
// 还原只写回暂存区，不直接落盘：这样"还原"本身也是一次普通保存，
// 会在历史里留下新的一条，用户误还原时还能再退回去。
// 如果还原直接改写文件，误操作就变成不可撤销的破坏。
type HistoryService struct {
	store    *library.Store
	hist     *history.Store
	settings *settings.Manager
	logger   *slog.Logger
}

func NewHistoryService(store *library.Store, hist *history.Store, mgr *settings.Manager, logger *slog.Logger) *HistoryService {
	return &HistoryService{store: store, hist: hist, settings: mgr, logger: logger}
}

// List 返回历史批次的分页列表。
func (s *HistoryService) List(offset, limit int) (*model.HistoryPage, error) {
	items, total, err := s.hist.List(offset, limit)
	if err != nil {
		return nil, err
	}
	return &model.HistoryPage{Items: items, Total: total}, nil
}

// GetItems 返回某一批次内的快照摘要。
func (s *HistoryService) GetItems(batchID int64) ([]model.HistoryItem, error) {
	return s.hist.Items(batchID)
}

// Restore 把整批快照写回内存暂存区。
//
// 逐条处理而不是"要么全成功要么全失败"：一个批次里只要有一条的文件
// 已被删除，整批还原就没有意义。让能还原的还原、不能的如实报告，
// 用户至少能挽回大部分内容。
func (s *HistoryService) Restore(batchID int64) (*model.RestoreReport, error) {
	records, err := s.hist.Load(batchID)
	if err != nil {
		return nil, err
	}

	opt := s.coverOptions()
	report := &model.RestoreReport{Skipped: []model.SkipItem{}, NeedsSave: true}

	for _, r := range records {
		id, ok := s.store.FindByPath(r.Item.Path)
		if !ok {
			report.Skipped = append(report.Skipped, model.SkipItem{
				Path:   r.Item.Path,
				Reason: "曲目已不在列表中，可能已被移出或重命名",
			})
			continue
		}

		if _, _, err := s.store.ApplyPatch(id, model.FullPatch(r.Tags)); err != nil {
			skip := skipOf(id, err)
			skip.Path = r.Item.Path
			report.Skipped = append(report.Skipped, skip)
			continue
		}
		report.Staged++

		// captured 为假说明这条快照只存了字段，不能凭它删掉用户现在的封面。
		if !r.Item.Captured {
			continue
		}

		if r.Item.HasCover && len(r.Cover) > 0 {
			if _, err := s.store.StageCover(id, r.Cover, opt); err == nil {
				report.CoverStaged++
			}
		} else if !r.Item.HasCover {
			// 当时没有封面：要显式暂存"移除"，否则还原后还挂着现在的封面。
			if _, err := s.store.StageRemoveCover(id); err == nil {
				report.CoverStaged++
			}
		}

		// 空串表示"当时没有歌词"，同样要写回去。
		if _, err := s.store.StageLyrics(id, r.Lyrics); err == nil {
			report.LyricsStaged++
		}
	}

	if s.logger != nil {
		s.logger.Info("历史还原", "batch", batchID,
			"staged", report.Staged, "skipped", len(report.Skipped))
	}
	return report, nil
}

// Delete 删除单个批次。
func (s *HistoryService) Delete(batchID int64) error {
	return s.hist.Delete(batchID)
}

// Clear 清空全部历史（含封面文件）。
func (s *HistoryService) Clear() error {
	return s.hist.Clear()
}

// Stats 返回占用情况，设置页与历史页都要显示。
func (s *HistoryService) Stats() (*model.HistoryStats, error) {
	st := s.hist.Stats()
	return &st, nil
}

// GetPath 返回历史库文件位置，便于用户备份或自行清理。
func (s *HistoryService) GetPath() string {
	return s.hist.Path()
}

func (s *HistoryService) coverOptions() cover.Options {
	next := s.settings.Get()
	if !next.Cover.Resize.Enabled {
		// 与 MatchService 保持一致：关闭压缩时给足够大的上限，
		// 否则 cover.Options 的"<=0 用默认值"会把压缩又打开。
		return cover.Options{MaxBytes: 16 << 20, MaxWidth: 8000, MaxHeight: 8000}
	}
	return cover.Options{
		MaxBytes:  next.Cover.Resize.MaxBytes,
		MaxWidth:  next.Cover.Resize.MaxWidth,
		MaxHeight: next.Cover.Resize.MaxHeight,
	}
}
