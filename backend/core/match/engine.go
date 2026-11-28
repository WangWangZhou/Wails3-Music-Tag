// Package match 把在线源返回的候选变成"内存里的改动"。
//
// 一条硬规则：这里只改内存，绝不写盘。用户确认后统一由 TagService.SaveTracks
// 落盘，这样批量匹配中断时不会留下半写入的文件，历史也只需要记一条。
package match

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/cover"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/provider"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// 候选缓存的容量与有效期。
//
// 候选不落库（接口文档 6.1）：内存里的东西重启即失效，
// 这也是"匹配结果是否可信"的隐含保证——用户的曲库变了就该重新匹配。
const (
	cacheLimit = 500
	cacheTTL   = 30 * time.Minute
	detailTTL  = 10 * time.Minute
)

type candidateEntry struct {
	candidates []model.MatchCandidate
	failures   []model.ProviderFailure
	at         time.Time
}

type detailEntry struct {
	detail *model.CandidateDetail
	at     time.Time
}

// Engine 负责候选缓存与应用策略。
type Engine struct {
	reg *provider.Registry

	// cfgMu 单独保护封面参数：设置页可以在任何时候改压缩上限，
	// 而复用 mu 会让一次保存配置卡住正在进行的批量搜索。
	cfgMu    sync.RWMutex
	coverOpt cover.Options

	mu        sync.Mutex
	cache     map[string]candidateEntry
	cacheSeq  []string
	details   map[string]detailEntry
	detailSeq []string
}

func New(reg *provider.Registry) *Engine {
	return &Engine{
		reg:      reg,
		coverOpt: defaultCoverOptions(),
		cache:    map[string]candidateEntry{},
		details:  map[string]detailEntry{},
	}
}

// Registry 暴露底层注册表，服务层需要它来列出来源。
func (e *Engine) Registry() *provider.Registry { return e.reg }

// SetCoverOptions 注入用户设置里的封面压缩参数。
func (e *Engine) SetCoverOptions(opt cover.Options) {
	e.cfgMu.Lock()
	e.coverOpt = opt
	e.cfgMu.Unlock()
}

func (e *Engine) coverOptions() cover.Options {
	e.cfgMu.RLock()
	defer e.cfgMu.RUnlock()
	return e.coverOpt
}

// Search 检索单个曲目的候选，并把结果放进缓存。
func (e *Engine) Search(ctx context.Context, trackID string, q provider.Query, cap string, only []string, limit int) ([]model.MatchCandidate, []model.ProviderFailure) {
	cands, failures := e.reg.Search(ctx, q, cap, only, limit)

	e.mu.Lock()
	e.putCandidatesLocked(trackID, candidateEntry{candidates: cands, failures: failures, at: time.Now()})
	e.mu.Unlock()

	return cands, failures
}

// SearchTrack 检索单个曲目，查询条件由曲库当前状态推导。
//
// 服务层不该自己拼查询条件：一旦两处各拼一份，用户在编辑面板改完标题
// 直接点匹配，就可能拿旧标题去搜，而这种"匹配不准"极难复现。
func (e *Engine) SearchTrack(ctx context.Context, store *library.Store, trackID string, cap string, only []string, limit int) ([]model.MatchCandidate, []model.ProviderFailure, error) {
	if _, ok := store.Get(trackID); !ok {
		return nil, nil, model.NewError(model.CodeNotFound, trackID, "曲目已不在列表中")
	}
	q, _ := e.queryFor(store, trackID)
	cands, failures := e.Search(ctx, trackID, q, cap, only, limit)
	return cands, failures, nil
}

// Candidates 取某个曲目的候选。没有缓存时返回空切片而不是错误：
// 界面上"还没搜过"和"搜不到"是两种状态，但都不该弹错误。
func (e *Engine) Candidates(trackID string) ([]model.MatchCandidate, []model.ProviderFailure) {
	e.mu.Lock()
	defer e.mu.Unlock()

	entry, ok := e.cache[trackID]
	if !ok || time.Since(entry.at) > cacheTTL {
		return []model.MatchCandidate{}, []model.ProviderFailure{}
	}
	return entry.candidates, entry.failures
}

