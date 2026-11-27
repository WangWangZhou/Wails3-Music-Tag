package library

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/tag"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// LoadTags 批量把标签读进内存，供批量编辑使用。
//
// 为什么必须单独一步：ApplyPatch 内部会同步读盘，选中 500 首做批量编辑
// 就等于 500 次串行 IO、没有进度、无法取消，界面会静默卡住十几秒。
// 先并发读、再批量改，是把"等待"变成"可见进度"的唯一办法。
func (s *Store) LoadTags(ctx context.Context, ids []string, h *task.Handle) (ok int, failed int) {
	targets := make([]*item, 0, len(ids))
	for _, id := range ids {
		it := s.item(id)
		if it == nil {
			continue
		}
		s.mu.RLock()
		ready := it.tagsRead
		dirty := it.dirty
		s.mu.RUnlock()
		// 已读过或已有未保存修改的条目跳过：
		// 重新读盘会把用户的内存修改冲掉。
		if ready || dirty {
			continue
		}
		targets = append(targets, it)
	}

	h.SetTotal(len(ids))
	if len(targets) == 0 {
		h.Progress(len(ids), 0, "")
		return len(ids), 0
	}

	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}

	var (
		processed atomic.Int64
		failCount atomic.Int64
		wg        sync.WaitGroup
	)
	// 已读过或已有改动的条目也算"处理完毕"，否则进度条永远走不到 100%。
	processed.Store(int64(len(ids) - len(targets)))
	ch := make(chan *item)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range ch {
				s.mu.RLock()
				path := it.path
				s.mu.RUnlock()

				doc, err := tag.Read(path)
				s.mu.Lock()
				if err != nil {
					failCount.Add(1)
					it.errCode = model.CodeCorrupted
					it.errMsg = err.Error()
				} else {
					it.tags = doc.Fields
					it.base = doc.Fields
					it.tagsRead = true
				}
				name := it.name
				s.mu.Unlock()

				h.Progress(int(processed.Add(1)), int(failCount.Load()), name)
			}
		}()
	}

	go func() {
		defer close(ch)
		for _, it := range targets {
			select {
			case <-ctx.Done():
				return
			case ch <- it:
			}
		}
	}()

	wg.Wait()

	// 标签读进来后关键词与标题排序结果会变，旧快照必须作废。
	s.mu.Lock()
	s.invalidateSnapshotsLocked()
	s.mu.Unlock()

	done := int(processed.Load())
	return done - int(failCount.Load()), int(failCount.Load())
}
