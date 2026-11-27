package tag

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// makeJPEG 生成一张纯色 JPEG，避免测试依赖外部图片文件。
func makeJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 30, G: 120, B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// prepareSample 复制第一首样本到临时目录，并写入确定的标签。
func prepareSample(t *testing.T) (string, model.TagFields) {
	t.Helper()
	src := os.Getenv("MELOTAG_TEST_AUDIO")
	if src == "" {
		t.Skip("未设置 MELOTAG_TEST_AUDIO，跳过需要真实样本的测试")
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Skipf("样本目录不可读: %v", err)
	}

	var data []byte
	var ext string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			continue
		}
		data = b
		ext = filepath.Ext(e.Name())
		break
	}
	if data == nil {
		t.Skip("样本目录为空")
	}

	dst := filepath.Join(t.TempDir(), "media"+ext)
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
	fields := model.TagFields{
		Title: "夜曲", Artist: "周杰伦", Album: "十一月的萧邦", Year: 2005,
	}
	if err := Write(dst, fields, Options{}); err != nil {
		t.Fatalf("准备样本失败: %v", err)
	}
	return dst, fields
}

func TestWriteCoverAndLyrics(t *testing.T) {
	path, fields := prepareSample(t)
	img := makeJPEG(t, 300, 300)
	text := "[ti:夜曲]\n[00:12.00]一群嗜血的蚂蚁"

	err := WriteAll(path, Request{
		Fields: fields,
		Cover:  &CoverAction{Data: img, MIME: "image/jpeg", Type: DefaultCoverType},
		Lyrics: &LyricsUpdate{Text: text},
	})
	if err != nil {
		t.Fatalf("写入封面与歌词失败: %v", err)
	}

	cover, err := ReadCover(path)
	if err != nil {
		t.Fatalf("读取封面失败: %v", err)
	}
	if cover.MIME != "image/jpeg" {
		t.Fatalf("MIME = %q", cover.MIME)
	}
	if cover.Width != 300 || cover.Height != 300 {
		t.Fatalf("尺寸 = %dx%d", cover.Width, cover.Height)
	}
	if cover.Type != DefaultCoverType {
		t.Fatalf("类型 = %d", cover.Type)
	}

	lrc, err := ReadLyrics(path)
	if err != nil {
		t.Fatalf("读取歌词失败: %v", err)
	}
	if lrc.Text != text {
		t.Fatalf("歌词 = %q", lrc.Text)
	}
	if !lrc.Timed {
		t.Fatal("应识别为同步歌词")
	}
}

// 只改标签字段时，封面与歌词必须原样保留。
func TestFieldsWriteKeepsCoverAndLyrics(t *testing.T) {
	path, fields := prepareSample(t)
	img := makeJPEG(t, 200, 200)
	text := "[00:01.00]测试歌词"

	if err := WriteAll(path, Request{
		Fields: fields,
		Cover:  &CoverAction{Data: img, MIME: "image/jpeg", Type: DefaultCoverType},
		Lyrics: &LyricsUpdate{Text: text},
	}); err != nil {
		t.Fatal(err)
	}

	next := fields
	next.Genre = "流行"
	if err := Write(path, next, Options{}); err != nil {
		t.Fatal(err)
	}

	if _, err := ReadCover(path); err != nil {
		t.Fatalf("改字段后封面丢失: %v", err)
	}
	lrc, err := ReadLyrics(path)
	if err != nil || lrc.Text != text {
		t.Fatalf("改字段后歌词丢失: %v %q", err, lrc.Text)
	}
}

func TestRemoveCover(t *testing.T) {
	path, fields := prepareSample(t)
	img := makeJPEG(t, 200, 200)
	if err := WriteAll(path, Request{
		Fields: fields,
		Cover:  &CoverAction{Data: img, MIME: "image/jpeg", Type: DefaultCoverType},
	}); err != nil {
		t.Fatal(err)
	}

	if err := WriteAll(path, Request{
		Fields: fields,
		Cover:  &CoverAction{Remove: true, Type: DefaultCoverType},
	}); err != nil {
		t.Fatalf("移除封面失败: %v", err)
	}

	if _, err := ReadCover(path); err == nil {
		t.Fatal("封面应已被移除")
	}
}

func TestRemoveLyrics(t *testing.T) {
	path, fields := prepareSample(t)
	if err := WriteAll(path, Request{
		Fields: fields,
		Lyrics: &LyricsUpdate{Text: "[00:01.00]test"},
	}); err != nil {
		t.Fatal(err)
	}
	// 空串表示删除。
	if err := WriteAll(path, Request{
		Fields: fields,
		Lyrics: &LyricsUpdate{Text: ""},
	}); err != nil {
		t.Fatal(err)
	}
	lrc, err := ReadLyrics(path)
	if err != nil {
		t.Fatal(err)
	}
	if lrc.Text != "" {
		t.Fatalf("歌词未被删除: %q", lrc.Text)
	}
}

// 写入封面后，标签字段不能被内存零值覆盖：
// 这是"只换封面结果标签全空"这类事故的回归测试。
func TestCoverWriteKeepsFields(t *testing.T) {
	path, fields := prepareSample(t)
	if err := WriteAll(path, Request{
		Fields: fields,
		Cover:  &CoverAction{Data: makeJPEG(t, 100, 100), MIME: "image/jpeg", Type: DefaultCoverType},
	}); err != nil {
		t.Fatal(err)
	}

	doc, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Fields.Title != fields.Title || doc.Fields.Artist != fields.Artist {
		t.Fatalf("字段被覆盖: %+v", doc.Fields)
	}
	if doc.Fields.Year != fields.Year {
		t.Fatalf("年份被覆盖: %d", doc.Fields.Year)
	}
}
