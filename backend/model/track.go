package model

// AudioFormat 是容器格式的稳定标识。
// 前端据此决定图标、可编辑能力与排序分组，不要把扩展名直接当格式用：
// 扩展名可以随便改，容器魔数不能。
type AudioFormat string

const (
	FormatMP3     AudioFormat = "mp3"
	FormatFLAC    AudioFormat = "flac"
	FormatM4A     AudioFormat = "m4a"
	FormatWAV     AudioFormat = "wav"
	FormatAIFF    AudioFormat = "aiff"
	FormatOGG     AudioFormat = "ogg"
	FormatAPE     AudioFormat = "ape"
	FormatWMA     AudioFormat = "wma"
	FormatAAC     AudioFormat = "aac"
	FormatUnknown AudioFormat = "unknown"
)

// TrackStatus 是单条曲目的元数据读取状态。
// unread 表示只做了格式嗅探，标签与属性尚未解析。
type TrackStatus string

const (
	StatusUnread TrackStatus = "unread"
	StatusReady  TrackStatus = "ready"
	StatusFailed TrackStatus = "failed"
)

// AudioProps 是音频属性。
// Probed 为 false 时其余字段一律无意义，前端必须显示占位符而不是 0，
// 否则用户会把"尚未解析"误读成"文件损坏"。
type AudioProps struct {
	Probed     bool    `json:"probed"`
	Duration   float64 `json:"duration"`   // 秒，保留三位小数
	Bitrate    int     `json:"bitrate"`    // kbps
	SampleRate int     `json:"sampleRate"` // Hz
	Channels   int     `json:"channels"`
	BitDepth   int     `json:"bitDepth"` // 位深，有损格式恒为 0
	VBR        bool    `json:"vbr"`
	Approx     bool    `json:"approx"` // 时长或码率由估算得出
}

// Track 是列表行所需的字段集合。
// Title/Artist/Album 是标签的冗余投影，只用于列表展示：
// 标签未读取时为空串，前端回落到文件名，绝不能凭文件名伪造标签。
type Track struct {
	ID       string      `json:"id"`
	Path     string      `json:"path"`
	Dir      string      `json:"dir"`
	FileName string      `json:"fileName"`
	Title    string      `json:"title"`
	Artist   string      `json:"artist"`
	Album    string      `json:"album"`
	Format   AudioFormat `json:"format"`
	Size     int64       `json:"size"`
	ModTime  int64       `json:"modTime"`
	Status   TrackStatus `json:"status"`
	ErrCode  string      `json:"errCode,omitempty"`
	ErrMsg   string      `json:"errMsg,omitempty"`
	Props    AudioProps  `json:"props"`
	TagsRead bool        `json:"tagsRead"`
	Dirty    bool        `json:"dirty"`

	// 以下是标签的冗余投影，供"按任意列排序"与表格显示使用。
	// 标签未读取时全部为空；HasCover/HasLyrics 也只在读取后才有意义。
	AlbumArtist string `json:"albumArtist"`
	Composer    string `json:"composer"`
	Lyricist    string `json:"lyricist"`
	Genre       string `json:"genre"`
	Comment     string `json:"comment"`
	Year        int    `json:"year"`
	TrackNumber int    `json:"trackNumber"`
	HasCover    bool   `json:"hasCover"`
	HasLyrics   bool   `json:"hasLyrics"`
}

// TagFields 是跨容器的统一标签模型。
// 数字字段用 int 而非指针：0 表示未设置，与"值为 0"在音乐语义上等价。
type TagFields struct {
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	Album       string `json:"album"`
	AlbumArtist string `json:"albumArtist"`
	Composer    string `json:"composer"`
	Lyricist    string `json:"lyricist"`
	Genre       string `json:"genre"`
	Comment     string `json:"comment"`
	Year        int    `json:"year"`
	TrackNumber int    `json:"trackNumber"`
	TrackTotal  int    `json:"trackTotal"`
	DiscNumber  int    `json:"discNumber"`
	DiscTotal   int    `json:"discTotal"`
}

// CoverInfo 是封面摘要。Data 只在单独取图时返回，列表里只给尺寸与 MIME。
type CoverInfo struct {
	MIME   string `json:"mime"`
	Type   int    `json:"type"`
	Size   int    `json:"size"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Capabilities 描述当前文件的能力边界，前端据此禁用入口而不是靠捕获错误。
type Capabilities struct {
	Writable     bool   `json:"writable"`
	CoverWritable bool  `json:"coverWritable"`
	ID3Version   string `json:"id3Version,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

// TrackDetail 是编辑面板的完整数据。
//
// Track 必须是命名字段而不是匿名嵌入：匿名嵌入在 Go 里会提升字段
// （detail.Path 可用），但 JSON 会把所有 Track 字段平铺到顶层。
// 前端统一按 detail.track 读取，平铺会让编辑面板永远拿不到曲目，
// 表现为"点了歌但右侧一直显示占位"。命名字段同时保留
// detail.Track.Path 的 Go 写法，现有后端代码无需改动。
type TrackDetail struct {
	Track        Track        `json:"track"`
	Tags         TagFields    `json:"tags"`
	Pictures     []CoverInfo  `json:"pictures"`
	Capabilities Capabilities `json:"capabilities"`
	Warnings     []string     `json:"warnings"`
}
