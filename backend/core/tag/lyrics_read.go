package tag

import (
	"errors"

	"github.com/alexballas/tunetag/flac"
	"github.com/alexballas/tunetag/id3v2"
	"github.com/alexballas/tunetag/mp4"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/audio"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// Lyrics 是读出来的歌词与其来源位置。
type Lyrics struct {
	Text string
	// Timed 为真表示文本里含 LRC 时间标签。
	Timed bool
	// Source 说明从哪个字段读出，便于界面提示"这份歌词来自 USLT"。
	Source string
}

// ReadLyrics 单独读取歌词。
//
// 为什么不塞进 TagFields：列表有上万行，每行都带一首完整歌词会让
// 分页响应膨胀到几十 MB。歌词只在打开编辑面板时按需读取。
func ReadLyrics(path string) (*Lyrics, error) {
	format, err := audio.Sniff(path)
	if err != nil {
		return nil, model.WrapError(model.CodeUnsupportedFormat, path, "无法识别的音频容器", err)
	}

	switch format {
	case model.FormatMP3:
		t, err := id3v2.ReadFile(path)
		if err != nil {
			if errors.Is(err, id3v2.ErrNoTag) {
				return &Lyrics{}, nil
			}
			return nil, model.WrapError(model.CodeCorrupted, path, "ID3 标签解析失败", err)
		}
		for _, f := range t.Frames {
			if uf, ok := f.(*id3v2.UnsynchronisedLyricsFrame); ok {
				return &Lyrics{Text: uf.Text, Timed: LooksTimed(uf.Text), Source: "USLT"}, nil
			}
		}
		return &Lyrics{}, nil

	case model.FormatFLAC:
		fl, err := flac.ReadFile(path)
		if err != nil {
			return nil, model.WrapError(model.CodeCorrupted, path, "FLAC 元数据解析失败", err)
		}
		vc := fl.VorbisComment()
		if vc == nil {
			return &Lyrics{}, nil
		}
		if v := vc.First("LYRICS"); v != "" {
			return &Lyrics{Text: v, Timed: LooksTimed(v), Source: "LYRICS"}, nil
		}
		if v := vc.First("UNSYNCEDLYRICS"); v != "" {
			return &Lyrics{Text: v, Timed: LooksTimed(v), Source: "UNSYNCEDLYRICS"}, nil
		}
		return &Lyrics{}, nil

	case model.FormatM4A:
		m, err := mp4.Read(path)
		if err != nil {
			return nil, model.WrapError(model.CodeCorrupted, path, "MP4 元数据解析失败", err)
		}
		if m.Tag == nil {
			return &Lyrics{}, nil
		}
		if d := m.Tag.First(mp4LyricsKey); d != nil {
			text := string(d.Payload)
			return &Lyrics{Text: text, Timed: LooksTimed(text), Source: "©lyr"}, nil
		}
		return &Lyrics{}, nil
	}

	return nil, model.NewError(model.CodeUnsupported, path, "该格式暂不支持读取内嵌歌词")
}

// LooksTimed 判断文本是否含 LRC 时间标签。
// 只看是否出现 "[数字...:"，不做完整解析：目的只是决定界面显示
// "同步歌词"还是"纯文本"，判断错了也只是标签显示不对，不影响数据。
func LooksTimed(text string) bool {
	for i := 0; i < len(text); i++ {
		if text[i] != '[' {
			continue
		}
		j := i + 1
		digits := 0
		for j < len(text) && text[j] >= '0' && text[j] <= '9' {
			digits++
			j++
		}
		// 至少一位数字后接冒号，才是时间标签的开头。
		// 顶部标签是 [ti:]，第一个字符不是数字，因此不会被误判。
		if digits > 0 && j < len(text) && (text[j] == ':' || text[j] == '.') {
			return true
		}
	}
	return false
}
