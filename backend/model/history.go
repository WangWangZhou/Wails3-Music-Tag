package model

// HistoryEntry 是一次写盘之前捕获的"原样"。
//
// 只在真正写盘时捕获：用户改了半天不保存，不应该占用历史容量。
// Cover 为空表示原本没有封面，这与"有封面但读取失败"是两件事，
// 所以另设 HasCover 而不是靠 len(Cover) 判断。
type HistoryEntry struct {
	TrackID   string
	Path      string
	Tags      TagFields
	Cover     []byte
	CoverMIME string
	HasCover  bool
	Lyrics    string
}

// HistoryBatch 是一次保存操作（可能包含多条曲目）。
type HistoryBatch struct {
	ID        int64  `json:"id"`
	CreatedAt int64  `json:"createdAt"`
	Op        string `json:"op"`
	Note      string `json:"note"`
	Count     int    `json:"count"`
	// TrackHint 是批次内第一条曲目的显示名，列表里用来"认出这是哪次保存"。
	TrackHint string `json:"trackHint"`
}

// HistoryItem 是批次里的一条快照。
//
// 不携带封面字节与歌词全文：列表页只需要"有没有、多大"，
// 真正还原时才按需读取，否则一次列 200 条会把几十 MB 塞进绑定层。
type HistoryItem struct {
	ID        int64     `json:"id"`
	BatchID   int64     `json:"batchId"`
	Path      string    `json:"path"`
	Tags      TagFields `json:"tags"`
	HasCover  bool      `json:"hasCover"`
	CoverSize int       `json:"coverSize"`
	HasLyrics bool      `json:"hasLyrics"`
	LyricsLen int       `json:"lyricsLen"`
	// Captured 为假表示这条快照只存了字段（设置里关了封面/歌词）。
	Captured bool `json:"captured"`
	// Missing 表示快照记录的原路径已不存在（文件被移走或删除）。
	Missing bool `json:"missing"`
}

// HistoryStats 是历史占用的可见数字。设置里配了上限，
// 界面上必须能回答"现在用了多少、还剩多少"。
type HistoryStats struct {
	Batches    int   `json:"batches"`
	Snapshots  int   `json:"snapshots"`
	DBBytes    int64 `json:"dbBytes"`
	BlobBytes  int64 `json:"blobBytes"`
	TotalBytes int64 `json:"totalBytes"`
	LimitBytes int64 `json:"limitBytes"`
}

// RestoreReport 是"还原一次保存"的结果。
//
// 还原只写回暂存区，仍需一次 SaveTracks 才落盘——这样还原本身
// 也会生成一条新的历史，用户误还原时还能退回去。
type RestoreReport struct {
	Staged      int        `json:"staged"`
	CoverStaged int        `json:"coverStaged"`
	LyricsStaged int       `json:"lyricsStaged"`
	Skipped     []SkipItem `json:"skipped"`
	// NeedsSave 恒为 true，前端据此提示"记得保存"。
	NeedsSave bool `json:"needsSave"`
}
