package service

import (
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/textconv"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// ConvertTags 对多条曲目的文本字段做简繁转换。
//
// 只改内存：转换结果与手动编辑没有任何区别，都要经过同一次保存落盘，
// 也都会进同一条历史。若转换直接写盘，用户"看错了方向"就没有退路。
func (s *TagService) ConvertTags(ids []string, direction string, previewOnly bool) (*model.ConvertReport, error) {
	if len(ids) == 0 {
		return nil, model.NewError(model.CodeInvalidInput, "", "没有选中任何曲目")
	}
	if !textconv.Valid(direction) {
		return nil, model.NewError(model.CodeInvalidInput, direction, "未知的转换方向").
			WithHint("可选方向：s2t（简→繁）、t2s（繁→简）、s2tw（简→台正）、tw2s（台正→简）")
	}

	// 多选时先预读标签：转换是逐条比较，未读取的行会被当成空值，
	// 结果就是"转换后所有字段都变成空"这种灾难。
	if len(ids) > 1 {
		s.loadTags(ids)
	}

	report := &model.ConvertReport{
		Items:       []model.ConvertPreview{},
		Skipped:     []model.SkipItem{},
		PreviewOnly: previewOnly,
	}

	for _, id := range ids {
		detail, err := s.store.Detail(id)
		if err != nil {
			report.Skipped = append(report.Skipped, skipOf(id, err))
			continue
		}

		next, changed, err := textconv.Fields(detail.Tags, direction)
		if err != nil {
			skip := skipOf(id, err)
			report.Skipped = append(report.Skipped, skip)
			continue
		}
		if len(changed) == 0 {
			continue
		}

		if previewOnly {
			for _, field := range changed {
				report.Items = append(report.Items, model.ConvertPreview{
					ID:     id,
					Path:   detail.Track.Path,
					Field:  field,
					Before: fieldValue(detail.Tags, field),
					After:  fieldValue(next, field),
				})
			}
			continue
		}

		if _, dirty, err := s.store.ApplyPatch(id, changedPatch(next, changed)); err != nil {
			report.Skipped = append(report.Skipped, skipOf(id, err))
			continue
		} else if dirty {
			report.AppliedCount++
		}
	}

	if !previewOnly {
		report.DirtyCount = report.AppliedCount
	}
	return report, nil
}

// changedPatch 只为真正变化的字段生成写入项。
func changedPatch(next model.TagFields, changed []string) model.FieldPatch {
	var p model.FieldPatch
	for _, field := range changed {
		switch field {
		case "title":
			p.Title = &next.Title
		case "artist":
			p.Artist = &next.Artist
		case "album":
			p.Album = &next.Album
		case "albumArtist":
			p.AlbumArtist = &next.AlbumArtist
		case "composer":
			p.Composer = &next.Composer
		case "lyricist":
			p.Lyricist = &next.Lyricist
		case "genre":
			p.Genre = &next.Genre
		case "comment":
			p.Comment = &next.Comment
		}
	}
	return p
}

// fieldValue 取字段的可读值，供预览对照。
func fieldValue(t model.TagFields, field string) string {
	switch field {
	case "title":
		return t.Title
	case "artist":
		return t.Artist
	case "album":
		return t.Album
	case "albumArtist":
		return t.AlbumArtist
	case "composer":
		return t.Composer
	case "lyricist":
		return t.Lyricist
	case "genre":
		return t.Genre
	case "comment":
		return t.Comment
	}
	return ""
}
