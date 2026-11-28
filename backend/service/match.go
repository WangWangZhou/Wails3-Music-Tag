package service

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/cover"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/match"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/settings"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// MatchService 是在线匹配的对外接口。
//
// 三条不变量贯穿整个文件：
//  1. 只有"网络读取"，没有"写盘"。应用候选一律落到 store 的暂存区，
//     由 TagService.SaveTracks 统一提交；
//  2. 批量匹配只收集候选，不做任何应用，复核发生在 MatchQueue 界面；
//  3. 搜索条件只包含标题/艺人/专辑/时长，绝不带上文件路径或字节。
type MatchService struct {
	store    *library.Store
	engine   *match.Engine
	settings *settings.Manager
	tasks    *task.Manager
	logger   *slog.Logger

	// appliedSeq 记录已经应用到注册表上的设置代数。
	// 用原子量而不是加锁：读它发生在每次搜索的入口，是热路径。
	appliedSeq atomic.Uint64

	// reports 保存最近的批量匹配结果，供前端刷新后重新取。
	// 有上限：这是一份"便于回看"的缓存，不是审计日志。
	mu      sync.Mutex
	reports map[string]model.MatchReport
	order   []string
}

const reportLimit = 20

func NewMatchService(store *library.Store, engine *match.Engine, mgr *settings.Manager, tasks *task.Manager, logger *slog.Logger) *MatchService {
	s := &MatchService{
		store:    store,
		engine:   engine,
		settings: mgr,
		tasks:    tasks,
		logger:   logger,
		reports:  map[string]model.MatchReport{},
	}
	// 启动即应用一次：否则第一次搜索会用构造函数里的默认超时与并发，
	// 用户改过的值要等到下次改设置才生效。
	s.syncConfig()
	return s
}

// syncConfig 把最新设置应用到注册表与引擎。
//
// 做成"用时同步"而不是"设置变更时回调"，是为了少一条跨组件的订阅关系：
// 设置由 SettingsService 写，若还要它反过来通知匹配服务，就出现了双向依赖，
// 而这条依赖一旦漏接，表现是"改了设置但匹配行为没变"，几乎无法从现象定位。
func (s *MatchService) syncConfig() {
	seq := s.settings.Seq()
	if seq == s.appliedSeq.Load() {
		return
	}

	next := s.settings.Get()
	s.engine.Registry().Configure(next.Providers)

	opt := cover.Options{
		MaxBytes:  next.Cover.Resize.MaxBytes,
		MaxWidth:  next.Cover.Resize.MaxWidth,
		MaxHeight: next.Cover.Resize.MaxHeight,
	}
	// 用户关掉压缩时不能把三个上限都留成 0：cover.Options 会把 <=0
	// 当"未设置"而回落到默认值，等于"关掉也没用"。给一个足够大的值。
	if !next.Cover.Resize.Enabled {
		opt = cover.Options{MaxBytes: 16 << 20, MaxWidth: 8000, MaxHeight: 8000}
	}
	s.engine.SetCoverOptions(opt)

	s.appliedSeq.Store(seq)
}

// ListProviders 返回全部在线源的当前状态。
//
// 这里必须同步一次设置：前端改完能力开关后只更新 settings，
// 若列表接口继续读旧 Registry，按钮颜色要等到下次搜索才变，
// 用户会以为点击没生效。
func (s *MatchService) ListProviders() ([]model.ProviderInfo, error) {
	s.syncConfig()
	return s.engine.Registry().List(), nil
}

// UpdateProviders 更新启用集合与优先顺序。
//
// enabled 是"启用集合的全集"而不是增量：前端整份提交，后端整份覆盖。
// 用增量就得处理"重复启用、漏删除"的一致性问题，而这份数据只有九项。
func (s *MatchService) UpdateProviders(enabled []string, order []string) ([]model.ProviderInfo, error) {
	known := map[string]bool{}
	for _, p := range s.engine.Registry().List() {
		known[p.ID] = true
	}

	flag := map[string]bool{}
	for _, id := range enabled {
		if !known[id] {
			return nil, model.NewError(model.CodeInvalidInput, id, "未知的在线源")
		}
		flag[id] = true
	}
	for _, id := range order {
		if !known[id] {
			return nil, model.NewError(model.CodeInvalidInput, id, "未知的在线源")
		}
	}

	if _, err := s.settings.Update(map[string]any{
		"providers": map[string]any{
			"enabled": flag,
			"order":   order,
		},
	}); err != nil {
		return nil, err
	}
	s.syncConfig()
	return s.engine.Registry().List(), nil
}

// ResetProviders 恢复在线源的默认开关与顺序。
func (s *MatchService) ResetProviders() ([]model.ProviderInfo, error) {
	if _, err := s.settings.Reset("providers"); err != nil {
		return nil, err
	}
	s.syncConfig()
	return s.engine.Registry().List(), nil
}

