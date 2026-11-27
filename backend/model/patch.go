package model

// FieldPatch 表达"只改我给的值，其余不动"。
//
// 为什么用指针而不是空串判断：本工具必须能区分"把标题改成空"和
// "不修改标题"这两件事。用空串同时表达两者，是批量编辑误删数据的
// 最常见来源——用户在批量框里只填了专辑，结果所有标题被清空。
type FieldPatch struct {
	Title       *string `json:"title"`
	Artist      *string `json:"artist"`
	Album       *string `json:"album"`
	AlbumArtist *string `json:"albumArtist"`
	Composer    *string `json:"composer"`
	Lyricist    *string `json:"lyricist"`
	Genre       *string `json:"genre"`
	Comment     *string `json:"comment"`
	Year        *int    `json:"year"`
	TrackNumber *int    `json:"trackNumber"`
	TrackTotal  *int    `json:"trackTotal"`
	DiscNumber  *int    `json:"discNumber"`
	DiscTotal   *int    `json:"discTotal"`
}

// Apply 把非 nil 的字段写入 base，返回新值。
func (p FieldPatch) Apply(base TagFields) TagFields {
	out := base
	if p.Title != nil {
		out.Title = *p.Title
	}
	if p.Artist != nil {
		out.Artist = *p.Artist
	}
	if p.Album != nil {
		out.Album = *p.Album
	}
	if p.AlbumArtist != nil {
		out.AlbumArtist = *p.AlbumArtist
	}
	if p.Composer != nil {
		out.Composer = *p.Composer
	}
	if p.Lyricist != nil {
		out.Lyricist = *p.Lyricist
	}
	if p.Genre != nil {
		out.Genre = *p.Genre
	}
	if p.Comment != nil {
		out.Comment = *p.Comment
	}
	if p.Year != nil {
		out.Year = *p.Year
	}
	if p.TrackNumber != nil {
		out.TrackNumber = *p.TrackNumber
	}
	if p.TrackTotal != nil {
		out.TrackTotal = *p.TrackTotal
	}
	if p.DiscNumber != nil {
		out.DiscNumber = *p.DiscNumber
	}
	if p.DiscTotal != nil {
		out.DiscTotal = *p.DiscTotal
	}
	return out
}

// SaveOptions 是保存选项。
type SaveOptions struct {
	// ID3Version 只影响 MP3，取值 "2.3" / "2.4"，空串沿用原版本。
	ID3Version string `json:"id3Version"`
	// KeepMtime 为真时保留原修改时间，避免改标签打乱按时间排序的曲库。
	KeepMtime bool `json:"keepMtime"`
}

// SaveReport 是批量保存的汇总。失败不中断，逐条记录原因。
type SaveReport struct {
	OK     int             `json:"ok"`
	Failed int             `json:"failed"`
	Errors []SaveItemError `json:"errors"`
}

// PreviewSave 是保存前的预检结果，让用户在真正写盘之前看到会发生什么。
type PreviewSave struct {
	WillWrite []Track       `json:"willWrite"`
	Skipped   []SkipItem    `json:"skipped"`
}

// SkipItem 说明某条被跳过的原因。
type SkipItem struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// BatchResult 是内存批量编辑的结果。
// Items 只回传被改动的那几行，前端据此局部刷新，不必整页重取。
type BatchResult struct {
	Items      []Track    `json:"items"`
	DirtyCount int        `json:"dirtyCount"`
	Skipped    []SkipItem `json:"skipped"`
}

// FullPatch 把一整套字段转成"每个字段都要写"的补丁。
//
// 历史还原必须用它而不是只补非空值：快照里空着的字段意味着
// "当时没有这个标签"，还原时也要把它清掉，否则用户会得到
// "旧标题+新专辑"这种两边都不是的混合状态。
func FullPatch(t TagFields) FieldPatch {
	p := FieldPatch{
		Title:       &t.Title,
		Artist:      &t.Artist,
		Album:       &t.Album,
		AlbumArtist: &t.AlbumArtist,
		Composer:    &t.Composer,
		Lyricist:    &t.Lyricist,
		Genre:       &t.Genre,
		Comment:     &t.Comment,
		Year:        &t.Year,
		TrackNumber: &t.TrackNumber,
		TrackTotal:  &t.TrackTotal,
		DiscNumber:  &t.DiscNumber,
		DiscTotal:   &t.DiscTotal,
	}
	return p
}

// HistoryPage 是历史批次的分页结果。
type HistoryPage struct {
	Items []HistoryBatch `json:"items"`
	Total int            `json:"total"`
}
