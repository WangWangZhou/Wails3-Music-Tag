package lyrics

import (
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

func TestParseMultipleTimestamps(t *testing.T) {
	doc := Parse("[00:12.00][01:20.50]副歌\n[00:30.00]第二句")
	if len(doc.Lines) != 3 {
		t.Fatalf("应展开成 3 行，实际 %d: %+v", len(doc.Lines), doc.Lines)
	}
	if doc.Lines[0].At != 12*time.Second || doc.Lines[1].At != 80*time.Second+500*time.Millisecond {
		t.Fatalf("时间解析错误: %+v", doc.Lines[:2])
	}
	if doc.Lines[0].Text != "副歌" {
		t.Fatalf("文本解析错误: %q", doc.Lines[0].Text)
	}
}

func TestParseHeaderAndOffset(t *testing.T) {
	doc := Parse("[ti:夜曲]\n[ar:周杰伦]\n[offset:+500]\n[00:10.00]第一句")
	if len(doc.Header) != 3 {
		t.Fatalf("头部标签数 = %d", len(doc.Header))
	}
	if doc.Offset != 500 {
		t.Fatalf("offset = %d", doc.Offset)
	}
	// 正偏移表示歌词提前显示，时间应减 500ms。
	if doc.Lines[0].At != 9500*time.Millisecond {
		t.Fatalf("偏移未应用: %v", doc.Lines[0].At)
	}
}

// 偏移必须先应用再排序，否则 0.5 秒与 1 秒这两行会互换位置。
func TestOffsetBeforeSort(t *testing.T) {
	doc := Parse("[offset:-800]\n[00:00.50]A\n[00:01.00]B")
	if doc.Lines[0].At != 1300*time.Millisecond || doc.Lines[1].At != 1800*time.Millisecond {
		t.Fatalf("偏移结果错误: %+v", doc.Lines)
	}
	if doc.Lines[0].Text != "A" || doc.Lines[1].Text != "B" {
		t.Fatalf("偏移后顺序被打乱: %+v", doc.Lines)
	}
}

func TestFormatRoundTrip(t *testing.T) {
	src := "[ti:夜曲]\n[00:12.00]第一句\n[01:20.50]第二句"
	doc := Parse(src)
	out := Format(doc)
	if !strings.Contains(out, "[ti:夜曲]") {
		t.Fatalf("头部标签丢失: %q", out)
	}
	if !strings.Contains(out, "[00:12.00]第一句") {
		t.Fatalf("歌词行丢失: %q", out)
	}

	again := Parse(out)
	if len(again.Lines) != len(doc.Lines) {
		t.Fatalf("往返后行数变化: %d -> %d", len(doc.Lines), len(again.Lines))
	}
}

func TestOffsetClampsNegative(t *testing.T) {
	// 正偏移 = 歌词提前，0.5 秒那行会被推到 0 之前。
	res := Offset("[00:00.50]A\n[00:02.00]B", 1000)
	if res.Clamped != 1 {
		t.Fatalf("应钳制 1 行，实际 %d", res.Clamped)
	}
	if strings.Contains(res.Text, "[-") {
		t.Fatalf("生成了非法负时间戳: %q", res.Text)
	}
	if !strings.Contains(res.Text, "[00:00.00]A") {
		t.Fatalf("A 应被钳到 0: %q", res.Text)
	}
	if !strings.Contains(res.Text, "[00:01.00]B") {
		t.Fatalf("B 应变为 1 秒: %q", res.Text)
	}
}

// 导出时不能把 [offset:] 留在文本里，否则播放器会二次叠加。
// 注意语义：Parse 已经应用过一次文件内的 offset（播放器最终也会应用），
// 因此这里的结果是 10s - 0.5s（文件 offset）- 1s（用户再提前）。
func TestOffsetRemovesOffsetTag(t *testing.T) {
	res := Offset("[offset:+500]\n[00:10.00]A", 1000)
	if strings.Contains(res.Text, "[offset") {
		t.Fatalf("offset 标签未被移除: %q", res.Text)
	}
	if !strings.Contains(res.Text, "[00:08.50]A") {
		t.Fatalf("偏移计算错误: %q", res.Text)
	}
}

func TestClean(t *testing.T) {
	src := "[ti:夜曲]\n\n[00:05.00]B\n[00:01.00]A\n\n[00:05.00]"
	out, rep := Clean(src, []string{"reorder", "dropEmpty", "dropHeader"})
	if !rep.Reordered || rep.EmptyGone == 0 || rep.HeaderGone != 1 {
		t.Fatalf("报告异常: %+v", rep)
	}
	if strings.Contains(out, "[ti:") {
		t.Fatalf("头部标签未删除: %q", out)
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("空行未删除: %q", out)
	}
	if !strings.HasPrefix(lines[0], "[00:01.00]") {
		t.Fatalf("未按时间重排: %q", out)
	}
}

func TestCleanStripTime(t *testing.T) {
	out, rep := Clean("[00:01.00]A\n[00:02.00]B", []string{"stripTime"})
	if !rep.Stripped {
		t.Fatal("应标记为已去时间")
	}
	if strings.Contains(out, "[00:") {
		t.Fatalf("时间标签残留: %q", out)
	}
	if out != "A\nB" {
		t.Fatalf("got %q", out)
	}
}

func TestPlainTextStaysPlain(t *testing.T) {
	doc := Parse("第一句\n第二句")
	if !doc.Untimed {
		t.Fatal("纯文本歌词应标记为无时间轴")
	}
	for _, l := range doc.Lines {
		if l.HasTime() {
			t.Fatal("纯文本行不应被伪造时间戳")
		}
	}
}

func TestDetectUTF8(t *testing.T) {
	text, enc, err := Detect([]byte("[00:01.00]夜曲"))
	if err != nil {
		t.Fatal(err)
	}
	if enc != EncUTF8 || !strings.Contains(text, "夜曲") {
		t.Fatalf("got %q %q", enc, text)
	}
}

func TestDetectUTF8BOM(t *testing.T) {
	data := append([]byte{0xEF, 0xBB, 0xBF}, []byte("夜曲")...)
	text, enc, _ := Detect(data)
	if enc != EncUTF8BOM || text != "夜曲" {
		t.Fatalf("got %q %q", enc, text)
	}
}

func TestDetectUTF16(t *testing.T) {
	data, _, err := transform.Bytes(unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder(), []byte("夜曲歌词"))
	if err != nil {
		t.Fatal(err)
	}
	text, enc, _ := Detect(data)
	if enc != EncUTF16LE {
		t.Fatalf("编码 = %q", enc)
	}
	if text != "夜曲歌词" {
		t.Fatalf("文本 = %q", text)
	}
}

func TestDetectGB18030(t *testing.T) {
	src := "周杰伦的夜曲真好听"
	data, _, err := transform.Bytes(simplifiedchinese.GB18030.NewEncoder(), []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	text, enc, _ := Detect(data)
	if enc != EncGB18030 {
		t.Fatalf("编码 = %q，期望 gb18030", enc)
	}
	if text != src {
		t.Fatalf("文本 = %q，期望 %q", text, src)
	}
}

func TestDetectBig5(t *testing.T) {
	src := "周杰倫的夜曲真好聽"
	data, _, err := transform.Bytes(traditionalchinese.Big5.NewEncoder(), []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	text, enc, _ := Detect(data)
	if enc != EncBig5 {
		t.Fatalf("编码 = %q，期望 big5", enc)
	}
	if text != src {
		t.Fatalf("文本 = %q，期望 %q", text, src)
	}
}