// SetProviderKey 写入某个源的 API Key，并返回刷新后的源状态。
//
// 只处理声明了 NeedsKey 的源；普通源没有可填写的凭据，
// 误调用应当报错，避免前端拼错 id 后静默写入一条永远用不到的配置。
func (s *MatchService) SetProviderKey(id, key string) ([]model.ProviderInfo, error) {
	s.syncConfig()
	id = strings.TrimSpace(id)
	key = strings.TrimSpace(key)

	var target *model.ProviderInfo
	list := s.engine.Registry().List()
	for i := range list {
		if list[i].ID == id {
			target = &list[i]
			break
		}
	}
	if target == nil {
		return nil, model.NewError(model.CodeInvalidInput, id, "未知的在线源")
	}
	if !target.NeedsKey {
		return nil, model.NewError(model.CodeInvalidInput, id, "该数据源不需要 API Key")
	}

	providers := map[string]any{
		"apiKeys": map[string]any{id: key},
	}
	// 兼容旧配置：Last.fm 仍同步写回原来的键。
	if id == "lastfm" {
		providers["lastfmApiKey"] = key
	}
	if _, err := s.settings.Update(map[string]any{"providers": providers}); err != nil {
		return nil, err
	}
	s.syncConfig()
	return s.engine.Registry().List(), nil
}

// SearchCandidates 检索单个曲目的候选。
//
// 同步返回而不派发任务：九个源是并发的，最坏耗时等于单个源的超时（默认 8 秒），
// 对一次点击来说完全可接受；派发任务反而要求前端再订阅一次结果事件。
func (s *MatchService) SearchCandidates(trackID string, providerIDs []string) (*model.CandidateSearchResult, error) {
	s.syncConfig()
	ctx := context.Background()
	cands, failures, err := s.engine.SearchTrack(ctx, s.store, trackID, model.CapabilityTags, providerIDs, 0)
	if err != nil {
		return nil, err
	}
	if err := s.firstFailure(failures); err != nil {
		// 全部源都失败时不能返回空列表了事：用户会以为这首歌网上没有。
		if len(cands) == 0 {
			return nil, err
		}
	}
	return &model.CandidateSearchResult{TrackID: trackID, Candidates: cands, Failures: failures}, nil
}

// GetCandidates 只读缓存，不触发网络。前端切回列表时靠它恢复状态。
func (s *MatchService) GetCandidates(trackID string) (*model.CandidateSearchResult, error) {
	if _, ok := s.store.Get(trackID); !ok {
		return nil, model.NewError(model.CodeNotFound, trackID, "曲目已不在列表中")
	}
	cands, failures := s.engine.Candidates(trackID)
	return &model.CandidateSearchResult{TrackID: trackID, Candidates: cands, Failures: failures}, nil
}

// PreviewCandidate 取候选全文，用于预览面板。
func (s *MatchService) PreviewCandidate(trackID, candidateID string) (*model.CandidateDetail, error) {
	return s.engine.Preview(context.Background(), trackID, candidateID)
}

// ApplyCandidate 把候选写进内存。fields 只在 strategy=selected 时生效。
//
// parts 限定写哪几类内容（tags/cover/lyrics），为空表示三类全写。
// 界面上的"加入标题"会传 strategy=selected、fields=[title]、parts=[tags]，
// 这样点一个字段不会顺手把封面和歌词也换掉。
func (s *MatchService) ApplyCandidate(trackID, candidateID, strategy string, fields []string, parts []string) (*model.ApplyResult, error) {
	s.syncConfig()
	next := s.settings.Get()
	return s.engine.ApplyParts(s.store, trackID, candidateID, strategy, fields, next.Cover.KeepOriginal, parts)
}

// ApplyMedia 只应用歌词或封面。kind 取 "lyrics" 或 "cover"。
func (s *MatchService) ApplyMedia(trackID, candidateID, kind string) (*model.ApplyResult, error) {
	return s.engine.ApplyMedia(s.store, trackID, candidateID, kind)
}

// SearchLyrics 只为当前曲目找歌词。
func (s *MatchService) SearchLyrics(trackID string, providerIDs []string) ([]model.MediaCandidate, error) {
	s.syncConfig()
	// 纯音乐/伴奏类曲目本来就没有歌词，搜到的多半是别的歌的错配。
	// 命中标记时直接返回空列表，连网络请求都不发。
	if s.settings.Get().Match.SkipInstrumental {
		if track, ok := s.store.Get(trackID); ok && looksInstrumental(track.Title) {
			return []model.MediaCandidate{}, nil
		}
	}
	items, failures, err := s.engine.MediaCandidates(context.Background(), s.store, trackID, providerIDs, match.MediaLyrics)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		if err := s.firstFailure(failures); err != nil {
			return nil, err
		}
		return []model.MediaCandidate{}, nil
	}
	return items, nil
}

