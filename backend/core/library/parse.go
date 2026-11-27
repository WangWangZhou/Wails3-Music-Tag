package library

import (
	"errors"
	"strings"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/rename"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// PreviewParse 从文件名反解标签，只算不改。
//
// 反解的风险全在"猜错"上：一旦把 "01 - 未知歌手" 拆成了错误的
// 艺术家与歌名，写回后原有标签就被覆盖了。所以这里只产出补丁，
// 由用户确认后再走 ApplyParse，且补丁里不含空值。
func (s *Store) PreviewParse(req model.RenameRequest) ([]model.ParsePreview, error) {
	if len(req.IDs) == 0 {
		return nil, model.NewError(model.CodeInvalidInput, "", "没有选中任何曲目")
	}
	mode := req.Mode
	if mode == "" {
		mode = model.RenameByTemplate
	}
	if mode == model.RenameByTemplate && strings.TrimSpace(req.Template) == "" {
		return nil, model.NewError(model.CodeInvalidInput, "", "模板为空，无法反解")
	}

	out := make([]model.ParsePreview, 0, len(req.IDs))
	for _, id := range req.IDs {
		it := s.item(id)
		if it == nil {
			out = append(out, model.ParsePreview{ID: id, Reason: "曲目已不在列表中"})
			continue
		}
		s.mu.RLock()
		name := it.name
		s.mu.RUnlock()

		stem, _ := rename.StemAndExt(name)
		p := model.ParsePreview{ID: id, FileName: name}

		var (
			fields  model.TagFields
			missing []string
			err     error
		)
		if mode == model.RenameByRegex {
			fields, missing, err = rename.ParseByRegex(stem, req.Pattern, req.Mappings)
		} else {
			fields, missing, err = rename.ParseByTemplate(stem, req.Template)
		}
		if err != nil {
			p.Reason = err.Error()
			out = append(out, p)
			continue
		}

		p.Fields = fields
		p.Missing = missing
		p.Patch = rename.PatchOf(fields)
		out = append(out, p)
	}
	return out, nil
}

// ApplyParse 把反解结果写回内存，不落盘。
// 写盘仍统一走 SaveTracks，保证只有一条写盘路径。
func (s *Store) ApplyParse(req model.RenameRequest) (*model.BatchResult, error) {
	previews, err := s.PreviewParse(req)
	if err != nil {
		return nil, err
	}

	res := &model.BatchResult{Items: []model.Track{}, Skipped: []model.SkipItem{}}
	for _, p := range previews {
		if p.Reason != "" {
			res.Skipped = append(res.Skipped, model.SkipItem{ID: p.ID, Reason: p.Reason})
			continue
		}
		if isEmptyPatch(p.Patch) {
			res.Skipped = append(res.Skipped, model.SkipItem{ID: p.ID, Reason: "没有解析出任何字段"})
			continue
		}
		if _, dirty, err := s.ApplyPatch(p.ID, p.Patch); err != nil {
			res.Skipped = append(res.Skipped, skipOfParse(p.ID, err))
			continue
		} else if dirty {
			res.DirtyCount++
		}
		if track, ok := s.Get(p.ID); ok {
			res.Items = append(res.Items, track)
		}
	}
	return res, nil
}

func isEmptyPatch(p model.FieldPatch) bool {
	return p.Title == nil && p.Artist == nil && p.Album == nil &&
		p.AlbumArtist == nil && p.Composer == nil && p.Genre == nil &&
		p.Comment == nil && p.Year == nil && p.TrackNumber == nil &&
		p.TrackTotal == nil && p.DiscNumber == nil && p.DiscTotal == nil
}

func skipOfParse(id string, err error) model.SkipItem {
	item := model.SkipItem{ID: id, Reason: err.Error()}
	var appErr *model.AppError
	if errors.As(err, &appErr) {
		item.Reason = appErr.Reason
	}
	return item
}
