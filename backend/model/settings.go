package model

// Settings 是全部应用设置的根对象。
//
// 分组顺序与接口文档第 9 章一致：前端设置页按这个顺序渲染，
// 后端新增分组时只需追加，不改变已有键，避免旧配置文件失效。
type Settings struct {
	Version   int               `json:"version"`
	Search    SearchSettings    `json:"search"`
	Providers ProvidersSettings `json:"providers"`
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
	// LastFMAPIKey 由用户自行申请填入；为空时该源自动跳过。
	LastFMAPIKey string `json:"lastfmApiKey"`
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
	Locale         string      `json:"locale"`
	Theme          string      `json:"theme"`
	CompactRows    bool        `json:"compactRows"`
	DefaultSort    SortSetting `json:"defaultSort"`
	VisibleColumns []string    `json:"visibleColumns"`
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
