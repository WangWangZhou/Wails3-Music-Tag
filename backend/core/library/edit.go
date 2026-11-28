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
	it.refreshDirty()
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
	// 封面摘要已在 doc 里，歌词要单独读一次：
	// 两者都只在这里确定，"有封面/有歌词"列才不用逐行再开文件。
	hasCover := len(doc.Pictures) > 0
	hasLyrics := lyricPresent(path) // 锁外读盘，避免阻塞整张曲库

	s.mu.Lock()
	it.tags = doc.Fields
	it.base = doc.Fields
	it.tagsRead = true
	it.hasCover = hasCover
	it.hasLyrics = hasLyrics
	s.mu.Unlock()
	return nil
}

// SaveOne 写盘并从磁盘回读，以磁盘内容为准更新内存。
// 回读不是多此一举：标签库可能对字段做了归一化（例如年份写法），
// 不回读就会出现"界面显示的值"与"文件里的值"不一致。
//
// 字段、暂存封面、暂存歌词在这一次调用里一起提交，
// 因此只会复制一次文件，也不会出现"封面写进去了、字段还没保存"的半写状态。
func (s *Store) SaveOne(id string, opts model.SaveOptions) (*model.TrackDetail, error) {
	var sink []model.HistoryEntry
	detail, err := s.saveOne(id, opts, &sink)
	s.flushHistory(sink)
	return detail, err
}

// saveOne 是保存的实际实现。sink 收集"写盘前的原样"，
// 由调用方决定是逐条入库（单曲保存）还是一批入库（批量保存）。
func (s *Store) saveOne(id string, opts model.SaveOptions, sink *[]model.HistoryEntry) (*model.TrackDetail, error) {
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
	pendingCover := it.pendingCover
	pendingLyric := it.pendingLyric
	dirty := it.dirty
	base := it.base
	s.mu.RUnlock()

	if !dirty {
		// 没有改动就不写盘。这不只是省时间：无谓的写盘会让快照与
		// 文件修改时间一起变化，用户会看不懂为什么"什么都没改也变了"。
		return s.detailOf(id)
	}

	req := tag.Request{
		Fields:  fields,
		Options: tag.Options{ID3Version: opts.ID3Version, KeepMtime: opts.KeepMtime},
	}
	if pendingCover != nil {
		action := *pendingCover
		req.Cover = &action
	}
	if pendingLyric != nil {
		req.Lyrics = &tag.LyricsUpdate{Text: *pendingLyric}
	}

	// 快照必须在写入之前取：写完之后磁盘上已经是新内容，
	// 还原点就变成了"新内容"，历史也就失去意义。
	if s.rec() != nil {
		if e := captureBefore(id, path, base); e != nil {
			*sink = append(*sink, *e)
		}
	}

	if err := tag.WriteAll(path, req); err != nil {
		// 失败时保留暂存内容：用户换个目录或关掉占用程序后可以直接重试，
		// 不用重新选一遍封面。
		return nil, err
	}

	s.refreshAfterWrite(it, path)

	return s.detailOf(id)
}

// captureBefore 抓取写盘前的标签、封面与歌词。
//
// 解析失败时返回 nil 而不是半份快照：缺了封面的还原点会让用户
// 以为"原图丢了"，宁可这次不留历史，也不要给一份不完整的历史。
func captureBefore(id, path string, tags model.TagFields) *model.HistoryEntry {
	e := &model.HistoryEntry{TrackID: id, Path: path, Tags: tags}

	if cov, err := tag.ReadCover(path); err == nil && cov != nil && len(cov.Data) > 0 {
		e.Cover = cov.Data
		e.CoverMIME = cov.MIME
		e.HasCover = true
	}
	if lyr, err := tag.ReadLyrics(path); err == nil && lyr != nil {
		e.Lyrics = lyr.Text
	}
	return e
}

