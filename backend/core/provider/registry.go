package provider

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// Config 是源在运行期需要的可变参数。
//
// 单独抽出来是因为"超时、并发、API Key"都会随设置变化，
// 而源的 id、能力、限流间隔是编译期常量。
type Config struct {
	Timeout     time.Duration
	Concurrency int
	APIKey      string
}

// Configurable 由需要运行期参数的源实现。
// 不实现也不会出错，只是收不到更新（例如纯公开接口的源）。
type Configurable interface {
	Configure(Config)
}

// Registry 管理所有在线源：注册、配置、按顺序检索、失败降级。
type Registry struct {
	mu          sync.RWMutex
	providers   map[string]Provider
	order       []string
	enabled     map[string]bool
	sem         map[string]*Semaphore
	timeout     time.Duration
	concurrency int
	apiKeys     map[string]string
	allowNet    bool
	// caps 是每种能力的用户开关；nil 项按"全开"处理。
	caps map[string]map[string]bool
	// searchLimit 是每个源单次搜索的候选上限。
	searchLimit int
}

func NewRegistry() *Registry {
	return &Registry{
		providers:   map[string]Provider{},
		enabled:     map[string]bool{},
		sem:         map[string]*Semaphore{},
		timeout:     8 * time.Second,
		concurrency: 3,
		apiKeys:     map[string]string{},
		allowNet:    true,
		caps:        map[string]map[string]bool{},
		searchLimit: 10,
	}
}

// Register 注册一个源。后注册的同 ID 源会覆盖先前的，
// 便于测试里用假源替换真实实现。
func (r *Registry) Register(p Provider) {
	info := p.Info()
	r.mu.Lock()
	r.providers[info.ID] = p
	if _, ok := r.sem[info.ID]; !ok {
		r.sem[info.ID] = NewSemaphore(r.concurrency)
	}
	if _, ok := r.enabled[info.ID]; !ok {
		r.enabled[info.ID] = true
	}
	found := false
	for _, id := range r.order {
		if id == info.ID {
			found = true
			break
		}
	}
	if !found {
		r.order = append(r.order, info.ID)
	}
	r.mu.Unlock()

	if c, ok := p.(Configurable); ok {
		c.Configure(Config{Timeout: r.timeout, Concurrency: r.concurrency, APIKey: r.apiKeys[info.ID]})
	}
}

// Configure 应用设置里的源配置：开关、顺序、超时、并发、API Key。
func (r *Registry) Configure(ps model.ProvidersSettings) {
	r.mu.Lock()
	r.timeout = time.Duration(ps.TimeoutSeconds) * time.Second
	if r.timeout <= 0 {
		r.timeout = 8 * time.Second
	}
	r.concurrency = ps.Concurrency
	if r.concurrency <= 0 {
		r.concurrency = 3
	}
	r.allowNet = ps.AllowNetwork
	r.searchLimit = ps.SearchLimit
	if r.searchLimit < 1 || r.searchLimit > 50 {
		r.searchLimit = 10
	}
	r.order = normalizeOrder(ps.Order)
	for id, on := range ps.Enabled {
		r.enabled[id] = on
	}
	r.apiKeys["lastfm"] = ps.LastFMAPIKey
	r.caps = make(map[string]map[string]bool, len(ps.Capabilities))
	for id, caps := range ps.Capabilities {
		r.caps[id] = caps
	}

	// 并发上限变了要换新的信号量：旧信号量容量固定，改不了。
	for id := range r.providers {
		r.sem[id] = NewSemaphore(r.concurrency)
	}

	providers := make([]Provider, 0, len(r.providers))
	keys := make(map[string]string, len(r.providers))
	for id, p := range r.providers {
		providers = append(providers, p)
		keys[id] = r.apiKeys[id]
	}
	timeout := r.timeout
	concurrency := r.concurrency
	r.mu.Unlock()

	for _, p := range providers {
		if c, ok := p.(Configurable); ok {
			c.Configure(Config{
				Timeout:     timeout,
				Concurrency: concurrency,
				APIKey:      keys[p.Info().ID],
			})
		}
	}
}

