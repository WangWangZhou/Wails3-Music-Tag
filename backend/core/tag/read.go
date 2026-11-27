package tag

import (
	"errors"
	"os"

	"github.com/alexballas/tunetag"
	"github.com/alexballas/tunetag/flac"
	"github.com/alexballas/tunetag/id3v2"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/audio"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// Read 读取一个文件的统一标签视图。
//
// 返回值分两种失败：
//   - 格式无法识别或文件打不开：返回 AppError，调用方把该行标记为 failed；
//   - 容器能识别但标签区损坏：返回带 Warnings 的 Document 且 error 为 nil，
//     因为"标签坏了"不应该让整行变成不可读的空白。
func Read(path string) (*Document, error) {
	format, err := audio.Sniff(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, model.NewError(model.CodeNotFound, path, "文件不存在或已被移动")
		}
		if errors.Is(err, os.ErrPermission) {
			return nil, model.NewError(model.CodePermission, path, "没有读取该文件的权限")
		}
		return nil, model.WrapError(model.CodeUnsupportedFormat, path, "无法识别的音频容器", err).
			WithHint("请确认文件扩展名与内容是否匹配，加密音乐格式（如 ncm / qmc）不受支持")
	}

	doc := &Document{
		Format:       format,
		Capabilities: CapabilitiesOf(format),
		Fields:       model.TagFields{},
	}

	t, err := tunetag.Open(path)
	if err != nil {
		doc.Warnings = append(doc.Warnings, "标签区解析失败，只能查看音频属性："+describe(err))
		return doc, nil
	}

	doc.Fields = model.TagFields{
		Title:       t.Title(),
		Artist:      t.Artist(),
		Album:       t.Album(),
		AlbumArtist: t.AlbumArtist(),
		Composer:    t.Composer(),
		Genre:       t.Genre(),
		Comment:     t.Comment(),
		Year:        t.Year(),
	}
	doc.Fields.TrackNumber, doc.Fields.TrackTotal = t.TrackNumber()
	doc.Fields.DiscNumber, doc.Fields.DiscTotal = t.DiscNumber()
	doc.Fields.Lyricist = readLyricist(path, format)

	for _, p := range t.Pictures() {
		w, h := imageSize(p.Data)
		doc.Pictures = append(doc.Pictures, Picture{
			MIME:   p.MIME,
			Type:   int(p.Type),
			Size:   len(p.Data),
			Width:  w,
			Height: h,
		})
	}

	if doc.Fields.Title == "" && doc.Fields.Artist == "" && doc.Fields.Album == "" {
		doc.Warnings = append(doc.Warnings, "该文件没有标签信息")
	}
	return doc, nil
}

// readLyricist 读取作词家。tunetag 的统一 Tag 接口没有这一项，
// 只能按容器读：ID3v2 用 TPE3（Lyricist），FLAC 用 LYRICIST。
// 其他格式保持空串——写不出来就别假装读到了。
func readLyricist(path string, format model.AudioFormat) string {
	switch format {
	case model.FormatMP3:
		t, err := id3v2.ReadFile(path)
		if err != nil {
			return ""
		}
		for _, frame := range t.Frames {
			if tf, ok := frame.(*id3v2.TextFrame); ok && tf.FrameID == "TPE3" {
				return tf.String()
			}
		}
	case model.FormatFLAC:
		f, err := flac.ReadFile(path)
		if err == nil && f.VorbisComment() != nil {
			return f.VorbisComment().First("LYRICIST")
		}
	}
	return ""
}

// describe 把底层错误压成一句人话，避免把 400 字的 Go 错误栈甩到界面上。
func describe(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, tunetag.ErrUnknownFormat):
		return "未知的标签格式"
	case errors.Is(err, tunetag.ErrEmptyFile):
		return "文件为空"
	case errors.Is(err, tunetag.ErrFileTooSmall):
		return "文件过小，不足以包含标签头"
	case errors.Is(err, os.ErrPermission):
		return "没有读取权限"
	default:
		return err.Error()
	}
}
