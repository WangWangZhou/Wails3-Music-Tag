package tag

import (
	"errors"

	"github.com/alexballas/tunetag/flac"
	"github.com/alexballas/tunetag/id3v2"
	"github.com/alexballas/tunetag/mp4"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/audio"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// EmbeddedCover 是取出的封面原图。
type EmbeddedCover struct {
	Data   []byte
	MIME   string
	Type   int
	Width  int
	Height int
}

// ReadCover 取出内嵌封面，优先返回前封面（type 3）。
//
// 只返回一张：界面上"显示封面"永远只显示一张，
// 把正反面、艺人照全部传给前端除了浪费带宽没有任何用处。
func ReadCover(path string) (*EmbeddedCover, error) {
	format, err := audio.Sniff(path)
	if err != nil {
		return nil, model.WrapError(model.CodeUnsupportedFormat, path, "无法识别的音频容器", err)
	}

	switch format {
	case model.FormatMP3:
		t, err := id3v2.ReadFile(path)
		if err != nil {
			if errors.Is(err, id3v2.ErrNoTag) {
				return nil, model.NewError(model.CodeNotFound, path, "该文件没有封面")
			}
			return nil, model.WrapError(model.CodeCorrupted, path, "ID3 标签解析失败", err)
		}
		var fallback *id3v2.PictureFrame
		for _, f := range t.Frames {
			pf, ok := f.(*id3v2.PictureFrame)
			if !ok {
				continue
			}
			if int(pf.PictureType) == DefaultCoverType {
				return pictureOf(pf.Data, pf.MIME, int(pf.PictureType)), nil
			}
			if fallback == nil {
				fallback = pf
			}
		}
		if fallback != nil {
			return pictureOf(fallback.Data, fallback.MIME, int(fallback.PictureType)), nil
		}
		return nil, model.NewError(model.CodeNotFound, path, "该文件没有封面")

	case model.FormatFLAC:
		fl, err := flac.ReadFile(path)
		if err != nil {
			return nil, model.WrapError(model.CodeCorrupted, path, "FLAC 元数据解析失败", err)
		}
		var fallback *flac.Picture
		for _, b := range fl.Blocks {
			p, ok := b.(*flac.Picture)
			if !ok {
				continue
			}
			if int(p.PictureType) == DefaultCoverType {
				return pictureOf(p.Data, p.MIME, int(p.PictureType)), nil
			}
			if fallback == nil {
				fallback = p
			}
		}
		if fallback != nil {
			return pictureOf(fallback.Data, fallback.MIME, int(fallback.PictureType)), nil
		}
		return nil, model.NewError(model.CodeNotFound, path, "该文件没有封面")

	case model.FormatM4A:
		m, err := mp4.Read(path)
		if err != nil {
			return nil, model.WrapError(model.CodeCorrupted, path, "MP4 元数据解析失败", err)
		}
		if m.Tag == nil {
			return nil, model.NewError(model.CodeNotFound, path, "该文件没有封面")
		}
		pics := m.Tag.Pictures()
		if len(pics) == 0 {
			return nil, model.NewError(model.CodeNotFound, path, "该文件没有封面")
		}
		return pictureOf(pics[0].Payload, "", DefaultCoverType), nil
	}

	return nil, model.NewError(model.CodeUnsupported, path, "该格式暂不支持读取封面")
}

// ReadCoverAt 取出第 index 张内嵌图片（从 0 开始）。
//
// 一个文件里可能同时有前封面、后封面、艺人照。界面只显示一张，
// "从文件标签中选择"需要能拿到其余几张，所以单独给一个按序号取图的入口。
func ReadCoverAt(path string, index int) (*EmbeddedCover, error) {
	if index < 0 {
		return nil, model.NewError(model.CodeInvalidInput, path, "图片序号不能为负数")
	}
	format, err := audio.Sniff(path)
	if err != nil {
		return nil, model.WrapError(model.CodeUnsupportedFormat, path, "无法识别的音频容器", err)
	}

	switch format {
	case model.FormatMP3:
		t, err := id3v2.ReadFile(path)
		if err != nil {
			if errors.Is(err, id3v2.ErrNoTag) {
				return nil, model.NewError(model.CodeNotFound, path, "该文件没有封面")
			}
			return nil, model.WrapError(model.CodeCorrupted, path, "ID3 标签解析失败", err)
		}
		var pics []*id3v2.PictureFrame
		for _, f := range t.Frames {
			if pf, ok := f.(*id3v2.PictureFrame); ok {
				pics = append(pics, pf)
			}
		}
		if index >= len(pics) {
			return nil, model.NewError(model.CodeNotFound, path, "图片序号超出范围")
		}
		pf := pics[index]
		return pictureOf(pf.Data, pf.MIME, int(pf.PictureType)), nil

	case model.FormatFLAC:
		fl, err := flac.ReadFile(path)
		if err != nil {
			return nil, model.WrapError(model.CodeCorrupted, path, "FLAC 元数据解析失败", err)
		}
		var pics []*flac.Picture
		for _, b := range fl.Blocks {
			if p, ok := b.(*flac.Picture); ok {
				pics = append(pics, p)
			}
		}
		if index >= len(pics) {
			return nil, model.NewError(model.CodeNotFound, path, "图片序号超出范围")
		}
		p := pics[index]
		return pictureOf(p.Data, p.MIME, int(p.PictureType)), nil
	}

	// 其他容器只有一张图：序号 0 等同于 ReadCover，其余序号明确报错。
	if index > 0 {
		return nil, model.NewError(model.CodeNotFound, path, "该格式只支持一张封面")
	}
	return ReadCover(path)
}

// pictureOf 补齐 MIME 与尺寸。有些文件写了错误的 MIME，
// 以字节特征为准而不是信标签里的声明。
func pictureOf(data []byte, declared string, typ int) *EmbeddedCover {
	w, h := decodeSize(data)
	mime := detectImageMIME(data)
	if mime == "" {
		mime = declared
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	return &EmbeddedCover{Data: data, MIME: mime, Type: typ, Width: w, Height: h}
}

// detectImageMIME 只认三种封面常见格式，识别不出返回空串。
func detectImageMIME(b []byte) string {
	switch {
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return "image/jpeg"
	case len(b) >= 8 && string(b[0:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png"
	case len(b) >= 3 && string(b[0:3]) == "GIF":
		return "image/gif"
	}
	return ""
}
