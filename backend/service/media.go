package service

import (
	"encoding/base64"
	"log/slog"
	"os"
	"strings"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/cover"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/lyrics"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// MediaService 负责封面与歌词。
//
// 所有修改都只暂存在内存，真正的落盘发生在 TagService.SaveTracks：
// 字段、封面、歌词三项一次原子替换写进文件。这样批量应用 100 首歌
// 只产生 100 次写盘和一条历史记录，而不是三次写盘与三倍的窗口期风险。
type MediaService struct {
	store  *library.Store
	logger *slog.Logger
}

func NewMediaService(store *library.Store, logger *slog.Logger) *MediaService {
	return &MediaService{store: store, logger: logger}
}

// GetCoverThumb 返回列表用的缩略图（Base64）。
func (s *MediaService) GetCoverThumb(id string, size int) (*model.CoverData, error) {
	return s.store.Thumbnail(id, size)
}

// GetCover 返回原图。只在编辑面板展开时调用。
func (s *MediaService) GetCover(id string) (*model.CoverData, error) {
	return s.store.Cover(id)
}

// SetCoverFromFile 从本地图片文件暂存封面。
func (s *MediaService) SetCoverFromFile(id, path string) (*model.StageResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, model.WrapError(model.CodePermission, path, "无法读取图片文件", err)
	}
	return s.setCover(id, data)
}

// SetCoverFromBase64 接受前端拖入或粘贴的图片。
// 前端可能直接传 data:image/jpeg;base64,... 的 dataURL，这里统一剥掉前缀。
func (s *MediaService) SetCoverFromBase64(id, encoded string) (*model.StageResult, error) {
	if i := strings.Index(encoded, ","); i >= 0 && strings.HasPrefix(encoded, "data:") {
		encoded = encoded[i+1:]
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, model.WrapError(model.CodeInvalidInput, "", "图片数据不是合法的 Base64", err)
	}
	return s.setCover(id, data)
}

func (s *MediaService) setCover(id string, data []byte) (*model.StageResult, error) {
	// 先挡掉明显过大的输入：读进内存的是原图，20MB 的图解码后
	// 可能占几百 MB，压缩环节的像素上限拦不住"文件本身就很大"的情况。
	const maxInput = 20 << 20
	if len(data) > maxInput {
		return nil, model.NewError(model.CodeInvalidInput, "", "图片文件超过 20MB，请先缩小后再试")
	}
	res, err := s.store.StageCover(id, data, cover.Options{})
	if err != nil {
		return nil, err
	}
	if s.logger != nil {
		s.logger.Info("封面已暂存", "id", id, "bytes", len(data))
	}
	return res, nil
}

// RemoveCover 暂存"移除前封面"，保存后生效。
func (s *MediaService) RemoveCover(id string) (*model.StageResult, error) {
	return s.store.StageRemoveCover(id)
}

// ExportCover 把封面导出到指定路径。targetPath 由前端通过保存对话框获得。
func (s *MediaService) ExportCover(id, targetPath string) (string, error) {
	c, err := s.store.Cover(id)
	if err != nil {
		return "", err
	}
	data, err := base64.StdEncoding.DecodeString(c.Base64)
	if err != nil {
		return "", model.WrapError(model.CodeInternal, id, "封面数据损坏", err)
	}
	if err := os.WriteFile(targetPath, data, 0o644); err != nil {
		return "", model.WrapError(model.CodePermission, targetPath, "写入封面文件失败", err)
	}
	return targetPath, nil
}

// GetLyrics 读取内嵌歌词。有暂存歌词时返回暂存内容。
func (s *MediaService) GetLyrics(id string) (*model.LyricsData, error) {
	return s.store.Lyrics(id)
}

// SetLyrics 暂存歌词，不写盘。空串表示保存时删除内嵌歌词。
func (s *MediaService) SetLyrics(id, text string) (*model.StageResult, error) {
	return s.store.StageLyrics(id, text)
}

// ImportLyricsFile 读取本地 LRC 并识别编码，但不写入文件。
// 用户需要先看到内容确认无误，再调 SetLyrics 落盘。
func (s *MediaService) ImportLyricsFile(id, path string) (*model.LyricsData, error) {
	_ = id
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, model.WrapError(model.CodePermission, path, "无法读取歌词文件", err)
	}
	text, enc, err := lyrics.Detect(data)
	if err != nil {
		return nil, err
	}
	doc := lyrics.Parse(text)
	return &model.LyricsData{
		Text:     text,
		Timed:    !doc.Untimed,
		Source:   "file",
		Encoding: string(enc),
	}, nil
}

// ExportLyrics 把内嵌歌词导出为 LRC 文件。
func (s *MediaService) ExportLyrics(id, targetPath, encoding string) (string, error) {
	l, err := s.store.Lyrics(id)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(l.Text) == "" {
		return "", model.NewError(model.CodeNotFound, id, "该文件没有内嵌歌词")
	}
	data, err := lyrics.Encode(l.Text, lyrics.Encoding(encoding))
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(targetPath, data, 0o644); err != nil {
		return "", model.WrapError(model.CodePermission, targetPath, "写入歌词文件失败", err)
	}
	return targetPath, nil
}

// CleanLyrics 清洗歌词并返回预览，不写盘。
func (s *MediaService) CleanLyrics(text string, ops []string) (*model.CleanResult, error) {
	if len(ops) == 0 {
		return nil, model.NewError(model.CodeInvalidInput, "", "没有选择任何清洗操作")
	}
	out, rep := lyrics.Clean(text, ops)
	return &model.CleanResult{
		Text:       out,
		EmptyGone:  rep.EmptyGone,
		HeaderGone: rep.HeaderGone,
		Reordered:  rep.Reordered,
	}, nil
}

// OffsetLyrics 整体偏移歌词并返回预览，不写盘。
func (s *MediaService) OffsetLyrics(text string, ms int) (*model.CleanResult, error) {
	if ms == 0 {
		return &model.CleanResult{Text: text}, nil
	}
	res := lyrics.Offset(text, ms)
	return &model.CleanResult{Text: res.Text, Clamped: res.Clamped}, nil
}
