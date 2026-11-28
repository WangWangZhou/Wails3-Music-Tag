package library

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/audio"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/tag"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// ProbeAll 补齐所有未探测条目的音频属性。
//
// 用户点"按时长排序"时会同步调用它：排序必须基于真实数据，
// 否则未探测的行会全部塌到末尾，看起来像排序失效。
// 进度通过任务事件推送，界面不会假死。
func (s *Store) ProbeAll(ctx context.Context, h *task.Handle) (ok int, failed int, err error) {
	// 同一时刻只允许一次全量补探测，避免用户连点排序键时并行跑多轮。
	s.probeMu.Lock()
	defer s.probeMu.Unlock()

	targets := s.pendingItems()
	if len(targets) == 0 {
		return 0, 0, nil
	}
	h.SetTotal(len(targets))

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
	ch := make(chan *item)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range ch {
				props, perr := audio.Probe(it.path)

				s.mu.Lock()
				if perr != nil {
					it.status = model.StatusFailed
					it.errCode = model.CodeCorrupted
					it.errMsg = perr.Error()
					failCount.Add(1)
				} else {
					it.props = props
					it.status = model.StatusReady
					it.errCode, it.errMsg = "", ""
					s.cache.Put(pathKey(it.path), it.size, it.mtime, props)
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

	// 属性变了，按时长/码率排序的快照必须作废，否则翻页顺序会和界面显示不一致。
	s.mu.Lock()
	s.invalidateSnapshotsLocked()
	s.mu.Unlock()

	if saveErr := s.cache.Save(); saveErr != nil && s.logger != nil {
		s.logger.Warn("属性缓存写入失败", "error", saveErr)
	}

	return int(processed.Load() - failCount.Load()), int(failCount.Load()), ctx.Err()
}

func (s *Store) pendingItems() []*item {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*item, 0, 64)
	for _, it := range s.items {
		if it.props.Probed || it.status == model.StatusFailed {
			continue
		}
		out = append(out, it)
	}
	return out
}

// Detail 读取单条曲目的完整信息。
// 首次打开时顺手补做属性探测与标签读取，这是"进入视口才解析"的懒加载路径。
func (s *Store) Detail(id string) (*model.TrackDetail, error) {
	it := s.item(id)
	if it == nil {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}

	// 串行化单条读取：用户快速上下点选时，同一文件可能被重复解析，
	// 而标签库的解析器不是并发安全的。
	s.detailMu.Lock()
	defer s.detailMu.Unlock()

	s.mu.RLock()
	needsProbe := !it.props.Probed
	path, size, mtime := it.path, it.size, it.mtime
	s.mu.RUnlock()

	if needsProbe {
		props, perr := audio.Probe(path)
		s.mu.Lock()
		if perr != nil {
			it.status = model.StatusFailed
			it.errCode = model.CodeCorrupted
			it.errMsg = perr.Error()
		} else {
			it.props = props
			it.status = model.StatusReady
			it.errCode, it.errMsg = "", ""
		}
		s.mu.Unlock()
		if perr == nil {
			s.cache.Put(pathKey(path), size, mtime, props)
			_ = s.cache.Save()
		}
	}

	doc, err := tag.Read(path)
	if err != nil {
		return nil, err
	}

	// 歌词不在 Document 里，只能单独读一次；封面摘要已经在 doc 中。
	// 这两项必须在锁外算好，否则持着全局锁读盘会拖慢整张曲库。
	hasLyrics := lyricPresent(path)

	s.mu.Lock()
	// 有未保存修改时绝不覆盖内存标签：用户点了别的行又点回来，
	// 或者反解刚写入、还没保存，再读一次盘就会把改动悄悄丢掉。
	// 属性（时长/码率）来自音频区，与标签改动无关，可以照常刷新。
	if !it.dirty {
		it.tags = doc.Fields
		it.base = doc.Fields
		it.tagsRead = true
	}
	// 封面/歌词标记描述的是磁盘状态，与脏标记无关，每次都回填。
	// 不填就会留下死角：Detail 把 tagsRead 置真后，ensureTagsLoaded 会短路，
	// 这两个标记便永远停在 false，列表里"封面/歌词"两列一直是"无"。
	it.hasCover = len(doc.Pictures) > 0
	it.hasLyrics = hasLyrics
	track := it.view()
	s.mu.Unlock()

	pictures := make([]model.CoverInfo, 0, len(doc.Pictures))
	for _, p := range doc.Pictures {
		pictures = append(pictures, model.CoverInfo{
			MIME:   p.MIME,
			Type:   p.Type,
			Size:   p.Size,
			Width:  p.Width,
			Height: p.Height,
		})
	}

	s.mu.RLock()
	current := it.tags
	pendingCover := it.pendingCover
	pendingW, pendingH := it.pendingCoverW, it.pendingCoverH
	s.mu.RUnlock()

	// 有暂存封面时以暂存为准：否则换图后详情仍显示磁盘上的旧图，
	// 用户会以为操作没生效。
	if pendingCover != nil {
		pictures = pictures[:0]
		if !pendingCover.Remove && len(pendingCover.Data) > 0 {
			pictures = append(pictures, model.CoverInfo{
				MIME:   pendingCover.MIME,
				Type:   pendingCover.Type,
				Size:   len(pendingCover.Data),
				Width:  pendingW,
				Height: pendingH,
			})
		}
	}

	return &model.TrackDetail{
		Track:        track,
		Tags:         current,
		Pictures:     pictures,
		Capabilities: doc.Capabilities,
		Warnings:     doc.Warnings,
	}, nil
}
