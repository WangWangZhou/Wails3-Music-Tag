package tag

import (
	"errors"
	"strconv"
	"strings"

	"github.com/alexballas/tunetag/flac"
	"github.com/alexballas/tunetag/id3v2"
	"github.com/alexballas/tunetag/mp4"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/audio"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// Request 是一次写入的完整意图。
//
// 字段、封面、歌词放在同一个请求里，是为了只重写一次文件：
// 分三次写就是三次"复制整文件 + 原子替换"，对上百 MB 的无损文件
// 意味着三倍耗时和三倍的窗口期风险。
//
// 指针为 nil 表示"不动这一项"。这是必须的语义：只改封面时
// 如果顺带把 Fields 写一遍，而 Fields 来自未加载的内存零值，
// 用户会看到"我只换了张图，标签全没了"。
type Request struct {
	Fields  model.TagFields
	Cover   *CoverAction
	Lyrics  *LyricsUpdate
	Options Options
}

// Write 只写标签字段，保留封面与歌词。
// 保留是库的默认行为（逐键/逐帧写入），不需要额外处理。
func Write(path string, fields model.TagFields, opts Options) error {
	return WriteAll(path, Request{Fields: fields, Options: opts})
}

// WriteAll 是唯一写盘入口：复制 -> 写 -> 校验 -> 原子替换。
// 任何一步失败都不会动原文件。
func WriteAll(path string, req Request) error {
	format, err := audio.Sniff(path)
	if err != nil {
		return model.WrapError(model.CodeUnsupportedFormat, path, "无法识别文件格式", err)
	}
	cap := CapabilitiesOf(format)
	if !cap.Writable {
		return model.NewError(model.CodeUnsupported, path, cap.Reason)
	}
	if req.Cover != nil && !cap.CoverWritable {
		return model.NewError(model.CodeUnsupported, path, "该格式暂不支持写入封面")
	}

	// 写前属性快照，用于事后确认音频区没被改坏。探测失败不算错误，
	// 只是少了一道校验。
	before, probeErr := audio.Probe(path)

	return atomicReplace(path, req.Options.KeepMtime, func(tmp string) error {
		if err := writeFormat(tmp, format, req); err != nil {
			return err
		}
		if err := verifyFields(tmp, req.Fields); err != nil {
			return err
		}
		if req.Lyrics != nil {
			if err := verifyLyrics(tmp, req.Lyrics.Text); err != nil {
				return err
			}
		}
		if req.Cover != nil {
			if err := verifyCover(tmp, *req.Cover); err != nil {
				return err
			}
		}
		if probeErr == nil && before.Probed {
			after, err := audio.Probe(tmp)
			if err == nil && !sameAudio(before, after) {
				return model.NewError(model.CodeCorrupted, path, "写入后音频参数发生变化，已放弃替换").
					WithHint("该文件的容器结构可能不规范，请先备份再用其他工具处理")
			}
		}
		return nil
	})
}

func writeFormat(path string, format model.AudioFormat, req Request) error {
	switch format {
	case model.FormatMP3:
		return writeMP3(path, req)
	case model.FormatFLAC:
		return writeFLAC(path, req)
	case model.FormatM4A:
		return writeMP4(path, req)
	}
	return model.NewError(model.CodeUnsupported, path, "该格式暂不支持写入")
}

func writeMP3(path string, req Request) error {
	f := req.Fields
	t, err := id3v2.ReadFile(path)
	if err != nil && !errors.Is(err, id3v2.ErrNoTag) {
		return model.WrapError(model.CodeCorrupted, path, "ID3 标签解析失败，为避免损坏已停止写入", err)
	}
	if t == nil {
		// 无标签文件：新建 2.3 标签。2.3 是兼容性最好的版本，
		// 老旧车机与播放器对 2.4 支持普遍较差。
		t = &id3v2.Tag{Version: id3v2.V23, Padding: 2048}
	}
	switch req.Options.ID3Version {
	case "2.3":
		t.Version = id3v2.V23
	case "2.4":
		t.Version = id3v2.V24
	}
	if t.Version == id3v2.V22 {
		// v2.2 的 3 字符帧 ID 与现行帧不互通，读取时已统一成 4 字符 ID，
		// 这里统一落到 2.3 写出。
		t.Version = id3v2.V23
	}

	t.SetTitle(f.Title)
	t.SetArtist(f.Artist)
	t.SetAlbum(f.Album)
	t.SetAlbumArtist(f.AlbumArtist)
	t.SetComposer(f.Composer)
	t.SetText("TPE3", f.Lyricist)
	t.SetGenre(f.Genre)
	t.SetText("TRCK", pair(f.TrackNumber, f.TrackTotal))
	t.SetText("TPOS", pair(f.DiscNumber, f.DiscTotal))

	// 年份帧在两个版本里不同名：v2.3 用 TYER，v2.4 用 TDRC。
	// 同时存在会让部分播放器取到旧值，所以写完必须清掉另一个。
	year := ""
	if f.Year > 0 {
		year = strconv.Itoa(f.Year)
	}
	if t.Version == id3v2.V24 {
		t.SetText("TDRC", year)
		t.RemoveFrames("TYER")
	} else {
		t.SetText("TYER", year)
		t.RemoveFrames("TDRC")
	}

	setID3Comment(t, f.Comment)

	if req.Cover != nil {
		applyCoverMP3(t, *req.Cover)
	}
	if req.Lyrics != nil {
		applyLyricsMP3(t, *req.Lyrics)
	}

	if err := t.WriteFile(path); err != nil {
		return model.WrapError(model.CodeInternal, path, "写入 ID3 标签失败", err)
	}
	return nil
}

func setID3Comment(t *id3v2.Tag, text string) {
	for _, frame := range t.Frames {
		if cf, ok := frame.(*id3v2.CommentFrame); ok {
			if text == "" {
				t.RemoveFrames("COMM")
				return
			}
			cf.Text = text
			return
		}
	}
	if text == "" {
		return
	}
	enc := id3v2.EncUTF8
	if t.Version == id3v2.V23 {
		// v2.3 不支持 UTF-8 编码位，中文必须走 UTF-16，否则会是乱码。
		enc = id3v2.EncUTF16
	}
	t.AddFrame(&id3v2.CommentFrame{
		Encoding: enc,
		Language: "eng",
		Text:     text,
	})
}

func writeFLAC(path string, req Request) error {
	f := req.Fields
	fl, err := flac.ReadFile(path)
	if err != nil {
		return model.WrapError(model.CodeCorrupted, path, "FLAC 元数据解析失败，为避免损坏已停止写入", err)
	}
	vc := fl.VorbisComment()
	if vc == nil {
		vc = &flac.VorbisComment{Vendor: "Melotag"}
		// VORBIS_COMMENT 必须跟在 STREAMINFO 之后；追加到 PADDING 之后
		// 是非法布局，部分解码器会直接拒绝整个文件。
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

	vc.Set("TITLE", f.Title)
	vc.Set("ARTIST", f.Artist)
	vc.Set("ALBUM", f.Album)
	vc.Set("ALBUMARTIST", f.AlbumArtist)
	vc.Set("COMPOSER", f.Composer)
	vc.Set("LYRICIST", f.Lyricist)
	vc.Set("GENRE", f.Genre)
	vc.Set("TRACKNUMBER", posInt(f.TrackNumber))
	vc.Set("TRACKTOTAL", posInt(f.TrackTotal))
	vc.Set("DISCNUMBER", posInt(f.DiscNumber))
	vc.Set("DISCTOTAL", posInt(f.DiscTotal))
	year := ""
	if f.Year > 0 {
		year = strconv.Itoa(f.Year)
	}
	vc.Set("DATE", year)
	// 不同工具分别认 COMMENT 与 DESCRIPTION，两个都写，值保持一致。
	vc.Set("COMMENT", f.Comment)
	vc.Set("DESCRIPTION", f.Comment)

	if req.Cover != nil {
		// 封面是独立的 PICTURE 块，与 Vorbis Comment 互不影响。
		applyCoverFLAC(fl, *req.Cover)
	}
	if req.Lyrics != nil {
		applyLyricsFLAC(fl, *req.Lyrics)
	}

	if err := fl.WriteFile(path); err != nil {
		return model.WrapError(model.CodeInternal, path, "写入 FLAC 标签失败", err)
	}
	return nil
}

func writeMP4(path string, req Request) error {
	f := req.Fields
	m, err := mp4.Read(path)
	if err != nil {
		return model.WrapError(model.CodeCorrupted, path, "MP4 元数据解析失败，为避免损坏已停止写入", err)
	}
	if m.Tag == nil {
		m.Tag = &mp4.Ilst{}
	}

	m.Tag.SetTitle(f.Title)
	m.Tag.SetArtist(f.Artist)
	m.Tag.SetAlbum(f.Album)
	m.Tag.SetAlbumArtist(f.AlbumArtist)
	m.Tag.SetComposer(f.Composer)
	m.Tag.SetGenreText(f.Genre)
	m.Tag.SetComment(f.Comment)
	year := ""
	if f.Year > 0 {
		year = strconv.Itoa(f.Year)
	}
	m.Tag.SetDate(year)
	if f.TrackNumber > 0 || f.TrackTotal > 0 {
		m.Tag.SetTrack(clamp16(f.TrackNumber), clamp16(f.TrackTotal))
	}
	if f.DiscNumber > 0 || f.DiscTotal > 0 {
		m.Tag.SetDisc(clamp16(f.DiscNumber), clamp16(f.DiscTotal))
	}

	if req.Cover != nil {
		applyCoverMP4(m, *req.Cover)
	}
	if req.Lyrics != nil {
		applyLyricsMP4(m, *req.Lyrics)
	}

	if err := m.WriteFile(path); err != nil {
		if strings.Contains(err.Error(), "no udta") {
			return model.NewError(model.CodeUnsupported, path, "该 MP4 没有元数据区，当前版本无法为其新建标签").
				WithHint("可先用其他工具写入任意标签，之后本应用即可正常编辑")
		}
		if errors.Is(err, mp4.ErrFragmentedUnsupport) {
			return model.NewError(model.CodeUnsupported, path, "碎片化 MP4（moof）暂不支持写入")
		}
		return model.WrapError(model.CodeInternal, path, "写入 MP4 标签失败", err)
	}
	return nil
}

// verifyFields 重新打开临时文件，逐字段比对。
// 标签库"报告成功但实际没写进去"是最难排查的一类问题，
// 因此这一步不是可选的。
func verifyFields(path string, want model.TagFields) error {
	doc, err := Read(path)
	if err != nil {
		return model.WrapError(model.CodeInternal, path, "写入后无法重新读取，已放弃替换", err)
	}
	got := doc.Fields
	mismatch := func(name string) error {
		return model.NewError(model.CodeInternal, path, "写入校验失败："+name+" 未生效").
			WithHint("该文件的标签区结构可能不受支持，原文件未被修改")
	}
	pairs := []struct {
		name string
		a    string
		b    string
	}{
		{"标题", got.Title, want.Title},
		{"艺术家", got.Artist, want.Artist},
		{"专辑", got.Album, want.Album},
		{"专辑艺术家", got.AlbumArtist, want.AlbumArtist},
		{"作曲", got.Composer, want.Composer},
		{"作词", got.Lyricist, want.Lyricist},
		{"流派", got.Genre, want.Genre},
		{"注释", got.Comment, want.Comment},
	}
	for _, p := range pairs {
		if p.a != p.b {
			return mismatch(p.name)
		}
	}
	ints := []struct {
		name string
		a    int
		b    int
	}{
		{"年份", got.Year, want.Year},
		{"音轨号", got.TrackNumber, want.TrackNumber},
		{"音轨总数", got.TrackTotal, want.TrackTotal},
		{"碟号", got.DiscNumber, want.DiscNumber},
		{"碟总数", got.DiscTotal, want.DiscTotal},
	}
	for _, p := range ints {
		if p.a != p.b {
			return mismatch(p.name)
		}
	}
	return nil
}

// verifyLyrics 校验歌词是否真的写进去了。
// 歌词与标签字段是两条独立的写入路径，字段校验通过不代表歌词也成功。
func verifyLyrics(path, want string) error {
	got, err := ReadLyrics(path)
	if err != nil {
		return model.WrapError(model.CodeInternal, path, "写入后无法读取歌词，已放弃替换", err)
	}
	if strings.TrimSpace(got.Text) != strings.TrimSpace(want) {
		return model.NewError(model.CodeInternal, path, "写入校验失败：歌词未生效").
			WithHint("该文件的歌词区结构可能不受支持，原文件未被修改")
	}
	return nil
}

// verifyCover 校验封面数量与大小是否符合预期。
func verifyCover(path string, want CoverAction) error {
	doc, err := Read(path)
	if err != nil {
		return model.WrapError(model.CodeInternal, path, "写入后无法读取封面，已放弃替换", err)
	}
	if want.Remove || len(want.Data) == 0 {
		for _, p := range doc.Pictures {
			if want.Type == 0 || p.Type == want.Type {
				return model.NewError(model.CodeInternal, path, "写入校验失败：封面未被移除").
					WithHint("原文件未被修改")
			}
		}
		return nil
	}
	for _, p := range doc.Pictures {
		if p.Size == len(want.Data) {
			return nil
		}
	}
	return model.NewError(model.CodeInternal, path, "写入校验失败：封面未生效").
		WithHint("原文件未被修改")
}

// sameAudio 只比对能代表"音频内容"的参数。时长误差容忍 50ms，
// 因为无损格式重写元数据后总字节数变化可能带来舍入差异。
func sameAudio(a, b model.AudioProps) bool {
	if a.SampleRate != b.SampleRate || a.Channels != b.Channels {
		return false
	}
	d := a.Duration - b.Duration
	if d < 0 {
		d = -d
	}
	return d < 0.05
}

func pair(n, total int) string {
	switch {
	case n <= 0 && total <= 0:
		return ""
	case total <= 0:
		return strconv.Itoa(n)
	default:
		return strconv.Itoa(n) + "/" + strconv.Itoa(total)
	}
}

func posInt(v int) string {
	if v <= 0 {
		return ""
	}
	return strconv.Itoa(v)
}

func clamp16(v int) uint16 {
	if v < 0 {
		return 0
	}
	if v > 65535 {
		return 65535
	}
	return uint16(v)
}