// flushHistory 把收集到的原样交给历史库。失败只记日志：
// 用户按了保存，最要紧的是标签已经写进文件。
func (s *Store) flushHistory(entries []model.HistoryEntry) {
	if len(entries) == 0 {
		return
	}
	rec := s.rec()
	if rec == nil {
		return
	}
	op := "save"
	note := ""
	if len(entries) == 1 {
		note = entries[0].Path
	}
	if batchID := rec.Record(entries, op, note); batchID == 0 && s.logger != nil {
		s.logger.Warn("历史快照写入失败", "entries", len(entries))
	}
}

// refreshAfterWrite 在写盘成功后同步内存状态。
//
// 回读磁盘而不是直接用内存值：标签库可能对字段做了归一化
// （例如年份写法、音轨号补零），不回读就会出现"界面显示的"
// 与"文件里的"不一致。
func (s *Store) refreshAfterWrite(it *item, path string) {
	doc, readErr := tag.Read(path)
	// 歌词不在 Document 里，得单独再读一次。写入是用户主动动作、频率极低，
	// 多解析一次换取"封面/歌词标记永远说真话"是划算的。
	hasLyrics := false
	if readErr == nil {
		hasLyrics = lyricPresent(path)
	}

	s.mu.Lock()
	if readErr == nil {
		it.tags = doc.Fields
		it.base = doc.Fields
		it.tagsRead = true
		// 封面可能刚被换掉或删掉，标记必须跟着磁盘走：
		// 只清 pending 而不回填，界面就会一直显示"有封面"。
		it.hasCover = len(doc.Pictures) > 0
		it.hasLyrics = hasLyrics
	}
	// 暂存内容已经写进文件，无论回读成功与否都必须清掉：
	// 留着会让界面继续显示"未保存"，而磁盘上其实已经是新值。
	it.clearPending()
	it.pendingCoverW, it.pendingCoverH = 0, 0
	it.refreshDirty()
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

	// 缩略图按 path+mtime 缓存，文件已变，旧缩略图必须作废，
	// 否则保存后列表里还挂着上一张封面。
	s.invalidateThumbs(path)
}

// SaveMany 批量保存。单条失败不中断，全部结束后给出汇总。
func (s *Store) SaveMany(ctx context.Context, ids []string, opts model.SaveOptions, h *task.Handle) model.SaveReport {
	report := model.SaveReport{Errors: make([]model.SaveItemError, 0)}
	h.SetTotal(len(ids))
	// 整批只产生一条历史：用户点一次"保存 100 首"，还原时也应该
	// 一次性退回这 100 首，而不是在历史列表里翻 100 条。
	var sink []model.HistoryEntry
	defer func() { s.flushHistory(sink) }()

	for i, id := range ids {
		if err := ctx.Err(); err != nil {
			report.Errors = append(report.Errors, model.SaveItemError{
				ID: id, Code: model.CodeCancelled, Reason: "任务已取消",
			})
			report.Failed++
			continue
		}
		if _, err := s.saveOne(id, opts, &sink); err != nil {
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

	// 暂存封面要反映到详情里，否则界面上的"封面"区域会显示磁盘上的旧图，
	// 用户会以为换图没成功。
	pictures := []model.CoverInfo{}
	if it.pendingCover != nil && !it.pendingCover.Remove && len(it.pendingCover.Data) > 0 {
		pictures = append(pictures, model.CoverInfo{
			MIME:   it.pendingCover.MIME,
			Type:   it.pendingCover.Type,
			Size:   len(it.pendingCover.Data),
			Width:  it.pendingCoverW,
			Height: it.pendingCoverH,
		})
	}

	return &model.TrackDetail{
		Track:        it.view(),
		Tags:         it.tags,
		Pictures:     pictures,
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
			it.tags = model.TagFields{}
			it.base = model.TagFields{}
			// 放弃修改必须连暂存的封面与歌词一起丢，
			// 否则用户点了"放弃"却发现封面还是刚换的那张。
			it.clearPending()
			it.pendingCoverW, it.pendingCoverH = 0, 0
			it.refreshDirty()
			s.invalidateThumbs(it.path)
		}
	}
	s.invalidateSnapshotsLocked()
}
