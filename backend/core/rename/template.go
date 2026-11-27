// Package rename 负责文件名与标签之间的转换：模板渲染、非法字符处理、
// 冲突消解、按模板或正则反向解析。
//
// 这一层是纯函数，不碰磁盘也不碰 Wails：所有涉及目录状态的判断
// （目标是否已存在）由调用方以回调形式传入，便于单测覆盖
// Windows 保留名、超长、大小写等平台差异。
package rename

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// DefaultTemplate 是首次打开重命名面板时的默认值。
// 选"歌手 - 歌名"而不是"歌名 - 歌手"，是因为中文曲库的常见命名习惯如此，
// 且按文件名排序时同一歌手的歌会自然聚在一起。
const DefaultTemplate = "{artist} - {title}"

// placeholders 是全量占位符清单。键是小写形式，渲染时对大小写不敏感，
// 这样用户写 {Artist} 也不会失败。
var placeholders = map[string]string{
	"title":       "歌名",
	"artist":      "艺术家",
	"album":       "专辑",
	"albumartist": "专辑艺术家",
	"composer":    "作曲",
	"genre":       "流派",
	"year":        "年份",
	"track":       "音轨号",
	"disc":        "碟号",
}

// maxNameRunes 是重命名后的字符数上限。
// Windows 单个文件名上限 255 个 UTF-16 单元，这里留出余量到 200，
// 既避开代理对折算误差，也给"同一目录下再加序号"留出空间。
const maxNameRunes = 200

// Render 用标签字段渲染模板。
//
// 空值处理是这里最容易被忽略的地方：{artist} 为空时，
// "歌手 - 歌名"会渲染成 " - 歌名"。渲染后统一清理首尾与重复的
// 分隔符，才能得到 "歌名" 而不是一个以连字符开头的怪名字。
func Render(template string, f model.TagFields) string {
	if strings.TrimSpace(template) == "" {
		template = DefaultTemplate
	}
	var b strings.Builder
	b.Grow(len(template) + 32)

	for i := 0; i < len(template); {
		if template[i] != '{' {
			b.WriteByte(template[i])
			i++
			continue
		}
		end := strings.IndexByte(template[i:], '}')
		if end < 0 {
			// 未闭合的花括号按字面量处理，不报错：
			// 用户在输入过程中必然会出现中间态。
			b.WriteString(template[i:])
			break
		}
		key := strings.ToLower(strings.TrimSpace(template[i+1 : i+end]))
		if value, ok := fieldValue(key, f); ok {
			b.WriteString(value)
			i += end + 1
			continue
		}
		// 未知占位符原样保留，配合 Check 提示用户改掉，
		// 而不是静默丢掉——静默丢弃会让人以为模板生效了。
		b.WriteString(template[i : i+end+1])
		i += end + 1
	}

	return Cleanup(b.String())
}

func fieldValue(key string, f model.TagFields) (string, bool) {
	switch key {
	case "title":
		return f.Title, true
	case "artist":
		return f.Artist, true
	case "album":
		return f.Album, true
	case "albumartist":
		return f.AlbumArtist, true
	case "composer":
		return f.Composer, true
	case "genre":
		return f.Genre, true
	case "year":
		if f.Year > 0 {
			return fmt.Sprintf("%04d", f.Year), true
		}
		return "", true
	case "track":
		if f.TrackNumber > 0 {
			return fmt.Sprintf("%02d", f.TrackNumber), true
		}
		return "", true
	case "disc":
		if f.DiscNumber > 0 {
			return fmt.Sprintf("%02d", f.DiscNumber), true
		}
		return "", true
	}
	return "", false
}

// Cleanup 去掉空字段留下的多余分隔符与空白。
//
// 只处理"出现在首尾的连字符"和"连续空白"两类，不做更激进的猜测：
// 用户模板里可能本来就想写 "A - B"，把中间的连字符删掉反而错。
func Cleanup(s string) string {
	s = strings.TrimSpace(s)
	// 折叠连续空格
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	for {
		trimmed := s
		trimmed = strings.TrimPrefix(trimmed, "- ")
		trimmed = strings.TrimPrefix(trimmed, "-")
		trimmed = strings.TrimSuffix(trimmed, " -")
		trimmed = strings.TrimSuffix(trimmed, "-")
		trimmed = strings.TrimSpace(trimmed)
		if trimmed == s {
			break
		}
		s = trimmed
	}
	return strings.Trim(s, ".")
}