// SearchCover 只为当前曲目找封面。
func (s *MatchService) SearchCover(trackID string, providerIDs []string) ([]model.MediaCandidate, error) {
	s.syncConfig()
	items, failures, err := s.engine.MediaCandidates(context.Background(), s.store, trackID, providerIDs, match.MediaCover)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		if err := s.firstFailure(failures); err != nil {
			return nil, err
		}
		return []model.MediaCandidate{}, nil
	}
	return items, nil
}

// StartBatchMatch 批量收集候选。
//
// 与扫描一样是同步调用 + 进度事件：调用方拿到返回值时任务已经结束，
// 中途可以用 TaskService.Cancel 取消，取消后已收集的候选仍然有效。
func (s *MatchService) StartBatchMatch(ids []string, providerIDs []string, limit int) (*model.MatchReport, error) {
	if len(ids) == 0 {
		return nil, model.NewError(model.CodeInvalidInput, "", "没有选中任何曲目")
	}
	s.syncConfig()
	conf := s.settings.Get()
	if !conf.Providers.AllowNetwork {
		return nil, model.NewError(model.CodeNetwork, "", "在线匹配已被关闭").
			WithHint("请在设置中打开「允许联网检索」")
	}

	h, err := s.tasks.Begin(task.KindMatch, len(ids))
	if err != nil {
		return nil, busyError(err)
	}

	// 并发数取设置里的值（匹配策略面板的"网络搜索线程数"）。
	// 界面可调、后端只在归一化时夹到 1–8，避免用户把源打到限流。
	report := s.engine.Batch(h.Context(), s.store, ids, match.BatchOptions{
		Providers:   providerIDs,
		Limit:       limit,
		Concurrency: conf.Providers.Concurrency,
	}, h)

	// 取消与完成都算正常结束：取消时已收集的候选仍然有效，
	// 报成"失败"会让前端把结果整批丢掉，用户白等一场。
	if report.Cancelled {
		h.Finish(model.TaskStatusCancelled, "")
	} else {
		h.Finish(model.TaskStatusDone, "")
	}

	report.TaskID = h.ID()
	s.putReport(report)

	if s.logger != nil {
		s.logger.Info("批量匹配完成",
			"total", report.Total, "matched", report.Matched,
			"noCandidate", report.NoCandidate, "cancelled", report.Cancelled)
	}
	return &report, nil
}

// GetMatchReport 取已完成的批量匹配结果。
func (s *MatchService) GetMatchReport(taskID string) (*model.MatchReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.reports[taskID]
	if !ok {
		return nil, model.NewError(model.CodeNotFound, taskID, "匹配结果已失效，请重新收集候选").
			WithHint("候选只保留在内存中，重启应用后需要重新匹配")
	}
	return &r, nil
}

func (s *MatchService) putReport(r model.MatchReport) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.reports[r.TaskID]; !exists {
		if len(s.order) >= reportLimit {
			delete(s.reports, s.order[0])
			s.order = s.order[1:]
		}
		s.order = append(s.order, r.TaskID)
	}
	s.reports[r.TaskID] = r
}

// firstFailure 把所有源失败归并成一个对用户可解释的错误。
//
// 优先报限流与鉴权：这两类用户自己能解决（等一会儿、去填 Key），
// 而"超时"多半只能重试，放在后面。
func (s *MatchService) firstFailure(failures []model.ProviderFailure) error {
	if len(failures) == 0 {
		return nil
	}
	pick := failures[0]
	rank := func(code string) int {
		switch code {
		case model.CodeRateLimited:
			return 0
		case model.CodePermission:
			return 1
		case model.CodeNetwork:
			return 2
		default:
			return 3
		}
	}
	for _, f := range failures[1:] {
		if rank(f.Code) < rank(pick.Code) {
			pick = f
		}
	}

	code := pick.Code
	if code == "" {
		code = model.CodeNetwork
	}
	obj := pick.ProviderName
	if obj == "" {
		obj = pick.ProviderID
	}
	reason := pick.Reason
	if reason == "" {
		reason = "所有在线源都没有返回结果"
	}
	return model.NewError(code, obj, reason)
}

// instrumentalMarkers 是"这首本来就没歌词"的标题标记。
//
// 只做小写包含匹配：这些词几乎不会出现在正常歌名里，
// 误判的代价也只是"这次没自动搜歌词"，用户仍可手动搜。
var instrumentalMarkers = []string{
	"instrumental", "off vocal", "offvocal", "karaoke",
	"伴奏", "纯音乐", "カラオケ", "インスト",
}

func looksInstrumental(title string) bool {
	t := strings.ToLower(strings.TrimSpace(title))
	if t == "" {
		return false
	}
	for _, m := range instrumentalMarkers {
		if strings.Contains(t, m) {
			return true
		}
	}
	return false
}
