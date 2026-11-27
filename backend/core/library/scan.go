package library

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/audio"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// Import 展开路径并纳入曲库。
//
// 分两步走：先只收集候选路径（不打开文件），拿到总数后再逐个嗅探。
// 这样进度条的百分比从一开始就是准的，而不是"0/0 突然变成完成"。
func (s *Store) Import(ctx context.Context, req model.ImportRequest, h *task.Handle) (model.ScanReport, error) {
	var report model.ScanReport
	if len(req.Paths) == 0 {
		return report, model.NewError(model.CodeInvalidInput, "", "没有指定要导入的路径")
	}

	candidates := make([]string, 0, 256)
	seen := make(map[string]struct{}, 256)

	for _, root := range req.Paths {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		info, err := os.Stat(root)
		if err != nil {
			report.Failed++
			continue
		}
		if !info.IsDir() {
			if !audio.IsSupportedExt(root) {
				report.Skipped++
				continue
			}
			key := pathKey(root)
			if _, dup := seen[key]; !dup {
				seen[key] = struct{}{}
				candidates = append(candidates, root)
			}
			continue
		}

		walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				// 单个目录不可读不应该中断整次扫描，记一次失败继续走。
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				report.Failed++
				return nil
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if d.IsDir() {
				if path == root {
					return nil
				}
				// 隐藏目录一律跳过：.git、.Trash、音乐软件自己的缓存都在里面。
				if strings.HasPrefix(d.Name(), ".") {
					return fs.SkipDir
				}
				if !req.Recursive {
					return fs.SkipDir
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if !audio.IsSupportedExt(path) {
				report.Skipped++
				return nil
			}
			key := pathKey(path)
			if _, dup := seen[key]; dup {
				return nil
			}
			seen[key] = struct{}{}
			candidates = append(candidates, path)
			return nil
		})
		if walkErr != nil && !errors.Is(walkErr, context.Canceled) && !errors.Is(walkErr, context.DeadlineExceeded) {
			s.logger.Warn("遍历目录时出错", "root", root, "error", walkErr)
		}
		if ctx.Err() != nil {
			return report, ctx.Err()
		}
	}

	h.SetTotal(len(candidates))

	for i, path := range candidates {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		_, added, err := s.Add(path)
		switch {
		case err != nil:
			report.Failed++
		case added:
			report.Added++
		default:
			report.Skipped++
		}
		h.Progress(i+1, report.Failed, filepath.Base(path))
	}

	s.logger.Info("扫描完成", "added", report.Added, "skipped", report.Skipped, "failed", report.Failed)
	return report, nil
}
