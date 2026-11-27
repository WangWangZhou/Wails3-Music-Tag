package rename

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// TemplateToRegex 把模板反推成正则，用于从文件名还原标签。
//
// 规则简单但必须成对：占位符变成命名捕获组，字面量做转义。
// 最后一个占位符用贪婪匹配，其余用非贪婪，否则
// "{artist} - {title}" 遇到 "A - B - C" 时艺术家的组会吞到最后一个连字符。
func TemplateToRegex(template string) (string, []string, error) {
	if strings.TrimSpace(template) == "" {
		template = DefaultTemplate
	}
	var b strings.Builder
	b.WriteString("^")

	var fields []string
	for i := 0; i < len(template); {
		open := strings.IndexByte(template[i:], '{')
		if open < 0 {
			b.WriteString(regexp.QuoteMeta(template[i:]))
			break
		}
		start := i + open
		close := strings.IndexByte(template[start:], '}')
		if close < 0 {
			return "", nil, fmt.Errorf("模板中的 { 没有闭合")
		}
		b.WriteString(regexp.QuoteMeta(template[i:start]))

		key := strings.ToLower(strings.TrimSpace(template[start+1 : start+close]))
		if _, ok := placeholders[key]; !ok {
			return "", nil, fmt.Errorf("无法识别的占位符：{%s}", key)
		}
		fields = append(fields, key)
		b.WriteString(fmt.Sprintf("(?P<%s>", key))
		// 后面的模板里若还有占位符，当前这个就必须非贪婪。
		if strings.IndexByte(template[start+close+1:], '{') >= 0 {
			b.WriteString(".+?")
		} else {
			b.WriteString(".+")
		}
		b.WriteString(")")
		i = start + close + 1
	}
	b.WriteString("$")

	if len(fields) == 0 {
		return "", nil, fmt.Errorf("模板里没有任何占位符，无法反解")
	}
	return b.String(), fields, nil
}

// ParseByTemplate 用模板从文件名还原字段。name 应已去掉扩展名。
func ParseByTemplate(name, template string) (model.TagFields, []string, error) {
	pattern, fields, err := TemplateToRegex(template)
	if err != nil {
		return model.TagFields{}, nil, err
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return model.TagFields{}, nil, fmt.Errorf("模板无法编译为正则：%v", err)
	}
	m := re.FindStringSubmatch(name)
	if m == nil {
		return model.TagFields{}, nil, fmt.Errorf("文件名与该模板不匹配")
	}

	out := model.TagFields{}
	missing := make([]string, 0, len(fields))
	for i, field := range fields {
		value := strings.TrimSpace(m[i+1])
		if value == "" {
			missing = append(missing, field)
			continue
		}
		if !assign(&out, field, value) {
			return model.TagFields{}, nil, fmt.Errorf("字段 %s 的值 %q 不是合法数字", field, value)
		}
	}
	return out, missing, nil
}

// defaultMappings 让"命名捕获组与字段同名"的正则无需额外配置。
// 例如 (?P<artist>...) 自动映射到 artist。用户上手时最常写的就是这种，
// 强制先去填一张映射表会让功能显得不可用。
var defaultMappings = map[string]string{
	"title": "title", "artist": "artist", "album": "album",
	"albumartist": "albumartist", "composer": "composer", "genre": "genre",
	"year": "year", "track": "track", "disc": "disc",
}

// ParseByRegex 用正则从文件名还原字段。
// mappings 的键是捕获组名；匿名捕获组用 "1" "2" 这样的序号。
func ParseByRegex(name, pattern string, mappings map[string]string) (model.TagFields, []string, error) {
	if strings.TrimSpace(pattern) == "" {
		return model.TagFields{}, nil, fmt.Errorf("正则表达式为空")
	}
	if len(mappings) == 0 {
		mappings = defaultMappings
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return model.TagFields{}, nil, fmt.Errorf("正则表达式无效：%v", err)
	}
	m := re.FindStringSubmatch(name)
	if m == nil {
		return model.TagFields{}, nil, fmt.Errorf("文件名与该正则不匹配")
	}
	names := re.SubexpNames()

	out := model.TagFields{}
	missing := []string{}
	assigned := 0

	for i, group := range names {
		if i == 0 || group == "" {
			continue
		}
		field, ok := mappings[group]
		if !ok {
			continue
		}
		value := strings.TrimSpace(m[i])
		if value == "" {
			missing = append(missing, field)
			continue
		}
		if !assign(&out, field, value) {
			return model.TagFields{}, nil, fmt.Errorf("字段 %s 的值 %q 不是合法数字", field, value)
		}
		assigned++
	}

	// 没有命名组或没有映射时，退回按序号映射。
	if assigned == 0 && len(mappings) > 0 {
		for key, field := range mappings {
			idx, err := strconv.Atoi(key)
			if err != nil || idx <= 0 || idx >= len(m) {
				continue
			}
			value := strings.TrimSpace(m[idx])
			if value == "" {
				missing = append(missing, field)
				continue
			}
			if !assign(&out, field, value) {
				return model.TagFields{}, nil, fmt.Errorf("字段 %s 的值 %q 不是合法数字", field, value)
			}
			assigned++
		}
	}

	if assigned == 0 {
		return model.TagFields{}, nil, fmt.Errorf("没有任何捕获组被映射到字段")
	}
	return out, missing, nil
}

// assign 把字符串写进对应字段，数字字段做校验。
func assign(f *model.TagFields, field, value string) bool {
	switch field {
	case "title":
		f.Title = value
	case "artist":
		f.Artist = value
	case "album":
		f.Album = value
	case "albumartist":
		f.AlbumArtist = value
	case "composer":
		f.Composer = value
	case "genre":
		f.Genre = value
	case "year", "track", "disc":
		n, ok := parseNumber(value)
		if !ok {
			return false
		}
		switch field {
		case "year":
			f.Year = n
		case "track":
			f.TrackNumber = n
		case "disc":
			f.DiscNumber = n
		}
	default:
		return false
	}
	return true
}

// parseNumber 容忍 "01" "01/12" "2005年" 三种常见写法。
func parseNumber(v string) (int, bool) {
	v = strings.TrimSpace(v)
	if i := strings.IndexAny(v, "/"); i > 0 {
		v = v[:i]
	}
	digits := strings.Builder{}
	for _, r := range v {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
			continue
		}
		if digits.Len() > 0 {
			break
		}
	}
	if digits.Len() == 0 {
		return 0, false
	}
	n, err := strconv.Atoi(digits.String())
	if err != nil {
		return 0, false
	}
	return n, true
}

// PatchOf 把解析结果转成补丁。空字符串字段不进补丁，
// 这是"解析失败不清空原值"的最后一道闸门。
func PatchOf(f model.TagFields) model.FieldPatch {
	var p model.FieldPatch
	set := func(dst **string, v string) {
		if v == "" {
			return
		}
		value := v
		*dst = &value
	}
	set(&p.Title, f.Title)
	set(&p.Artist, f.Artist)
	set(&p.Album, f.Album)
	set(&p.AlbumArtist, f.AlbumArtist)
	set(&p.Composer, f.Composer)
	set(&p.Genre, f.Genre)
	if f.Year > 0 {
		v := f.Year
		p.Year = &v
	}
	if f.TrackNumber > 0 {
		v := f.TrackNumber
		p.TrackNumber = &v
	}
	if f.DiscNumber > 0 {
		v := f.DiscNumber
		p.DiscNumber = &v
	}
	return p
}