// illegal 是 Windows 文件名禁用字符集合。即便当前系统是 Linux，
// 也一律按最严的规则处理：曲库经常会被拷到 Windows 或手机上。
const illegal = `<>:"/\|?*`

// reservedNames 是 Windows 的设备保留名。带扩展名同样非法，
// 例如 "CON.mp3" 也无法创建。
var reservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// Sanitize 把任意字符串变成合法文件名主干（不含扩展名）。
func Sanitize(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		switch {
		case r < 0x20 || r == 0x7F:
			// 控制字符直接丢弃，换成下划线会让名字变得难读。
			continue
		case strings.ContainsRune(illegal, r):
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	// Windows 不允许文件名以点或空格结尾。
	out = strings.TrimRight(out, ". ")
	if out == "" {
		out = "未命名"
	}
	if isReserved(out) {
		// 加下划线而不是报错：用户要的是能存下来的文件，
		// 不是一条"你的歌名取得不对"的提示。
		out = "_" + out
	}
	return out
}

func isReserved(name string) bool {
	base := name
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	return reservedNames[strings.ToUpper(strings.TrimSpace(base))]
}

// Truncate 按字符数截断主干，扩展名由调用方单独拼接。
// 按 rune 而非 byte 计数：中文歌名按字节算会在 60 多个字时就被砍掉，
// 而实际允许的长度远大于此。
func Truncate(stem string, limit int) string {
	if limit <= 0 {
		limit = maxNameRunes
	}
	if utf8.RuneCountInString(stem) <= limit {
		return stem
	}
	runes := []rune(stem)
	return string(runes[:limit])
}

// BuildName 把主干与扩展名拼成最终文件名，并保证长度合规。
func BuildName(stem, ext string) string {
	stem = Sanitize(stem)
	stem = Truncate(stem, maxNameRunes)
	if ext != "" && !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return stem + ext
}

// Check 校验模板：找出未知占位符，并用一条示例数据渲染出效果。
func Check(template string) model.TemplateCheck {
	if strings.TrimSpace(template) == "" {
		template = DefaultTemplate
	}
	sample := model.TagFields{
		Title: "夜曲", Artist: "周杰伦", Album: "十一月的萧邦",
		AlbumArtist: "周杰伦", Composer: "周杰伦", Genre: "流行",
		Year: 2005, TrackNumber: 1, DiscNumber: 1,
	}
	out := model.TemplateCheck{OK: true, Sample: BuildName(Render(template, sample), ".mp3")}

	seen := map[string]bool{}
	for i := 0; i < len(template); {
		open := strings.IndexByte(template[i:], '{')
		if open < 0 {
			break
		}
		start := i + open
		close := strings.IndexByte(template[start:], '}')
		if close < 0 {
			break
		}
		key := strings.ToLower(strings.TrimSpace(template[start+1 : start+close]))
		i = start + close + 1
		if _, ok := placeholders[key]; ok {
			continue
		}
		if !seen[key] {
			seen[key] = true
			out.Unknown = append(out.Unknown, key)
		}
	}
	if len(out.Unknown) > 0 {
		out.OK = false
		out.Message = "存在无法识别的占位符：" + strings.Join(out.Unknown, "、")
	}
	return out
}

// PlaceholderList 返回占位符清单，供前端渲染帮助文本，避免前后端各写一份。
func PlaceholderList() []model.Placeholder {
	out := make([]model.Placeholder, 0, len(placeholders))
	for _, key := range []string{"artist", "title", "album", "albumartist", "composer", "genre", "year", "track", "disc"} {
		out = append(out, model.Placeholder{Key: key, Label: placeholders[key]})
	}
	return out
}

// StemAndExt 拆出主干与扩展名。用 filepath.Ext 而不是最后一段点，
// 因为 ".mp3" 这种纯扩展名文件需要特殊处理。
func StemAndExt(name string) (string, string) {
	ext := filepath.Ext(name)
	if ext == name {
		return "", name
	}
	return strings.TrimSuffix(name, ext), ext
}
