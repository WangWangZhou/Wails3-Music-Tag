package model

// CoverData 是传给前端的封面图。
//
// 用 Base64 而不是 []byte：绑定层最终也是 JSON，[]byte 会被编码成
// 数字数组或 Base64，不如显式给出 Base64，前端可以直接拼成
// data:image/jpeg;base64,... 用于 <img src>。
type CoverData struct {
	MIME   string `json:"mime"`
	Base64 string `json:"base64"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Size   int    `json:"size"`
	Type   int    `json:"type"`
	// Staged 表示这张图只是内存里的暂存值，磁盘上还是旧封面。
	// 前端据此显示"未保存"角标，避免用户以为换图已经生效。
	Staged bool `json:"staged"`
}

// LyricsData 是读取到的歌词。
type LyricsData struct {
	Text   string `json:"text"`
	Timed  bool   `json:"timed"`
	Source string `json:"source"`
	// Encoding 是导入时识别出的源编码，空串表示不是从文件导入的。
	Encoding string `json:"encoding,omitempty"`
	// Staged 表示歌词只是内存暂存，尚未写入文件。
	Staged bool `json:"staged"`
}

// StageResult 是暂存封面或歌词后的返回。
//
// 只回传受影响的曲目行与暂存内容，不回传整份 TrackDetail：
// 一张封面动辄 1MB，每次换图都塞进详情会让面板刷新变得很重。
type StageResult struct {
	Track  Track       `json:"track"`
	Cover  *CoverData  `json:"cover,omitempty"`
	Lyrics *LyricsData `json:"lyrics,omitempty"`
	Dirty  bool        `json:"dirty"`
}

// ImportLyricsResult 是导入 LRC 文件的结果。
type ImportLyricsResult struct {
	Lyrics   LyricsData `json:"lyrics"`
	FilePath string     `json:"filePath"`
}

// CleanResult 是歌词清洗或偏移的结果，供用户预览后再决定是否应用。
type CleanResult struct {
	Text       string `json:"text"`
	Clamped    int    `json:"clamped"`
	EmptyGone  int    `json:"emptyGone"`
	HeaderGone int    `json:"headerGone"`
	Reordered  bool   `json:"reordered"`
}
