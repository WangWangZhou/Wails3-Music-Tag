package model

// SortField 是后端允许的排序字段白名单。
// 前端传来的字符串必须映射到这里，未知值一律回落到 FileName，
// 不要让任意字符串进入排序比较逻辑。
type SortField string

const (
	SortFileName   SortField = "fileName"
	SortSize       SortField = "size"
	SortDuration   SortField = "duration"
	SortBitrate    SortField = "bitrate"
	SortSampleRate SortField = "sampleRate"
	SortFormat     SortField = "format"
	SortTitle      SortField = "title"
	SortArtist     SortField = "artist"
	SortAlbum      SortField = "album"
	SortModTime    SortField = "modTime"
	// 标签与文件属性列也都可以排序：ColumnKeys 里的每一项都是合法字段。
	SortDir         SortField = "dir"
	SortAlbumArtist SortField = "albumArtist"
	SortYear        SortField = "year"
	SortTrackNumber SortField = "trackNumber"
	SortGenre       SortField = "genre"
	SortComposer    SortField = "composer"
	SortLyricist    SortField = "lyricist"
	SortComment     SortField = "comment"
	SortCover       SortField = "cover"
	SortLyrics      SortField = "lyrics"
	SortBitDepth    SortField = "bitDepth"
	SortChannels    SortField = "channels"
	SortStatus      SortField = "status"
)

// RequiresProbe 指示该排序字段是否必须先完成属性探测才有意义。
// 排序用的字段一旦缺失，行序会全部塌缩到列表尾部，看起来像 bug，
// 所以这类字段会触发一次全量补探测。
func (f SortField) RequiresProbe() bool {
	switch f {
	case SortDuration, SortBitrate, SortSampleRate, SortBitDepth, SortChannels:
		return true
	}
	return false
}

// RequiresTags 指示该排序字段是否必须先读取标签。
// 标签类排序会触发一次全量标签读取，否则未打开过详情的行
// 全都是空串，排序结果看起来就是乱的。
func (f SortField) RequiresTags() bool {
	switch f {
	case SortTitle, SortArtist, SortAlbum, SortAlbumArtist, SortYear,
		SortTrackNumber, SortGenre, SortComposer, SortLyricist, SortComment,
		SortCover, SortLyrics:
		return true
	}
	return false
}

// ImportRequest 是一次扫描导入的入参。Paths 中的目录会被递归展开，文件被直接收下。
type ImportRequest struct {
	Paths     []string `json:"paths"`
	Recursive bool     `json:"recursive"`
}

// ListQuery 是分页查询。Token 为空表示新建过滤快照；
// 复用 Token 可保证翻页期间结果集不漂移。
type ListQuery struct {
	Token   string `json:"token"`
	Offset  int    `json:"offset"`
	Limit   int    `json:"limit"`
	Keyword string `json:"keyword"`
	Format  string `json:"format"`
	Status  string `json:"status"`
	Dirty   string `json:"dirty"` // "" | "only"
	SortBy  string `json:"sortBy"`
	Desc    bool   `json:"desc"`
}

// ListResult 是一页数据。
// Probing 为 true 表示本次调用顺带触发了全量补探测，前端应展示进度而不是当作空列表。
type ListResult struct {
	Token      string  `json:"token"`
	Total      int     `json:"total"`
	Offset     int     `json:"offset"`
	Limit      int     `json:"limit"`
	Items      []Track `json:"items"`
	Probing    bool    `json:"probing"`
	DirtyCount int     `json:"dirtyCount"`
	AllProbed  bool    `json:"allProbed"`
}

// LibraryStats 用于顶栏与状态栏。
type LibraryStats struct {
	Total      int `json:"total"`
	Probed     int `json:"probed"`
	DirtyCount int `json:"dirtyCount"`
	Failed     int `json:"failed"`
}

// ScanReport 是扫描结束的汇总。
type ScanReport struct {
	TaskID  string `json:"taskId"`
	Added   int    `json:"added"`
	Skipped int    `json:"skipped"`
	Failed  int    `json:"failed"`
}

// DeleteReport 是删除文件的逐条结果。
//
// Trashed 与 Deleted 分开统计：永久删除必须出现在界面上，
// 不能让它看起来和"进回收站"是同一件事。
type DeleteReport struct {
	Trashed int             `json:"trashed"`
	Deleted int             `json:"deleted"`
	Failed  int             `json:"failed"`
	Errors  []SaveItemError `json:"errors"`
	// TrashUnavailable 为真表示回收站不可用（Linux 缺 gio、Android 无回收站等）。
	// 前端只有在它为真时才应该询问用户是否改为永久删除。
	TrashUnavailable bool `json:"trashUnavailable"`
}
