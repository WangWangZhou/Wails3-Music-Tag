package model

// Settings 是全部应用设置的根对象。
//
// 分组顺序与接口文档第 9 章一致：前端设置页按这个顺序渲染，
// 后端新增分组时只需追加，不改变已有键，避免旧配置文件失效。
type Settings struct {
	Version   int               `json:"version"`
	Search    SearchSettings    `json:"search"`
	Providers ProvidersSettings `json:"providers"`
	Match     MatchSettings     `json:"match"`
	Lyrics    LyricsSettings    `json:"lyrics"`
	Cover     CoverSettings     `json:"cover"`
	Write     WriteSettings     `json:"write"`
	UI        UISettings        `json:"ui"`
	History   HistorySettings   `json:"history"`
}

// SearchSettings 是搜索默认值。界面上的临时输入不落盘，
// 这里只保存"下次打开还应该记得"的部分。
type SearchSettings struct {
	DefaultFields   []string `json:"defaultFields"`
	CaseSensitive   bool     `json:"caseSensitive"`
	IncludeFileName bool     `json:"includeFileName"`
}

// ProvidersSettings 是在线源配置。
//
// 顺序即优先级：降级链按 Order 依次请求，Enabled 只是总开关，
// 两者分开是为了让用户"关掉一个源"时不用重排整个列表。
type ProvidersSettings struct {
	Order          []string        `json:"order"`
	Enabled        map[string]bool `json:"enabled"`
	AllowNetwork   bool            `json:"allowNetwork"`
	TimeoutSeconds int             `json:"timeoutSeconds"`
	Concurrency    int             `json:"concurrency"`
	// SearchLimit 是单次搜索每个源最多返回多少条候选，1–50。
	// 候选太多时用户要翻很久，太少又容易漏掉正确版本。
	SearchLimit int `json:"searchLimit"`
	// Capabilities 是每个源的三类能力开关：tags/cover/lyrics。
	// 只有"源已启用 && 对应能力已激活"时该能力才真正参与搜索，
	// 前端按钮只是这个状态的视图，不做最终裁决。
	Capabilities map[string]map[string]bool `json:"capabilities"`
	// LastFMAPIKey 由用户自行申请填入；为空时该源自动跳过。
	// 保留这个旧键，是为了兼容已经手写过配置的升级用户。
	LastFMAPIKey string `json:"lastfmApiKey"`
	// APIKeys 是通用的"源 -> API Key"映射。
	// 新增需要 Key 的源时只加这里的一项，不必再改设置结构。
	APIKeys map[string]string `json:"apiKeys"`
}

// MatchFieldRule 是一个字段在「匹配策略」里的写入规则。
//
// Enabled 为假表示该字段完全不让匹配写入；Overwrite 为假表示只在原值为空时写。
// 两者分开是因为"不要这个字段"和"要、但别覆盖我手动改过的"是两种不同需求。
type MatchFieldRule struct {
	Enabled   bool `json:"enabled"`
	Overwrite bool `json:"overwrite"`
}

// MatchSettings 是「匹配策略」面板的持久化内容。
//
// 它约束"整体应用"（应用到内存、组合标签源、自动匹配）；
// 用户逐个点"加入"是显式动作，不受 Enabled 限制——点了却没反应
// 比多写一个字段更让人困惑。
type MatchSettings struct {
	Fields map[string]MatchFieldRule `json:"fields"`
	// SkipInstrumental 为真时，标题含 instrumental / off vocal / 伴奏 等
	// 关键词的曲目不下载歌词：这类曲目本来就没有歌词，搜到的多半是错配。
	SkipInstrumental bool `json:"skipInstrumental"`
}

// LyricsSettings 是歌词相关默认值。
type LyricsSettings struct {
	DefaultEncoding string   `json:"defaultEncoding"`
	PreferSynced    bool     `json:"preferSynced"`
	CleanOps        []string `json:"cleanOps"`
}

// ResizeSettings 是封面压缩参数。
type ResizeSettings struct {
	Enabled   bool     `json:"enabled"`
	MaxBytes  int      `json:"maxBytes"`
	MaxWidth  int      `json:"maxWidth"`
	MaxHeight int      `json:"maxHeight"`
	Formats   []string `json:"formats"`
}

type CoverSettings struct {
	Resize ResizeSettings `json:"resize"`
	// KeepOriginal 优先级高于合并策略：为真时匹配结果不覆盖已有封面。
	KeepOriginal bool `json:"keepOriginal"`
}

// WriteSettings 是写盘策略。
type WriteSettings struct {
	ID3Version string `json:"id3Version"`
	KeepMtime  bool   `json:"keepMtime"`
	Backup     bool   `json:"backup"`
	RetryCount int    `json:"retryCount"`
}

type SortSetting struct {
	Field string `json:"field"`
	Desc  bool   `json:"desc"`
}

type UISettings struct {
	Locale      string      `json:"locale"`
	Theme       string      `json:"theme"`
	CompactRows bool        `json:"compactRows"`
	DefaultSort SortSetting `json:"defaultSort"`
	// ColumnOrder 是所有列的完整顺序（含隐藏列），VisibleColumns 是其中可见的子集。
	// 两者分开是为了让用户隐藏一列后再显示时，它仍回到原来的位置。
	ColumnOrder    []string       `json:"columnOrder"`
	VisibleColumns []string       `json:"visibleColumns"`
	ColumnWidths   map[string]int `json:"columnWidths"`
	// ColumnWidthMode 取 "auto" 或 "fixed"。
	// auto 按窗口宽度拉伸列宽，默认铺满；fixed 保留像素宽度，列多时横向滚动。
	ColumnWidthMode string `json:"columnWidthMode"`
	// EditorSide 是标签编辑卡片停靠的一侧，取 "right"（默认）或 "left"。
	// 放在设置里而不是 localStorage：布局偏好要跟配置一起走，
	// 与列宽同一个理由。
	EditorSide string `json:"editorSide"`
	// ToolbarMode 是工具栏按钮的呈现方式：
	// icon（仅图标）、iconText（图标 + 文字）、text（仅文字）。
	// 默认 iconText —— 纯图标的工具栏不悬停就看不出每个按钮做什么。
	ToolbarMode string `json:"toolbarMode"`
}

// HistorySettings 是历史快照的容量与内容策略。
//
// 封面以内容寻址方式单独存放，故容量要按"数据库 + blob"两部分统计。
type HistorySettings struct {
	LimitBytes  int64 `json:"limitBytes"`
	StoreCover  bool  `json:"storeCover"`
	StoreLyrics bool  `json:"storeLyrics"`
	// MaxSnapshotBytes 是单批快照的体积预警阈值，超过时先弹确认。
	MaxSnapshotBytes int64 `json:"maxSnapshotBytes"`
}
