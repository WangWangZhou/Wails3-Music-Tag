package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/rename"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// PreviewRename 计算重命名计划，不修改任何文件。
//
// 预览与执行必须共用这一份计算逻辑：如果预览按一套规则算、
// 执行按另一套算，用户确认的名单与实际发生的改名就会对不上，
// 而改名是少数"用户无法凭记忆复原"的操作。
func (s *Store) PreviewRename(req model.RenameRequest) ([]model.RenamePreview, error) {
	if len(req.IDs) == 0 {
		return nil, model.NewError(model.CodeInvalidInput, "", "没有选中任何曲目")
	}
	if req.Mode == model.RenameByRegex {
		return nil, model.NewError(model.CodeInvalidInput, "", "重命名只支持模板模式，正则模式用于反向解析")
	}
	if req.Mode == model.RenameDirect {
		return s.previewDirect(req), nil
	}
	template := req.Template
	if strings.TrimSpace(template) == "" {
		template = rename.DefaultTemplate
	}

	items := make([]*item, 0, len(req.IDs))
	for _, id := range req.IDs {
		it := s.item(id)
		if it == nil {
			continue
		}
		if err := s.ensureTagsLoaded(it); err != nil {
			// 标签读不出来时仍允许改名，但模板取值会全是空，
			// 这只会产生"未命名"，所以直接跳过更安全。
			items = append(items, nil)
			continue
		}
		items = append(items, it)
	}

	taken := make(map[string]bool, len(items))

	out := make([]model.RenamePreview, 0, len(items))
	for i, id := range req.IDs {
		if i >= len(items) || items[i] == nil {
			out = append(out, model.RenamePreview{ID: id, Skipped: "标签读取失败，无法按模板生成文件名"})
			continue
		}
		it := items[i]
		s.mu.RLock()
		oldPath := it.path
		oldName := it.name
		tags := it.tags
		s.mu.RUnlock()

		stem := rename.Render(template, tags)
		if strings.TrimSpace(stem) == "" {
			out = append(out, model.RenamePreview{
				ID: id, OldName: oldName, OldPath: oldPath,
				Skipped: "模板渲染结果为空，原文件名保持不变",
			})
			continue
		}

		_, ext := rename.StemAndExt(oldName)
		dir := filepath.Dir(oldPath)
		// 先清理再查冲突：顺序反了会出现"按未清理的名字判重、
		// 实际写入的是清理后的名字"，两次改名落到同一个路径。
		stem = rename.Truncate(rename.Sanitize(stem), 195)

		// 名字没变时直接短路，不能进冲突检测：
		// 否则"文件自己已经占用了目标名"会被判成冲突，凭空加上 (2)，
		// 用户点两次同名重命名就会得到 "歌名 (2)"。
		if stem+ext == oldName {
			out = append(out, model.RenamePreview{
				ID: id, OldName: oldName, NewName: oldName,
				OldPath: oldPath, NewPath: oldPath, Unchanged: true,
			})
			continue
		}

		// exists 按条目构造：仅大小写不同的改名要允许，
		// 因此"目标就是自己"不能算作冲突。
		oldKey := pathKey(oldPath)
		exists := func(p string) bool {
			if pathKey(p) == oldKey {
				return false
			}
			_, err := os.Stat(p)
			return err == nil
		}
		name, deduped := rename.Unique(dir, stem, ext, taken, exists)

		newPath := filepath.Join(dir, name)
		p := model.RenamePreview{
			ID:       id,
			OldName:  oldName,
			NewName:  name,
			OldPath:  oldPath,
			NewPath:  newPath,
			Conflict: deduped,
			Changed:  true,
		}
		if req.FollowFiles {
			for _, f := range rename.FollowTargets(oldPath, newPath) {
				p.Follow = append(p.Follow, model.FollowFile{
					OldPath: f.OldPath, NewPath: f.NewPath, Exists: true,
				})
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// previewDirect 按用户直接给出的名字生成改名计划。
//
// 这条路径刻意不读标签：行内重命名只关心"现在叫什么、要改成什么"，
// 为了改名去解析一遍 ID3 是纯浪费，标签读不出来也不该阻止改名。
// 与模板模式相反，撞名不自动加序号，而是报冲突让用户自己改。
func (s *Store) previewDirect(req model.RenameRequest) []model.RenamePreview {
	out := make([]model.RenamePreview, 0, len(req.IDs))
	// planned 记下本次计划里已经占用的目标路径：多行在界面上改成同名时，
	// 后一条必须报冲突，而不是两条先后写到同一个文件名上。
	planned := make(map[string]bool, len(req.IDs))

	for _, id := range req.IDs {
		it := s.item(id)
		if it == nil {
			out = append(out, model.RenamePreview{ID: id, Skipped: "曲目已不在列表中"})
			continue
		}
		s.mu.RLock()
		oldPath, oldName := it.path, it.name
		s.mu.RUnlock()

		raw, ok := req.Names[id]
		if !ok {
			out = append(out, model.RenamePreview{ID: id, OldName: oldName, OldPath: oldPath, Skipped: "没有提供新文件名"})
			continue
		}

		_, ext := rename.StemAndExt(oldName)
		stem := strings.TrimSpace(raw)
		// 用户可能连扩展名一起打了进来：与原扩展名一致就剥掉，
		// 不一致则拒绝——改扩展名等于换容器，不属于改名。
		if inputStem, inputExt := rename.StemAndExt(stem); inputExt != "" {
			if !strings.EqualFold(inputExt, ext) {
				out = append(out, model.RenamePreview{
					ID: id, OldName: oldName, OldPath: oldPath,
					Skipped: "不能修改扩展名",
				})
				continue
			}
			stem = inputStem
		}
		if strings.TrimSpace(stem) == "" {
			// 不能走 Sanitize：它会把空串兜底成"未命名"，
			// 而空输入显然不是用户想要的结果。
			out = append(out, model.RenamePreview{
				ID: id, OldName: oldName, OldPath: oldPath,
				Skipped: "文件名不能为空",
			})
			continue
		}
		stem = rename.Truncate(rename.Sanitize(stem), 195)

		if stem+ext == oldName {
			out = append(out, model.RenamePreview{
				ID: id, OldName: oldName, NewName: oldName,
				OldPath: oldPath, NewPath: oldPath, Unchanged: true,
			})
			continue
		}

		dir := filepath.Dir(oldPath)
		newName := stem + ext
		newPath := filepath.Join(dir, newName)
		key := pathKey(newPath)
		oldKey := pathKey(oldPath)

		// 仅大小写不同的改名合法：目标"就是自己"不算冲突。
		if key != oldKey {
			if planned[key] {
				out = append(out, model.RenamePreview{
					ID: id, OldName: oldName, NewName: newName, OldPath: oldPath, NewPath: newPath,
					Skipped: "同一次改名里有重名的目标文件",
				})
				continue
			}
			if _, err := os.Stat(newPath); err == nil {
				out = append(out, model.RenamePreview{
					ID: id, OldName: oldName, NewName: newName, OldPath: oldPath, NewPath: newPath,
					Skipped: "同名文件已存在",
				})
				continue
			}
			planned[key] = true
		}

		p := model.RenamePreview{
			ID: id, OldName: oldName, NewName: newName,
			OldPath: oldPath, NewPath: newPath, Changed: true,
		}
		if req.FollowFiles {
			for _, f := range rename.FollowTargets(oldPath, newPath) {
				p.Follow = append(p.Follow, model.FollowFile{
					OldPath: f.OldPath, NewPath: f.NewPath, Exists: true,
				})
			}
		}
		out = append(out, p)
	}
	return out
}

// ApplyRename 执行改名。单条失败不中断，全部结束后给出汇总。
func (s *Store) ApplyRename(ctx context.Context, req model.RenameRequest, h *task.Handle) model.RenameReport {
	report := model.RenameReport{
		Skipped: []model.SkipItem{},
		Errors:  []model.SaveItemError{},
		Items:   []model.Track{},
	}

	plans, err := s.PreviewRename(req)
	if err != nil {
		report.Errors = append(report.Errors, model.SaveItemError{Code: model.CodeInvalidInput, Reason: err.Error()})
		return report
	}
	h.SetTotal(len(plans))

	for i, p := range plans {
		if ctx.Err() != nil {
			report.Skipped = append(report.Skipped, model.SkipItem{ID: p.ID, Reason: "任务已取消"})
			h.Progress(i+1, len(report.Errors), p.OldName)
			continue
		}
		if p.Skipped != "" {
			report.Skipped = append(report.Skipped, model.SkipItem{ID: p.ID, Path: p.OldPath, Reason: p.Skipped})
			h.Progress(i+1, len(report.Errors), p.OldName)
			continue
		}
		if !p.Changed {
			h.Progress(i+1, len(report.Errors), p.OldName)
			continue
		}

		if err := s.renameOne(p); err != nil {
			item := model.SaveItemError{ID: p.ID, Path: p.OldPath, Code: model.CodeInternal, Reason: err.Error()}
			var appErr *model.AppError
			if errors.As(err, &appErr) {
				item.Code = appErr.Code
				item.Reason = appErr.Reason
			}
			report.Errors = append(report.Errors, item)
		} else {
			report.Renamed++
			if track, ok := s.Get(p.ID); ok {
				report.Items = append(report.Items, track)
			}
		}
		h.Progress(i+1, len(report.Errors), p.NewName)
	}
	return report
}

// renameOne 先改关联文件，再改主文件。
//
// 顺序是刻意的：主文件一改，就再也无法用"同名"这个线索找到 .lrc。
// 反过来的代价只是关联文件改了而主文件失败，这种情况可以回滚，
// 而找不到歌词是不可恢复的。
func (s *Store) renameOne(p model.RenamePreview) error {
	done := make([]model.FollowFile, 0, len(p.Follow))
	for _, f := range p.Follow {
		if err := moveFile(f.OldPath, f.NewPath); err != nil {
			// 关联文件失败不阻断主文件：歌词改名失败不该让整首歌改不了名。
			continue
		}
		done = append(done, f)
	}

	if err := moveFile(p.OldPath, p.NewPath); err != nil {
		// 主文件失败时把已改的关联文件还原，避免"歌词跟着走了、歌没走"。
		for i := len(done) - 1; i >= 0; i-- {
			_ = moveFile(done[i].NewPath, done[i].OldPath)
		}
		return err
	}

	s.afterRename(p.ID, p.OldPath, p.NewPath)
	return nil
}

// moveFile 是带平台差异处理的改名。
func moveFile(oldPath, newPath string) error {
	if pathKey(oldPath) == pathKey(newPath) && oldPath != newPath {
		// 仅大小写不同的改名在 Windows 上会失败或静默不生效，
		// 必须先从 A 挪到一个临时名，再从临时名挪到目标名。
		tmp := oldPath + ".case-tmp"
		if err := os.Rename(oldPath, tmp); err != nil {
			return wrapRenameError(oldPath, err)
		}
		if err := os.Rename(tmp, newPath); err != nil {
			_ = os.Rename(tmp, oldPath)
			return wrapRenameError(newPath, err)
		}
		return nil
	}

	if _, err := os.Stat(newPath); err == nil {
		// 目标存在就停下，绝不覆盖。预览阶段的消歧只能保证
		// "那一刻"不冲突，两次点击之间用户可能又改了什么。
		return model.NewError(model.CodeConflict, newPath, "目标文件名已存在，已跳过").
			WithHint("可重新打开预览，系统会重新分配序号")
	}
	return wrapRenameError(newPath, os.Rename(oldPath, newPath))
}

func wrapRenameError(path string, err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, os.ErrPermission):
		return model.WrapError(model.CodePermission, path, "没有重命名权限，文件可能被占用或只读", err)
	case errors.Is(err, os.ErrNotExist):
		return model.WrapError(model.CodeNotFound, path, "源文件已不存在", err)
	default:
		return model.WrapError(model.CodeInternal, path, "重命名失败", err)
	}
}

// afterRename 更新内存索引。路径与 id 分离的设计在这里体现价值：
// id 不变，所以选区、脏标记、编辑器引用全部保持有效。
func (s *Store) afterRename(id, oldPath, newPath string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.byID[id]
	if !ok {
		return
	}
	delete(s.byPath, pathKey(oldPath))
	it.path = newPath
	it.dir = filepath.Dir(newPath)
	it.name = filepath.Base(newPath)
	s.byPath[pathKey(newPath)] = it

	// 属性缓存跟着路径走：size 与 mtime 都没变，不该重新探测。
	s.cache.Move(pathKey(oldPath), pathKey(newPath))

	// 关键词过滤依赖文件名，改名后旧快照的结果集已失效。
	s.invalidateSnapshotsLocked()
}