// Preview 取候选完整内容，供预览与后续应用复用。
func (e *Engine) Preview(ctx context.Context, trackID, candidateID string) (*model.CandidateDetail, error) {
	e.mu.Lock()
	if entry, ok := e.details[candidateID]; ok && time.Since(entry.at) <= detailTTL {
		detail := entry.detail
		e.mu.Unlock()
		return detail, nil
	}
	e.mu.Unlock()

	cand, ok := e.findCandidate(trackID, candidateID)
	if !ok {
		return nil, model.NewError(model.CodeNotFound, trackID, "候选已失效，请重新搜索")
	}

	raw, err := e.reg.Detail(ctx, cand)
	if err != nil {
		return nil, provider.AsModelError(err)
	}

	detail := &model.CandidateDetail{Candidate: cand}
	// 能力开关在预览层就生效：用户关掉"标签"后不该在预览里
	// 看到一堆灰掉却仍可点"应用"的字段。
	if e.reg.CapabilityEnabled(cand.ProviderID, model.CapabilityTags) {
		detail.Tags = raw.Tags
	}
	if len(raw.Cover) > 0 && e.reg.CapabilityEnabled(cand.ProviderID, model.CapabilityCover) {
		detail.Cover = &model.CoverData{
			MIME:   raw.CoverMIME,
			Base64: encodeBase64(raw.Cover),
			Size:   len(raw.Cover),
		}
	}
	if strings.TrimSpace(raw.Lyrics) != "" && e.reg.CapabilityEnabled(cand.ProviderID, model.CapabilityLyrics) {
		detail.Lyrics = &model.LyricsData{
			Text:   raw.Lyrics,
			Timed:  looksTimed(raw.Lyrics),
			Source: cand.ProviderName,
		}
	}

	e.mu.Lock()
	e.putDetailLocked(candidateID, detailEntry{detail: detail, at: time.Now()})
	e.mu.Unlock()

	return detail, nil
}

// Apply 把候选整体写进内存（不落盘）。
//
// 保留这个签名是为了"一次应用全部内容"的旧路径与测试；
// 需要只写某一类内容的调用方（加入标题/封面/歌词）走 ApplyParts。
func (e *Engine) Apply(store *library.Store, trackID, candidateID, strategy string, fields []string, keepOriginalCover bool) (*model.ApplyResult, error) {
	return e.ApplyParts(store, trackID, candidateID, strategy, fields, keepOriginalCover, nil)
}

// ApplyParts 只应用 parts 指定的部分：tags / cover / lyrics 的任意子集。
//
// 三种策略的差别只在于"哪些字段允许写"，其余逻辑共用，
// 避免三份相似代码各自漂移。
func (e *Engine) ApplyParts(store *library.Store, trackID, candidateID, strategy string, fields []string, keepOriginalCover bool, parts []string) (*model.ApplyResult, error) {
	want := applyPartsOf(parts)
	switch strategy {
	case model.StrategyOverwrite, model.StrategyFillEmpty, model.StrategySelected:
	default:
		return nil, model.NewError(model.CodeInvalidInput, strategy, "未知的合并策略").
			WithHint("请选择全量覆盖、仅填补空字段或按勾选字段写入")
	}
	// 勾选策略下一个字段都没勾，等于什么都不做。直接报错而不是静默返回
	// 空结果，否则用户会以为"应用成功了"。
	// 只写封面/歌词时不适用：那条路径本来就不带字段清单。
	if strategy == model.StrategySelected && len(fields) == 0 && want[model.PartTags] {
		return nil, model.NewError(model.CodeInvalidInput, trackID, "没有勾选任何字段")
	}

	detail, err := e.Preview(context.Background(), trackID, candidateID)
	if err != nil {
		return nil, err
	}

	current, err := store.Detail(trackID)
	if err != nil {
		return nil, err
	}

	selected := map[string]bool{}
	for _, f := range fields {
		selected[f] = true
	}

	var applied []string
	pid := detail.Candidate.ProviderID
	// 能力开关是最终裁决：即使预览里漏了过滤，这里也不会把
	// 用户明确关掉的封面/歌词/标签写进文件。
	if want[model.PartTags] && e.reg.CapabilityEnabled(pid, model.CapabilityTags) {
		patch, changed := buildPatch(detail.Tags, current.Tags, strategy, selected)
		// 空补丁不跳过：ApplyPatch 对"全 nil"就是一次空操作，
		// 多加一处判断只会让"改封面但没改字段"的分支更容易写错。
		if _, dirty, err := store.ApplyPatch(trackID, patch); err != nil {
			return nil, err
		} else if dirty {
			applied = append(applied, changed...)
		}
	}

	// 封面：保留原封面开关优先于合并策略（需求 8.1 附加规则）。
	if want[model.PartCover] && detail.Cover != nil && !keepOriginalCover && e.reg.CapabilityEnabled(pid, model.CapabilityCover) {
		hasCover := len(current.Pictures) > 0
		if strategy != model.StrategyFillEmpty || !hasCover {
			if data, decErr := decodeBase64(detail.Cover.Base64); decErr == nil && len(data) > 0 {
				if _, err := store.StageCover(trackID, data, e.coverOptions()); err == nil {
					applied = append(applied, "cover")
				}
			}
		}
	}

	// 歌词：仅填补空字段时不覆盖已有歌词。
	if want[model.PartLyrics] && detail.Lyrics != nil && strings.TrimSpace(detail.Lyrics.Text) != "" && e.reg.CapabilityEnabled(pid, model.CapabilityLyrics) {
		if strategy != model.StrategyFillEmpty || strings.TrimSpace(currentLyrics(store, trackID)) == "" {
			if _, err := store.StageLyrics(trackID, detail.Lyrics.Text); err == nil {
				applied = append(applied, "lyrics")
			}
		}
	}

	// 用服务端真实的脏状态收尾：上面的 staging 调用可能因格式不支持而失败，
	// 那时 Applied 为空、Dirty 也必须是 false，界面才不会出现"标了星号却存不出东西"。
	after, err := store.Detail(trackID)
	if err != nil {
		return nil, err
	}
	return &model.ApplyResult{Applied: applied, Track: after, Dirty: len(applied) > 0}, nil
}

