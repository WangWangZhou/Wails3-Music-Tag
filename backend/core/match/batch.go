package match

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/provider"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// 批量匹配的默认参数。
//
// 并发取 4 而不是"越大越快"：国内四个源对同一 IP 的短时并发都有阈值，
// 超过就开始返回空结果或直接 403，用户看到的是"匹配不到"而非"被限流"，
// 这种失败最难自查。4 路足够让 500 首在几分钟内跑完。
const (
	defaultCandidateLimit = 10
	defaultConcurrency    = 4
	maxConcurrency        = 8
	maxCandidateLimit     = 50
)

// BatchOptions 是批量匹配参数。
//
// 这里没有"应用策略"字段：批量阶段只收集候选，应用发生在逐条复核时。
// 把策略放进批量参数会诱使后来者在这里顺手写盘，而中断就会留下
// 一批已改、另一批没改的曲库。
type BatchOptions struct {
	// Providers 为空表示用全部已启用的源。
	Providers []string
	// Limit 是每个源返回的候选上限。
	Limit int
	// Concurrency 是并行处理的曲目数。
	Concurrency int
}

func (o BatchOptions) normalized() BatchOptions {
	if o.Limit <= 0 {
		o.Limit = defaultCandidateLimit
	}
	if o.Limit > maxCandidateLimit {
		o.Limit = maxCandidateLimit
	}
	if o.Concurrency <= 0 {
		o.Concurrency = defaultConcurrency
	}
	if o.Concurrency > maxConcurrency {
		o.Concurrency = maxConcurrency
	}
	return o
}

// Batch 批量收集候选：只搜索、只写内存缓存，不改任何曲目的标签状态。
//
// 之所以坚持"只收集"，是因为批量应用几乎必然有错配。让用户在复核队列里
// 一条条看过去，代价是几分钟点击；直接应用再让用户自己找错，代价是
// 一整个曲库的标签被写乱且难以还原（还原依赖历史，而历史本身也会被写满）。
func (e *Engine) Batch(ctx context.Context, store *library.Store, ids []string, opt BatchOptions, h *task.Handle) model.MatchReport {
	opt = opt.normalized()

	report := model.MatchReport{
		Total:    len(ids),
		Failed:   []model.ProviderFailure{},
		NoResult: []string{},
	}
	if len(ids) == 0 {
		return report
	}
	h.SetTotal(len(ids))

	var (
		mu       sync.Mutex
		done     int32
		matched  int32
		empty    int32
		failures = map[string]*model.ProviderFailure{} // providerID + code -> 累计
		noResult []string
	)

	recordFailure := func(f model.ProviderFailure) {
		key := f.ProviderID + "\x1f" + f.Code
		if prev, ok := failures[key]; ok {
			prev.Count++
			return
		}
		item := f
		item.Count = 1
		failures[key] = &item
	}

	queue := make(chan string)
	var wg sync.WaitGroup

	for i := 0; i < opt.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range queue {
				// 取消后仍要把队列排空，否则生产者会卡在发送上永远等不到退出。
				if ctx.Err() != nil {
					atomic.AddInt32(&done, 1)
					continue
				}

				q, name := e.queryFor(store, id)
				cands, fails := e.Search(ctx, id, q, model.CapabilityTags, opt.Providers, opt.Limit)

				mu.Lock()
				for _, f := range fails {
					recordFailure(f)
				}
				if len(cands) > 0 {
					matched++
				} else {
					empty++
					noResult = append(noResult, id)
				}
				mu.Unlock()

				cur := int(atomic.AddInt32(&done, 1))
				h.Progress(cur, int(atomic.LoadInt32(&empty)), name)
			}
		}()
	}

	for _, id := range ids {
		queue <- id
	}
	close(queue)
	wg.Wait()

	report.Matched = int(matched)
	report.NoCandidate = int(empty)
	report.NoResult = noResult
	report.Cancelled = ctx.Err() != nil
	for _, f := range failures {
		report.Failed = append(report.Failed, *f)
	}
	// 按失败次数排序，让"整批没通"的源排在最前面。
	sortFailures(report.Failed)

	return report
}

// queryFor 由曲目当前状态构造查询条件。
//
// 优先用内存里的标签（含用户刚改但未保存的值）：用户改完标题立刻匹配，
// 期待的是拿改后的标题去搜。标签读不出来时退到文件名——
// 曲库里"文件名规整、标签全空"的下载文件非常多，直接放弃会白跑一遍。
func (e *Engine) queryFor(store *library.Store, id string) (provider.Query, string) {
	var q provider.Query
	display := id

	if d, err := store.Detail(id); err == nil {
		q.Title = strings.TrimSpace(d.Tags.Title)
		q.Artist = strings.TrimSpace(d.Tags.Artist)
		q.Album = strings.TrimSpace(d.Tags.Album)
		q.TrackNumber = d.Tags.TrackNumber
		if d.Track.Props.Probed {
			q.Duration = durationOf(d.Track.Props.Duration)
		}
		if t := d.Track.Title; t != "" {
			display = t
		} else {
			display = d.Track.FileName
		}
	}

	if q.Title == "" {
		if t, ok := store.Get(id); ok {
			q.Title = titleFromName(t.FileName)
			if display == id {
				display = t.FileName
			}
		}
	}
	return q, display
}

// titleFromName 从文件名粗略还原标题：去掉扩展名，再去掉"艺人 - "前缀。
func titleFromName(name string) string {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	// 只认 " - " 这一种最普遍的分隔：单横线在曲名里太常见
	// （"B-Side"、"Re-Mix"），拆错反而让查询条件变脏。
	if i := strings.Index(base, " - "); i > 0 && i+3 < len(base) {
		return strings.TrimSpace(base[i+3:])
	}
	return strings.TrimSpace(base)
}

// sortFailures 按次数降序，次数相同按源名稳定排序。
func sortFailures(list []model.ProviderFailure) {
	// 源的数量只有个位数，插入排序足够，也不必引入 sort 包、
	// 省掉一次闭包分配的噪音。
	for i := 1; i < len(list); i++ {
		cur := list[i]
		j := i - 1
		for j >= 0 && (list[j].Count < cur.Count || (list[j].Count == cur.Count && list[j].ProviderName > cur.ProviderName)) {
			list[j+1] = list[j]
			j--
		}
		list[j+1] = cur
	}
}