// List 返回全部源的展示信息，按当前顺序排列。
func (r *Registry) List() []model.ProviderInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]model.ProviderInfo, 0, len(r.providers))
	for idx, id := range r.order {
		p, ok := r.providers[id]
		if !ok {
			continue
		}
		info := p.Info()
		out = append(out, model.ProviderInfo{
			ID:           info.ID,
			Name:         info.Name,
			Capabilities:       info.Capabilities,
			ActiveCapabilities: r.activeCaps(info),
			Enabled:            r.enabled[id],
			Order:        idx,
			NeedsKey:     info.NeedsKey,
			KeyPresent:   strings.TrimSpace(r.apiKeys[id]) != "",
			Note:         info.Note,
		})
	}
	return out
}

// activeCaps 返回某个源对外展示的能力开关状态。
// 只包含该源实际声明的能力，避免给 LRCLIB 显示一个永远点不动的"封面"按钮。
func (r *Registry) activeCaps(info Info) map[string]bool {
	out := make(map[string]bool, len(info.Capabilities))
	configured := r.caps[info.ID]
	for _, cap := range info.Capabilities {
		out[cap] = configured == nil || configured[cap]
	}
	return out
}

// CapabilityEnabled 判断一个源是否启用了指定能力。
// 未配置过的源按全开处理，这样旧配置文件升级后不会突然全部失效。
func (r *Registry) CapabilityEnabled(id, cap string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.capabilityEnabledLocked(id, cap)
}

func (r *Registry) capabilityEnabledLocked(id, cap string) bool {
	p, ok := r.providers[id]
	if !ok || !r.enabled[id] {
		return false
	}
	declared := false
	for _, c := range p.Info().Capabilities {
		if c == cap {
			declared = true
			break
		}
	}
	if !declared {
		return false
	}
	cfg := r.caps[id]
	return cfg == nil || cfg[cap]
}

// EnabledFor 返回"已启用且指定能力已激活"的源，按优先级排列。
// only 非空时再 intersect 一次，供"只搜某几个源"的单次调用使用。
func (r *Registry) EnabledFor(cap string, only []string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	allow := map[string]bool{}
	for _, id := range only {
		allow[id] = true
	}
	out := make([]string, 0, len(r.order))
	for _, id := range r.order {
		if len(allow) > 0 && !allow[id] {
			continue
		}
		if r.capabilityEnabledLocked(id, cap) {
			out = append(out, id)
		}
	}
	return out
}

// EnabledIDs 返回当前启用的源，按优先级排序。
// only 非空时只保留其中的源（用于"只搜这几个源"的单次调用）。
func (r *Registry) EnabledIDs(only []string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	allow := map[string]bool{}
	for _, id := range only {
		allow[id] = true
	}
	out := make([]string, 0, len(r.order))
	for _, id := range r.order {
		if _, ok := r.providers[id]; !ok {
			continue
		}
		if !r.enabled[id] {
			continue
		}
		if len(allow) > 0 && !allow[id] {
			continue
		}
		// 需要 Key 但没填的源直接跳过：请求必然失败，
		// 让它出现在失败列表里只会让用户以为是网络问题。
		if p, ok := r.providers[id]; ok && p.Info().NeedsKey && strings.TrimSpace(r.apiKeys[id]) == "" {
			continue
		}
		out = append(out, id)
	}
	return out
}

// Search 并发检索所有启用的源，返回合并后的候选与逐源失败原因。
//
// 单源失败不中断整体（FR-06-9）：失败的源进 failures，其余结果照常返回。
// SearchLimit 返回当前配置的单源候选上限。
func (r *Registry) SearchLimit() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.searchLimit
}

