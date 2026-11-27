package library

import (
	"context"
	"runtime"
	"strings"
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
				// 歌词存在标记要读盘，放在锁外做：
				// 持着全局锁做 IO 会让界面在批量读标签时卡住。
				hasLyrics := false
				if err == nil {
					hasLyrics = lyricPresent(path)
				}
				s.mu.Lock()
				if err != nil {
					failCount.Add(1)
					it.errCode = model.CodeCorrupted
					it.errMsg = err.Error()
				} else {
					it.tags = doc.Fields
					it.base = doc.Fields
					it.tagsRead = true
					it.hasCover = len(doc.Pictures) > 0
					it.hasLyrics = hasLyrics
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

// LoadAllTags 把所有未读标签补齐，供"按标签列排序"使用。
// 与 LoadTags 共用同一套并发与进度逻辑，区别只在目标集合。
func (s *Store) LoadAllTags(ctx context.Context, h *task.Handle) (int, int) {
	ids := make([]string, 0)
	s.mu.RLock()
	for _, it := range s.items {
		if !it.tagsRead {
			ids = append(ids, it.id)
		}
	}
	s.mu.RUnlock()
	if len(ids) == 0 {
		return 0, 0
	}
	return s.LoadTags(ctx, ids, h)
}

// PendingTags 返回还需要读取标签的曲目数。
func (s *Store) PendingTags() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := 0
	for _, it := range s.items {
		if !it.tagsRead {
			n++
		}
	}
	return n
}

// lyricPresent 判断文件里是否嵌了非空歌词。
// 只想"有没有"，所以拿到文本就停，不需要返回内容。
func lyricPresent(path string) bool {
	lyr, err := tag.ReadLyrics(path)
	return err == nil && lyr != nil && strings.TrimSpace(lyr.Text) != ""
}
