package tag

import (
	"strings"

	"github.com/alexballas/tunetag/flac"
	"github.com/alexballas/tunetag/id3v2"
	"github.com/alexballas/tunetag/mp4"
)

// LyricsUpdate 描述一次歌词写入。Text 为空串表示删除歌词，
// 与"不动歌词"由外层指针是否为 nil 区分。
type LyricsUpdate struct {
	Text string
	// Lang 是 ISO-639-2 语言码，空串按 "eng" 处理。
	// 用 eng 而不是 chi：绝大多数播放器与工具只认 eng，
	// 写 chi 会让歌词在部分软件里"存在但显示不出来"。
	Lang string
}

func applyLyricsMP3(t *id3v2.Tag, l LyricsUpdate) {
	t.RemoveFrames("USLT")
	if strings.TrimSpace(l.Text) == "" {
		return
	}
	lang := l.Lang
	if lang == "" {
		lang = "eng"
	}
	enc := id3v2.EncUTF8
	if t.Version == id3v2.V23 {
		enc = id3v2.EncUTF16
	}
	t.AddFrame(&id3v2.UnsynchronisedLyricsFrame{
		Encoding:    enc,
		Language:    lang,
		Description: "",
		Text:        l.Text,
	})
}

func applyLyricsFLAC(fl *flac.File, l LyricsUpdate) {
	vc := fl.VorbisComment()
	if vc == nil {
		// 没有 Vorbis Comment 块时先建一个，位置规则与 writeFLAC 一致：
		// 必须紧跟 STREAMINFO。
		vc = &flac.VorbisComment{Vendor: "Melotag"}
		blocks := make([]flac.Block, 0, len(fl.Blocks)+1)
		if len(fl.Blocks) > 0 {
			blocks = append(blocks, fl.Blocks[0])
		}
		blocks = append(blocks, vc)
		if len(fl.Blocks) > 1 {
			blocks = append(blocks, fl.Blocks[1:]...)
		}
		fl.Blocks = blocks
	}
	// 两个键都写：不同播放器读的不是同一个。删除时 Set 空串即移除。
	vc.Set("LYRICS", l.Text)
	vc.Set("UNSYNCEDLYRICS", l.Text)
}

func applyLyricsMP4(m *mp4.File, l LyricsUpdate) {
	if m.Tag == nil {
		m.Tag = &mp4.Ilst{}
	}
	// ©lyr 是 MP4 的歌词标准键；SetText 遇空串会删除该键。
	m.Tag.SetText(mp4LyricsKey, l.Text)
}

// mp4LyricsKey 是 ©lyr 的原始字节，不能写成 "\\xa9lyr" 的字符串字面量转义，
// 否则装进文件的是四个可见字符。
const mp4LyricsKey = "\xa9lyr"
