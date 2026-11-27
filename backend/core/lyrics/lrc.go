package lyrics

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// Tag 是 LRC 头部元信息，如 [ar:艺术家]、[offset:+200]。
type Tag struct {
	Key   string
	Value string
}

// Line 是一行歌词。At 为负表示这行没有时间标签（纯文本行）。
type Line struct {
	At   time.Duration
	Text string
}

// HasTime 表示该行带时间轴。
func (l Line) HasTime() bool { return l.At >= 0 }

// Document 是解析后的 LRC。
type Document struct {
	Header []Tag
	Lines  []Line
	// Offset 来自 [offset:] 标签，单位毫秒。正数表示歌词提前显示。
	Offset int
	// Untimed 为真说明整篇没有一行带时间，即纯文本歌词。
	Untimed bool
}

// Parse 解析 LRC 文本。
//
// 三处容易做错的地方都在这里处理：
//  1. 一行可能有多个时间标签（[00:12.00][01:20.00]副歌），必须展开成多行；
//  2. [offset:] 是整篇偏移，要在排序之前应用，否则偏移后行序会乱；
//  3. 头部标签与歌词行混在同一行的情况下，剩余文本不能带上标签。
func Parse(text string) *Document {
	doc := &Document{}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			doc.Lines = append(doc.Lines, Line{At: -1, Text: ""})
			continue
		}

		var times []time.Duration
		metaSeen := false
		rest := line
		for strings.HasPrefix(rest, "[") {
			end := strings.IndexByte(rest, ']')
			if end < 0 {
				break
			}
			inner := rest[1:end]
			rest = rest[end+1:]

			if at, ok := parseTimeTag(inner); ok {
				times = append(times, at)
				continue
			}
			if k, v, ok := parseMetaTag(inner); ok {
				metaSeen = true
				doc.Header = append(doc.Header, Tag{Key: k, Value: v})
				if strings.EqualFold(k, "offset") {
					doc.Offset = parseOffset(v)
				}
				continue
			}
			// 既不是时间也不是已知元信息：当作普通方括号文本还回去。
			rest = "[" + inner + "]" + rest
			break
		}

		body := strings.TrimSpace(rest)
		if len(times) == 0 {
			// 只含 [ti:] [ar:] 这类头部标签的行不是歌词，
			// 当成空行塞进列表会在去空行后仍留下一个空占位。
			if body == "" && metaSeen {
				continue
			}
			doc.Lines = append(doc.Lines, Line{At: -1, Text: body})
			continue
		}
		for _, at := range times {
			doc.Lines = append(doc.Lines, Line{At: at, Text: body})
		}
	}

	if doc.Offset != 0 {
		applyOffset(doc, doc.Offset)
	}
	doc.Untimed = true
	for _, l := range doc.Lines {
		if l.HasTime() {
			doc.Untimed = false
			break
		}
	}
	return doc
}

// parseTimeTag 解析 "mm:ss" / "mm:ss.xx" / "mm:ss:xx"。
func parseTimeTag(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	colon := strings.IndexByte(s, ':')
	if colon <= 0 {
		return 0, false
	}
	minutes, err := strconv.Atoi(strings.TrimSpace(s[:colon]))
	if err != nil || minutes < 0 {
		return 0, false
	}
	rest := strings.TrimSpace(s[colon+1:])

	// 秒与百分秒的分隔既可能是点，也可能是第二个冒号。
	sep := strings.IndexAny(rest, ".:")
	secPart := rest
	fracPart := ""
	if sep >= 0 {
		secPart = rest[:sep]
		fracPart = rest[sep+1:]
	}
	seconds, err := strconv.Atoi(strings.TrimSpace(secPart))
	if err != nil || seconds < 0 {
		return 0, false
	}

	var millis int
	if fracPart != "" {
		fracPart = strings.TrimSpace(fracPart)
		digits, err := strconv.Atoi(fracPart)
		if err != nil {
			// 百分秒里混了非数字，说明这不是时间标签。
			return 0, false
		}
		switch len(fracPart) {
		case 1:
			millis = digits * 100
		case 2:
			millis = digits * 10
		case 3:
			millis = digits
		default:
			millis = digits / 10
		}
	}
	return time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second + time.Duration(millis)*time.Millisecond, true
}

// parseMetaTag 解析 "ar:某某" 这类头部标签。
func parseMetaTag(s string) (string, string, bool) {
	i := strings.IndexByte(s, ':')
	if i <= 0 {
		return "", "", false
	}
	key := strings.TrimSpace(s[:i])
	if key == "" {
		return "", "", false
	}
	for _, r := range key {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && r != '#' && r != '_' {
			return "", "", false
		}
	}
	return key, strings.TrimSpace(s[i+1:]), true
}

func parseOffset(v string) int {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimPrefix(v, "+"))
	if err != nil {
		return 0
	}
	return n
}

