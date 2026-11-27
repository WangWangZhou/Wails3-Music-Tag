package library

import (
	"context"
	"errors"
	"os"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/tag"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// ApplyPatch 把补丁写入内存，不碰磁盘。返回应用后的完整字段与脏标记。
//
// 所有编辑动作（改字段、应用在线匹配结果、简繁转换）都只有这一条入口，
// 最终统一经 SaveOne 落盘。这样"未知帧保留""快照回滚"都只需要实现一次。
func (s *Store) ApplyPatch(id string, p model.FieldPatch) (model.TagFields, bool, error) {
	it := s.item(id)
	if it == nil {
		return model.TagFields{}, false, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}

	s.detailMu.Lock()
	defer s.detailMu.Unlock()

	if err := s.ensureTagsLoaded(it); err != nil {
		return model.TagFields{}, false, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	next := p.Apply(it.tags)
	it.tags = next
	it.dirty = next != it.base
	return next, it.dirty, nil
}

// ensureTagsLoaded 在首次编辑前把磁盘标签读进内存。
// 不先读就改，会把文件里已有的字段当成空值写回去，等于批量清空。
func (s *Store) ensureTagsLoaded(it *item) error {
	s.mu.RLock()
	loaded := it.tagsRead
	path := it.path
	s.mu.RUnlock()
	if loaded {
		return nil
	}
	doc, err := tag.Read(path)
	if err != nil {
		return err
	}
	s.mu.Lock()
	it.tags = doc.Fields
	it.base = doc.Fields
	it.tagsRead = true
	s.mu.Unlock()
	return nil
}

// SaveOne 写盘并从磁盘回读，以磁盘内容为准更新内存。
// 回读不是多此一举：标签库可能对字段做了归一化（例如年份写法），
// 不回读就会出现"界面显示的值"与"文件里的值"不一致。
func (s *Store) SaveOne(id string, opts model.SaveOptions) (*model.TrackDetail, error) {
	it := s.item(id)
	if it == nil {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}
	if err := s.ensureTagsLoaded(it); err != nil {
		return nil, err
	}

	s.mu.RLock()
	path := it.path
	fields := it.tags
	dirty := it.dirty
	s.mu.RUnlock()

	if !dirty {
		// 没有改动就不写盘。这不只是省时间：无谓的写盘会让快照与
		// 文件修改时间一起变化，用户会看不懂为什么"什么都没改也变了"。
		return s.detailOf(id)
	}

	if err := tag.Write(path, fields, tag.Options{
		ID3Version: opts.ID3Version,
		KeepMtime:  opts.KeepMtime,
	}); err != nil {
		return nil, err
	}

	s.refreshAfterWrite(it, path)

	return s.detailOf(id)
}

// refreshAfterWrite 在写盘成功后同步内存状态。
//
// 回读磁盘而不是直接用内存值：标签库可能对字段做了归一化
// （例如年份写法、音轨号补零），不回读就会出现"界面显示的"
// 与"文件里的"不一致。
func (s *Store) refreshAfterWrite(it *item, path string) {
	doc, readErr := tag.Read(path)

	s.mu.Lock()
	if readErr == nil {
		it.tags = doc.Fields
		it.base = doc.Fields
		it.tagsRead = true
	}
	it.dirty = false
	props := it.props
	if fi, statErr := os.Stat(path); statErr == nil {
		it.size = fi.Size()
		it.mtime = fi.ModTime().UnixMilli()
		// 文件变了但音频没变，用新的大小与时间续上缓存，
		// 否则下次扫描会把这首歌重新探测一遍。
		if props.Probed {
			s.cache.Put(pathKey(path), it.size, it.mtime, props)
		}
	}
	s.invalidateSnapshotsLocked()
	s.mu.Unlock()
}

// SaveMany 批量保存。单条失败不中断，全部结束后给出汇总。
func (s *Store) SaveMany(ctx context.Context, ids []string, opts model.SaveOptions, h *task.Handle) model.SaveReport {
	report := model.SaveReport{Errors: make([]model.SaveItemError, 0)}
	h.SetTotal(len(ids))

	for i, id := range ids {
		if err := ctx.Err(); err != nil {
			report.Errors = append(report.Errors, model.SaveItemError{
				ID: id, Code: model.CodeCancelled, Reason: "任务已取消",
			})
			report.Failed++
			continue
		}
		if _, err := s.SaveOne(id, opts); err != nil {
			report.Failed++
			item := model.SaveItemError{ID: id, Code: model.CodeInternal, Reason: err.Error()}
			var appErr *model.AppError
			if errors.As(err, &appErr) {
				item.Code = appErr.Code
				item.Reason = appErr.Reason
			}
			if track, ok := s.Get(id); ok {
				item.Path = track.Path
			}
			report.Errors = append(report.Errors, item)
		} else {
			report.OK++
		}
		h.Progress(i+1, report.Failed, "")
	}
	return report
}

// detailOf 在已持有数据的前提下构造详情，避免重复解析标签。
func (s *Store) detailOf(id string) (*model.TrackDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	it, ok := s.byID[id]
	if !ok {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}
	return &model.TrackDetail{
		Track:        it.view(),
		Tags:         it.tags,
		Pictures:     []model.CoverInfo{},
		Capabilities: tag.CapabilitiesOf(it.format),
		Warnings:     []string{},
	}, nil
}

// Writable 检查文件当前是否可以写入。
//
// 只读文件与被独占打开的文件都会在这里暴露出来。提前检查的意义在于
// 让用户在"确认写入 100 条"之前就看见哪几条写不了，而不是等到
// 进度条跑到一半才收获一堆失败。
func (s *Store) Writable(id string) error {
	it := s.item(id)
	if it == nil {
		return model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}
	s.mu.RLock()
	path := it.path
	s.mu.RUnlock()

	// 用 O_WRONLY 打开而不截断：既验证权限，也不会破坏文件内容。
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return model.WrapError(model.CodeReadOnly, path, "文件只读或没有写入权限", err)
		}
		if errors.Is(err, os.ErrNotExist) {
			return model.WrapError(model.CodeNotFound, path, "文件已不存在", err)
		}
		return model.WrapError(model.CodeLocked, path, "文件可能正被其它程序占用", err).
			WithHint("请关闭正在播放或扫描该文件的程序后重试")
	}
	return f.Close()
}

// ReloadTags 丢弃内存中的标签，下次访问时重新从磁盘读取。
// 用于"文件被外部程序改过，界面需要刷新"的场景。
func (s *Store) ReloadTags(ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		if it, ok := s.byID[id]; ok {
			it.tagsRead = false
			it.dirty = false
			it.tags = model.TagFields{}
			it.base = model.TagFields{}
		}
	}
	s.invalidateSnapshotsLocked()
}
