// Package textconv 负责标签与文件名的简繁转换。
//
// 两条必须在代码里落实的规则：
//  1. 日文假名不参与转换。opencc 的词表按汉字工作，但整串喂进去时
//     会把"々"、"ヶ"这类符号和部分假名连写的词一起改写，日文曲库会变形；
//  2. 转换只按"段"处理文本：中文段转换、假名段原样保留，再拼回去。
package textconv

import (
	"strings"
	"sync"
	"unicode"

	"github.com/longbridgeapp/opencc"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// 转换方向。与接口文档的 ConvertDirection 枚举一致。
const (
	DirectionS2T  = "s2t"  // 简体 → 繁体（通用）
	DirectionT2S  = "t2s"  // 繁体 → 简体
	DirectionS2TW = "s2tw" // 简体 → 台湾正体（含词汇替换）
	DirectionT2SW = "tw2s" // 台湾正体 → 简体
)

var validDirections = map[string]bool{
	DirectionS2T:  true,
	DirectionT2S:  true,
	DirectionS2TW: true,
	DirectionT2SW: true,
}

// 词典加载不便宜（几十万条），按方向缓存。
// OpenCC 实例内部有可变状态，不能并发调用，因此每个实例配一把锁。
type entry struct {
	mu sync.Mutex
	cc *opencc.OpenCC
}

var (
	cacheMu sync.Mutex
	cache   = map[string]*entry{}
)

func converterFor(direction string) (*entry, error) {
	cacheMu.Lock()
	defer cacheMu.Unlock()

	if e, ok := cache[direction]; ok {
		return e, nil
	}
	cc, err := opencc.New(direction)
	if err != nil {
		// 加载失败不缓存：下次调用还可以重试，避免一次磁盘抖动永久失效。
		return nil, model.WrapError(model.CodeInternal, direction, "无法加载简繁词典", err)
	}
	e := &entry{cc: cc}
	cache[direction] = e
	return e, nil
}

// Valid 判断方向是否合法。
func Valid(direction string) bool { return validDirections[direction] }

// Text 转换一段文本，日文假名原样保留。
func Text(text, direction string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return text, nil
	}
	if !Valid(direction) {
		return "", model.NewError(model.CodeInvalidInput, direction, "未知的转换方向").
			WithHint("可选方向：s2t、t2s、s2tw、tw2s")
	}

	e, err := converterFor(direction)
	if err != nil {
		return "", err
	}

	var out strings.Builder
	out.Grow(len(text) * 2)

	for _, segment := range splitByKana(text) {
		if !segment.convert {
			out.WriteString(segment.text)
			continue
		}
		e.mu.Lock()
		converted, cerr := e.cc.Convert(segment.text)
		e.mu.Unlock()
		if cerr != nil {
			// 词典对某些符号会报错，这类失败按"原样保留"处理：
			// 让整行转换因为一个特殊字符而失败，用户体验更差。
			out.WriteString(segment.text)
			continue
		}
		out.WriteString(converted)
	}
	return out.String(), nil
}

// segment 是一段待转换或原样保留的文本。
type segment struct {
	text    string
	convert bool
}

// kana 判断是否为日文假名（含长音符与重复符）。
//
// 只看字符本身够用：简繁转换的目的字都在汉字区，
// 而假名区（3040-30FF）与半角片假名（FF66-FF9D）不可能出现在中文里。
func isKana(r rune) bool {
	switch {
	case r >= 0x3040 && r <= 0x30FF: // 平假名 + 片假名
		return true
	case r == 0x30FC: // 长音符（已含在上面的区间，显式写出便于阅读）
		return true
	case r >= 0xFF66 && r <= 0xFF9D: // 半角片假名
		return true
	case r == '々' || r == '〆' || r == 'ヶ':
		return true
	}
	return false
}

// splitByKana 把文本切成"可转换"与"假名"两类片段。
//
// 空白不单独切分：它是两种语言共用的，跟着相邻片段走可以少切几次，
// 也避免出现" "这种无意义的片段。
func splitByKana(text string) []segment {
	var (
		out     []segment
		buf     strings.Builder
		mode    = false
		started = false
	)

	flush := func() {
		if buf.Len() == 0 {
			return
		}
		out = append(out, segment{text: buf.String(), convert: mode})
		buf.Reset()
	}

	for _, r := range text {
		k := isKana(r)
		if unicode.IsSpace(r) {
			buf.WriteRune(r)
			continue
		}
		if !started {
			mode = !k
			started = true
			buf.WriteRune(r)
			continue
		}
		// 当前段是"可转换"时，遇到假名要切；当前段是假名时，
		// 遇到非假名要切。两种情况合并成 k == mode。
		if k == mode {
			flush()
			mode = !k
		}
		buf.WriteRune(r)
	}
	flush()
	return out
}

// Fields 转换一组标签字段，返回新值与"实际发生变化的字段名"。
//
// 只转动文本字段：年份、音轨号这些是数字，碰它们没有意义，
// 却可能因为词典把全角数字改成半角而制造出"莫名奇妙的改动"。
func Fields(in model.TagFields, direction string) (model.TagFields, []string, error) {
	out := in
	changed := make([]string, 0, 6)

	convert := func(field string, value string, set func(string)) error {
		next, err := Text(value, direction)
		if err != nil {
			return err
		}
		if next == value {
			return nil
		}
		set(next)
		changed = append(changed, field)
		return nil
	}

	if err := convert("title", in.Title, func(v string) { out.Title = v }); err != nil {
		return in, nil, err
	}
	if err := convert("artist", in.Artist, func(v string) { out.Artist = v }); err != nil {
		return in, nil, err
	}
	if err := convert("album", in.Album, func(v string) { out.Album = v }); err != nil {
		return in, nil, err
	}
	if err := convert("albumArtist", in.AlbumArtist, func(v string) { out.AlbumArtist = v }); err != nil {
		return in, nil, err
	}
	if err := convert("composer", in.Composer, func(v string) { out.Composer = v }); err != nil {
		return in, nil, err
	}
	if err := convert("lyricist", in.Lyricist, func(v string) { out.Lyricist = v }); err != nil {
		return in, nil, err
	}
	if err := convert("genre", in.Genre, func(v string) { out.Genre = v }); err != nil {
		return in, nil, err
	}
	if err := convert("comment", in.Comment, func(v string) { out.Comment = v }); err != nil {
		return in, nil, err
	}

	return out, changed, nil
}