// applyPartsOf 把部件清单归一成集合。空清单表示三类全写，
// 与"一次性应用整条候选"的旧行为保持一致；未知部件忽略而不是报错，
// 避免前端多传一个将来才支持的部件就整次失败。
func applyPartsOf(parts []string) map[string]bool {
	all := map[string]bool{
		model.PartTags:   true,
		model.PartCover:  true,
		model.PartLyrics: true,
	}
	if len(parts) == 0 {
		return all
	}
	out := make(map[string]bool, len(parts))
	for _, p := range parts {
		if all[p] {
			out[p] = true
		}
	}
	if len(out) == 0 {
		return all
	}
	return out
}

// buildPatch 依据策略生成补丁。只写非空值：
// 源没有返回的字段（零值）不该把用户原有内容清空。
func buildPatch(src, current model.TagFields, strategy string, selected map[string]bool) (model.FieldPatch, []string) {
	var p model.FieldPatch
	var changed []string

	str := func(field string, value, cur string, set func(*string)) {
		if value == "" {
			return
		}
		if strategy == model.StrategyFillEmpty && cur != "" {
			return
		}
		// 字段清单非空时一律只看清单：这样 fillEmpty 也能限定到
		// "策略里允许补空的字段"，而不是把候选的每个空字段都填进去。
		if len(selected) > 0 && !selected[field] {
			return
		}
		v := value
		set(&v)
		changed = append(changed, field)
	}
	num := func(field string, value, cur int, set func(*int)) {
		if value <= 0 {
			return
		}
		if strategy == model.StrategyFillEmpty && cur > 0 {
			return
		}
		if len(selected) > 0 && !selected[field] {
			return
		}
		v := value
		set(&v)
		changed = append(changed, field)
	}

	str("title", src.Title, current.Title, func(v *string) { p.Title = v })
	str("artist", src.Artist, current.Artist, func(v *string) { p.Artist = v })
	str("album", src.Album, current.Album, func(v *string) { p.Album = v })
	str("albumArtist", src.AlbumArtist, current.AlbumArtist, func(v *string) { p.AlbumArtist = v })
	str("composer", src.Composer, current.Composer, func(v *string) { p.Composer = v })
	str("lyricist", src.Lyricist, current.Lyricist, func(v *string) { p.Lyricist = v })
	str("genre", src.Genre, current.Genre, func(v *string) { p.Genre = v })
	str("comment", src.Comment, current.Comment, func(v *string) { p.Comment = v })
	num("year", src.Year, current.Year, func(v *int) { p.Year = v })
	num("trackNumber", src.TrackNumber, current.TrackNumber, func(v *int) { p.TrackNumber = v })
	num("trackTotal", src.TrackTotal, current.TrackTotal, func(v *int) { p.TrackTotal = v })
	num("discNumber", src.DiscNumber, current.DiscNumber, func(v *int) { p.DiscNumber = v })
	num("discTotal", src.DiscTotal, current.DiscTotal, func(v *int) { p.DiscTotal = v })

	return p, changed
}

func (e *Engine) findCandidate(trackID, candidateID string) (model.MatchCandidate, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()

	entry, ok := e.cache[trackID]
	if !ok {
		return model.MatchCandidate{}, false
	}
	for _, c := range entry.candidates {
		if c.ID == candidateID {
			return c, true
		}
	}
	return model.MatchCandidate{}, false
}

func (e *Engine) putCandidatesLocked(trackID string, entry candidateEntry) {
	if _, exists := e.cache[trackID]; !exists {
		if len(e.cacheSeq) >= cacheLimit {
			oldest := e.cacheSeq[0]
			e.cacheSeq = e.cacheSeq[1:]
			delete(e.cache, oldest)
		}
		e.cacheSeq = append(e.cacheSeq, trackID)
	}
	e.cache[trackID] = entry
}

func (e *Engine) putDetailLocked(candidateID string, entry detailEntry) {
	if _, exists := e.details[candidateID]; !exists {
		if len(e.detailSeq) >= cacheLimit*4 {
			oldest := e.detailSeq[0]
			e.detailSeq = e.detailSeq[1:]
			delete(e.details, oldest)
		}
		e.detailSeq = append(e.detailSeq, candidateID)
	}
	e.details[candidateID] = entry
}