// Format 把文档还原成 LRC 文本。
func Format(doc *Document) string {
	var b strings.Builder
	for _, t := range doc.Header {
		b.WriteString("[")
		b.WriteString(t.Key)
		b.WriteString(":")
		b.WriteString(t.Value)
		b.WriteString("]\n")
	}

	lines := OrderedLines(doc)
	for _, l := range lines {
		if l.HasTime() {
			b.WriteString(formatTime(l.At))
		}
		b.WriteString(l.Text)
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// OrderedLines 返回按时间排序的行；无时间的行保持原顺序排在最后。
// 不修改原文档。
func OrderedLines(doc *Document) []Line {
	out := make([]Line, len(doc.Lines))
	copy(out, doc.Lines)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.HasTime() != b.HasTime() {
			return a.HasTime()
		}
		if !a.HasTime() {
			return false
		}
		return a.At < b.At
	})
	return out
}

func formatTime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d / time.Millisecond)
	ms := total % 1000
	total /= 1000
	sec := total % 60
	min := total / 60
	// 用百分秒而不是毫秒：LRC 的通用写法是两位小数，
	// 三位会让部分老播放器把最后一位当成文本。
	return "[" + pad2(min) + ":" + pad2(sec) + "." + pad2(ms/10) + "]"
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// OffsetResult 是整体偏移的结果。
type OffsetResult struct {
	Text    string
	Clamped int
}

// Offset 把所有带时间的行整体平移 ms 毫秒。
//
// 负向偏移会把开头几行推到 0 之前。这里钳到 0 并回报条数，
// 而不是生成 "[-00:01.00]" 这种非法时间戳——那会让整篇歌词
// 在播放器里直接解析失败。
func Offset(text string, ms int) OffsetResult {
	doc := Parse(text)
	// 解析时已经应用过一次 [offset:]，这里把标签也一并更新，
	// 否则用户导出后会被播放器再叠加一次偏移。
	for i := range doc.Header {
		if strings.EqualFold(doc.Header[i].Key, "offset") {
			doc.Header = append(doc.Header[:i], doc.Header[i+1:]...)
			break
		}
	}
	clamped := applyOffset(doc, ms)
	doc.Offset = 0

	return OffsetResult{Text: Format(doc), Clamped: clamped}
}

func applyOffset(doc *Document, ms int) int {
	if ms == 0 {
		return 0
	}
	// 按 LRC 惯例，offset 为正表示歌词要提前显示，即时间戳变小。
	// 用减法而不是加法，与用户"歌词晚了，往前调 500ms"的直觉一致。
	delta := time.Duration(ms) * time.Millisecond
	clamped := 0
	for i := range doc.Lines {
		if !doc.Lines[i].HasTime() {
			continue
		}
		next := doc.Lines[i].At - delta
		if next < 0 {
			next = 0
			clamped++
		}
		doc.Lines[i].At = next
	}
	return clamped
}

// CleanReport 说明清洗做了什么，供界面回显"删了几行、合并了几条"。
type CleanReport struct {
	Reordered   bool
	Stripped    bool
	EmptyGone   int
	HeaderGone  int
	MergedCount int
}

// Clean 按给定操作清洗歌词。ops 取值为：
// reorder / stripTime / dropEmpty / dropHeader。
//
// 返回清洗后的文本，调用方先展示给用户确认，再决定是否写入。
func Clean(text string, ops []string) (string, CleanReport) {
	doc := Parse(text)
	var rep CleanReport

	stripped := false
	for _, op := range ops {
		switch op {
		case "stripTime":
			stripped = true
		}
	}

	if stripped {
		for i := range doc.Lines {
			doc.Lines[i].At = -1
		}
		rep.Stripped = true
	}

	for _, op := range ops {
		switch op {
		case "dropHeader":
			rep.HeaderGone = len(doc.Header)
			doc.Header = nil
		case "dropEmpty":
			kept := doc.Lines[:0]
			for _, l := range doc.Lines {
				if strings.TrimSpace(l.Text) == "" {
					rep.EmptyGone++
					continue
				}
				kept = append(kept, l)
			}
			doc.Lines = kept
		}
	}

	// 重排放在最后：前面的删除操作会让"是否需要重排"的判断失效。
	for _, op := range ops {
		if op == "reorder" {
			before := append([]Line(nil), doc.Lines...)
			doc.Lines = OrderedLines(doc)
			rep.Reordered = true
			rep.MergedCount = countTimeRepeats(doc.Lines)
			_ = before
		}
	}

	return Format(doc), rep
}

// countTimeRepeats 统计同一时间点出现多行的情况。
// 多时间戳展开后这是正常现象，界面提示一下即可，不做合并，
// 合并成一行会丢失"同一时刻多语种"这类信息。
func countTimeRepeats(lines []Line) int {
	seen := map[time.Duration]int{}
	dup := 0
	for _, l := range lines {
		if !l.HasTime() {
			continue
		}
		seen[l.At]++
		if seen[l.At] == 2 {
			dup++
		}
	}
	return dup
}
