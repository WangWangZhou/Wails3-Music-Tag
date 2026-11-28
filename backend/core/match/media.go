package match

import (
	"context"
	"strings"
	"sync"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// mediaDetailLimit 是一次媒体检索最多追问几条详情。
//
// 追问详情是逐个源发第二次请求，9 个源 × 10 条 = 90 次请求，
// 对 MusicBrainz 这种要求 1 req/s 的源是灾难。限到 6 条：
// 评分最高的几条本来就是用户会选的那几条。
const mediaDetailLimit = 6

// 媒体检索的两种目标。
const (
	MediaLyrics = "lyrics"
	MediaCover  = "cover"
)

// MediaCandidates 检索某个曲目可用的歌词或封面。
//
// 与整体匹配的区别只在"筛哪一半"：走同一条搜索链、同一份缓存，
// 这样用户在匹配对话框里点"换个封面"时不会再打一遍全部源。
func (e *Engine) MediaCandidates(ctx context.Context, store *library.Store, trackID string, only []string, kind string) ([]model.MediaCandidate, []model.ProviderFailure, error) {
	cap := model.CapabilityCover
	if kind == MediaLyrics {
		cap = model.CapabilityLyrics
	}
	cands, failures, err := e.SearchTrack(ctx, store, trackID, cap, only, e.reg.SearchLimit())
	if err != nil {
		return nil, nil, err
	}

	// 只保留声称具备该能力的候选，再按评分截断。
	picked := make([]model.MatchCandidate, 0, len(cands))
	for _, c := range cands {
		if kind == MediaLyrics && !c.HasLyrics {
			continue
		}
		if kind == MediaCover && !c.HasCover {
			continue
		}
		picked = append(picked, c)
	}
	if len(picked) > mediaDetailLimit {
		picked = picked[:mediaDetailLimit]
	}
	if len(picked) == 0 {
		return []model.MediaCandidate{}, failures, nil
	}

	out := make([]model.MediaCandidate, len(picked))
	var wg sync.WaitGroup
	// 限 3 路并发：追问详情命中率高但延迟大，串行会让"换封面"按钮
	// 转上十几秒，无上限则会撞上源的频率限制。
	sem := make(chan struct{}, 3)

	for i, c := range picked {
		wg.Add(1)
		go func(i int, c model.MatchCandidate) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			item := model.MediaCandidate{
				CandidateID:  c.ID,
				ProviderID:   c.ProviderID,
				ProviderName: c.ProviderName,
				Title:        c.Title,
				Artist:       c.Artist,
				Album:        c.Album,
				Score:        c.Score,
			}

			detail, err := e.Preview(ctx, trackID, c.ID)
			if err != nil {
				// 单条详情失败不剔除整个候选：用户在列表里仍能看到它，
				// 只是没有缩略图或歌词预览。
				out[i] = item
				return
			}
			if detail.Cover != nil && kind == MediaCover {
				item.Base64 = detail.Cover.Base64
				item.MIME = detail.Cover.MIME
				item.Size = detail.Cover.Size
			}
			if detail.Lyrics != nil && kind == MediaLyrics {
				item.Timed = detail.Lyrics.Timed
				item.Preview = previewOf(detail.Lyrics.Text)
				// 全文一起带上：详情窗要能滚动看完，只给摘要等于让用户盲选。
				item.Text = detail.Lyrics.Text
			}
			out[i] = item
		}(i, c)
	}
	wg.Wait()

	// 详情拿不到的条目直接剔除：列表里放一张"点了也没内容"的卡片，
	// 只会让用户在失败重试和真没歌词之间反复试探。
	compact := out[:0]
	for _, item := range out {
		if hasMedia(item, kind) {
			compact = append(compact, item)
		}
	}
	return compact, failures, nil
}

func hasMedia(c model.MediaCandidate, kind string) bool {
	if kind == MediaCover {
		return c.Base64 != ""
	}
	return c.Preview != ""
}

// ApplyMedia 只应用歌词或封面，不改动任何文本字段。
//
// 这里刻意不看"保留原封面"设置：那是自动匹配时的保护，用户手动挑了一张图
// 再去问"要不要覆盖"毫无意义，只会让人以为按钮失灵。
func (e *Engine) ApplyMedia(store *library.Store, trackID, candidateID, kind string) (*model.ApplyResult, error) {
	if kind != MediaLyrics && kind != MediaCover {
		return nil, model.NewError(model.CodeInvalidInput, kind, "未知的媒体类型").
			WithHint("只能应用歌词或封面")
	}

	detail, err := e.Preview(context.Background(), trackID, candidateID)
	if err != nil {
		return nil, err
	}

	applied := []string{}
	switch kind {
	case MediaCover:
		if detail.Cover == nil {
			return nil, model.NewError(model.CodeNotFound, candidateID, "该候选没有封面")
		}
		data, decErr := decodeBase64(detail.Cover.Base64)
		if decErr != nil {
			return nil, model.WrapError(model.CodeCorrupted, candidateID, "封面数据无法解码", decErr)
		}
		if _, err := store.StageCover(trackID, data, e.coverOptions()); err != nil {
			return nil, err
		}
		applied = append(applied, "cover")
	case MediaLyrics:
		if detail.Lyrics == nil || strings.TrimSpace(detail.Lyrics.Text) == "" {
			return nil, model.NewError(model.CodeNotFound, candidateID, "该候选没有歌词")
		}
		if _, err := store.StageLyrics(trackID, detail.Lyrics.Text); err != nil {
			return nil, err
		}
		applied = append(applied, "lyrics")
	}

	after, err := store.Detail(trackID)
	if err != nil {
		return nil, err
	}
	return &model.ApplyResult{Applied: applied, Track: after, Dirty: true}, nil
}

// previewOf 截取歌词开头做列表摘要。
//
// 按 rune 截断而不是按字节：中文歌词一个汉字三字节，按字节切会把
// 最后一个字劈成半个，前端渲染出乱码方块。
func previewOf(text string) string {
	const limit = 120
	n := 0
	for i := range text {
		if n == limit {
			return text[:i]
		}
		n++
	}
	return text
}