// Search 按指定能力检索。cap 决定哪些源参与：
// 用户关掉某个源的"标签"能力后，它就不会再出现在标签候选里。
func (r *Registry) Search(ctx context.Context, q Query, cap string, only []string, limit int) ([]model.MatchCandidate, []model.ProviderFailure) {
	if !r.networkAllowed() {
		return nil, []model.ProviderFailure{{
			ProviderID: "network",
			Code:       model.CodeNetwork,
			Reason:     "在线匹配已被关闭，可在设置中开启",
		}}
	}

	ids := r.EnabledFor(cap, only)
	if len(ids) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = r.searchLimit
	}

	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		all      []model.MatchCandidate
		failures []model.ProviderFailure
	)

	for _, id := range ids {
		p, sem, timeout := r.providerOf(id)
		if p == nil {
			continue
		}
		wg.Add(1)
		go func(p Provider, sem *Semaphore, timeout time.Duration) {
			defer wg.Done()
			info := p.Info()

			if err := sem.Acquire(ctx); err != nil {
				return
			}
			defer sem.Release()

			callCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()

			cands, err := p.Search(callCtx, q, limit)
			if err != nil {
				mu.Lock()
				failures = append(failures, model.ProviderFailure{
					ProviderID:   info.ID,
					ProviderName: info.Name,
					Code:         CodeOf(err),
					Reason:       ReasonOf(err),
				})
				mu.Unlock()
				return
			}

			converted := make([]model.MatchCandidate, 0, len(cands))
			for _, c := range cands {
				converted = append(converted, toModelCandidate(info, q, c))
			}

			mu.Lock()
			all = append(all, converted...)
			mu.Unlock()
		}(p, sem, timeout)
	}
	wg.Wait()

	// 取消时不要返回半截结果：上层会把它当成"匹配完成"。
	if ctx.Err() != nil {
		return nil, failures
	}

	sortFailures(failures)
	return Merge(all), failures
}

// Detail 取候选详情，走候选所属的源。
func (r *Registry) Detail(ctx context.Context, c model.MatchCandidate) (*Detail, error) {
	r.mu.RLock()
	p, ok := r.providers[c.ProviderID]
	timeout := r.timeout
	r.mu.RUnlock()
	if !ok {
		return nil, Fail(KindUnsupported, c.ProviderID, "该数据源未注册", nil)
	}

	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	return p.Detail(callCtx, Candidate{
		ProviderID: c.ProviderID,
		ReleaseID:  releaseIDOf(c.ID),
		Title:      c.Title,
		Artist:     c.Artist,
		Album:      c.Album,
		Duration:   FormatDuration(c.DurationSec),
		CoverURL:   coverURLOf(c.ID),
	})
}

func (r *Registry) providerOf(id string) (Provider, *Semaphore, time.Duration) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[id]
	if !ok {
		return nil, nil, 0
	}
	return p, r.sem[id], r.timeout
}

func (r *Registry) networkAllowed() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.allowNet
}

// candidateID 用 "源:发布ID" 的形式构造候选 ID。
// 前缀是必须的：不同源的发布 ID 可能撞车，而应用时需要知道去哪个源取详情。
func candidateID(providerID, releaseID string) string {
	return providerID + ":" + releaseID
}

// 详情线索（如封面地址）不放进 model，避免前端依赖第三方 URL 结构；
// 这里通过候选 ID 携带，Detail 时再拆开。
const releaseSeparator = "\x1f"

func releaseIDOf(id string) string {
	if i := strings.Index(id, ":"); i >= 0 {
		rest := id[i+1:]
		if j := strings.Index(rest, releaseSeparator); j >= 0 {
			return rest[:j]
		}
		return rest
	}
	return id
}

func coverURLOf(id string) string {
	if i := strings.Index(id, releaseSeparator); i >= 0 {
		return id[i+len(releaseSeparator):]
	}
	return ""
}

func toModelCandidate(info Info, q Query, c Candidate) model.MatchCandidate {
	out := model.MatchCandidate{
		ID:           candidateID(c.ProviderID, c.ReleaseID),
		ProviderID:   info.ID,
		ProviderName: info.Name,
		Title:        c.Title,
		Artist:       c.Artist,
		Album:        c.Album,
		Year:         c.Year,
		TrackNumber:  c.TrackNumber,
		DurationSec:  c.Duration.Seconds(),
		HasCover:     c.HasCover,
		HasLyrics:    c.HasLyrics,
		Provenance:   []string{info.Name},
	}
	if c.CoverURL != "" {
		out.ID += releaseSeparator + c.CoverURL
	}
	out.Score = Score(q, out)
	return out
}

func normalizeOrder(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, id := range in {
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func sortFailures(f []model.ProviderFailure) {
	sort.SliceStable(f, func(i, j int) bool { return f[i].ProviderID < f[j].ProviderID })
}
