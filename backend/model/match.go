package model

// ProviderCapability 声明一个在线源能提供什么。
// 用字符串而不是位掩码：绑定层直接给前端展示，用户看得懂"标签/封面/歌词"。
const (
	CapabilityTags   = "tags"
	CapabilityCover  = "cover"
	CapabilityLyrics = "lyrics"
)

// ProviderConfigField 描述设置弹窗里要填的一项。
// 标签与提示只给翻译键，界面语言由前端决定，后端不拼多语言文案。
type ProviderConfigField struct {
	Key            string `json:"key"`
	LabelKey       string `json:"labelKey"`
	PlaceholderKey string `json:"placeholderKey"`
	Secret         bool   `json:"secret"`
	Configured     bool   `json:"configured"`
}

// ProviderInfo 是设置页与候选列表要显示的数据源信息。
type ProviderInfo struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Capabilities []string `json:"capabilities"`
	// ActiveCapabilities 是用户实际激活的能力（键为能力名）。
	// 真正生效条件 = Enabled && 源声明该能力 && 这里的对应值为 true。
	ActiveCapabilities map[string]bool `json:"activeCapabilities"`
	Enabled            bool            `json:"enabled"`
	Order              int             `json:"order"`
	// NeedsKey 为真的源必须由用户填写自己的 API Key 才能工作。
	NeedsKey   bool `json:"needsKey"`
	KeyPresent bool `json:"keyPresent"`
	// Configured 表示配置已就绪（目前等价于需要 Key 的源已经填了 Key）。
	Configured bool `json:"configured"`
	// Ready 表示这个源当前具备联网检索资格：
	// 允许联网 && 已勾选 && 配置就绪 && 至少有一项能力激活。
	Ready bool `json:"ready"`
	// ConfigFields 供设置弹窗渲染；没有可配置项的源返回空数组。
	ConfigFields []ProviderConfigField `json:"configFields"`
	// Note 是合规或使用说明，展示在开关下方。
	Note string `json:"note,omitempty"`
}

// SearchQuery 是在线查询的唯一入参。
//
// 这个结构里刻意只有文本与数字，没有路径也没有字节：
// 隐私底线（只提交必要的文本条件）靠类型来保证，而不是靠代码评审。
type SearchQuery struct {
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	Album       string  `json:"album"`
	DurationSec float64 `json:"durationSec"`
	TrackNumber int     `json:"trackNumber"`
}

// MatchCandidate 是一条候选结果。
type MatchCandidate struct {
	ID           string  `json:"id"`
	ProviderID   string  `json:"providerId"`
	ProviderName string  `json:"providerName"`
	Title        string  `json:"title"`
	Artist       string  `json:"artist"`
	Album        string  `json:"album"`
	Year         int     `json:"year"`
	TrackNumber  int     `json:"trackNumber"`
	DurationSec  float64 `json:"durationSec"`
	Score        float64 `json:"score"`
	HasCover     bool    `json:"hasCover"`
	HasLyrics    bool    `json:"hasLyrics"`
	// Provenance 是去重合并后仍指向这条候选的所有来源，
	// 前端据此显示"来自 MusicBrainz、iTunes"。
	Provenance []string `json:"provenance"`
}

// CandidateDetail 是候选的完整内容，用于预览与应用。
type CandidateDetail struct {
	Candidate MatchCandidate `json:"candidate"`
	Tags      TagFields      `json:"tags"`
	Cover     *CoverData     `json:"cover,omitempty"`
	Lyrics    *LyricsData    `json:"lyrics,omitempty"`
}

// MatchStrategy 是合并策略。
const (
	// StrategyOverwrite 全部覆盖：匹配到的字段直接写入。
	StrategyOverwrite = "overwrite"
	// StrategyFillEmpty 仅填补空字段。
	StrategyFillEmpty = "fillEmpty"
	// StrategySelected 只写调用方勾选的字段。
	StrategySelected = "selected"
)

// 应用部件：一次只写其中一部分。
//
// 界面上的"加入标题""加入封面""加入歌词"都是显式动作，
// 如果每次都把三类内容一起写进去，点"加入标题"会连带换掉封面和歌词，
// 用户根本看不出是哪一步改的。为空表示三类全写（旧的整体应用行为）。
const (
	PartTags   = "tags"
	PartCover  = "cover"
	PartLyrics = "lyrics"
)

// ProviderFailure 记录单个源的失败原因，用于界面上"哪个源没通"。
//
// Count 是同一个源在整批里失败的次数：批量匹配时用户关心的是
// "网易云这次整批都没通"，而不是逐条重复 200 行相同的原因。
type ProviderFailure struct {
	ProviderID   string `json:"providerId"`
	ProviderName string `json:"providerName"`
	Code         string `json:"code"`
	Reason       string `json:"reason"`
	Count        int    `json:"count,omitempty"`
}

// CandidateSearchResult 是一次搜索的完整结果。
//
// 候选与失败必须一起返回：只给候选时，用户看到空列表无法区分
// "这首歌网上确实没有"和"九个源全部超时"——前者该放弃，后者该重试。
type CandidateSearchResult struct {
	TrackID    string            `json:"trackId"`
	Candidates []MatchCandidate  `json:"candidates"`
	Failures   []ProviderFailure `json:"failures"`
}

// MediaCandidate 是"只为这首歌找歌词/封面"的检索结果。
//
// 歌词给摘要，封面直接给 Base64：前端没有任何办法把第三方图片地址
// 拼成可用请求（也刻意不暴露），所以缩略图只能由后端带回来。
type MediaCandidate struct {
	CandidateID  string  `json:"candidateId"`
	ProviderID   string  `json:"providerId"`
	ProviderName string  `json:"providerName"`
	Title        string  `json:"title"`
	Artist       string  `json:"artist"`
	Album        string  `json:"album"`
	Score        float64 `json:"score"`
	// Timed 只对歌词有意义：逐行时间轴能否跟随播放。
	Timed   bool   `json:"timed,omitempty"`
	Preview string `json:"preview,omitempty"`
	// Text 是完整歌词。Preview 是它的前 120 字摘要，列表靠摘要快速识别；
	// 详情窗要能滚动看全文，光有摘要不够，而这里的数据本来就已经取到了。
	Text   string `json:"text,omitempty"`
	MIME   string `json:"mime,omitempty"`
	Size   int    `json:"size,omitempty"`
	Base64 string `json:"base64,omitempty"`
}

// ApplyResult 是一次"应用候选"的结果。
//
// Dirty 恒为 true：应用只改内存，落盘要等用户点保存。保留这个字段
// 是为了让前端用同一套逻辑判断"有没有未保存改动"，不必为匹配单独写分支。
// Track 是应用之后的详情，前端拿它直接刷新面板，省一次往返。
type ApplyResult struct {
	Applied []string     `json:"applied"`
	Track   *TrackDetail `json:"track,omitempty"`
	Dirty   bool         `json:"dirty"`
}

// MatchReport 是批量匹配（只收集候选）的结果。
// 应用与保存发生在复核之后，所以这里没有 applied 字段。
type MatchReport struct {
	TaskID      string            `json:"taskId,omitempty"`
	Total       int               `json:"total"`
	Matched     int               `json:"matched"`
	NoCandidate int               `json:"noCandidate"`
	Failed      []ProviderFailure `json:"failed"`
	NoResult    []string          `json:"noResult"`
	// Cancelled 为真表示用户中途取消：已收集的候选仍然可用，
	// 前端应当把它们带进复核队列，而不是整批丢弃。
	Cancelled bool `json:"cancelled"`
}
