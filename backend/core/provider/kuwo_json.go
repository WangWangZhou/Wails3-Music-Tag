package provider

import (
	"encoding/json"
	"strings"
)

// parseKuwoList 解析酷我搜索接口返回的"单引号伪 JSON"。
//
// 这个接口的返回形如：
//
//	{'abslist':[{'SONGNAME':'夜曲','ARTIST':'周杰伦','DURATION':'226'}], 'total':'1'}
//
// 不能简单地做 ' → " 的整体替换：歌名里的撇号（Guns N' Roses、Don't Stop、
// O'Reilly）会被当成字符串结束符，整段 JSON 直接失效。
// 判断规则是：只有右引号后面（跳过空白）紧跟 , : } ] 或输入结束时，
// 才把它当成结束引号；否则还原成 \u0027 保留在字符串里。
func parseKuwoList(raw string) ([]kuwoItem, error) {
	start := strings.Index(raw, "{")
	if start < 0 {
		return nil, errNotJSON
	}
	normalized := normalizeSingleQuoted(unescapeHTML(raw[start:]))

	var payload struct {
		AbsList []kuwoItem `json:"abslist"`
	}
	if err := json.Unmarshal([]byte(normalized), &payload); err != nil {
		return nil, err
	}
	return payload.AbsList, nil
}

// errNotJSON 表示响应里根本没有 JSON 对象（通常是接口改版返回了 HTML）。
var errNotJSON = &providerParseError{"响应中没有 JSON 对象"}

type providerParseError struct{ msg string }

func (e *providerParseError) Error() string { return e.msg }

// normalizeSingleQuoted 把单引号伪 JSON 转成标准 JSON。
func normalizeSingleQuoted(raw string) string {
	var out strings.Builder
	out.Grow(len(raw) + 16)

	inString := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]

		if !inString {
			if c == '\'' {
				out.WriteByte('"')
				inString = true
				continue
			}
			out.WriteByte(c)
			continue
		}

		// 字符串内部：处理转义
		if c == '\\' {
			if i+1 < len(raw) {
				next := raw[i+1]
				if next == '\'' {
					// 已经是 \' 转义：JSON 里没有这个转义，改成 \u0027
					out.WriteString(`\u0027`)
					i++
					continue
				}
				out.WriteByte(c)
				out.WriteByte(next)
				i++
				continue
			}
			out.WriteString(`\\`)
			continue
		}

		if c == '\'' {
			if closesString(raw, i+1) {
				out.WriteByte('"')
				inString = false
				continue
			}
			out.WriteString(`\u0027`)
			continue
		}

		// 单引号字符串里的裸双引号（HTML 解码后可能出现）必须转义，
		// 否则会提前终止 JSON 字符串。
		if c == '"' {
			out.WriteString(`\"`)
			continue
		}

		out.WriteByte(c)
	}

	// 未闭合的字符串补上引号：让 json.Unmarshal 报出具体位置，
	// 而不是因为少一个引号就整段丢弃、用户只看到"没有结果"。
	if inString {
		out.WriteByte('"')
	}
	return out.String()
}

// closesString 判断 i 位置的引号是否是字符串结束符。
func closesString(raw string, i int) bool {
	for i < len(raw) {
		switch raw[i] {
		case ' ', '\t', '\n', '\r':
			i++
			continue
		case ',', ':', '}', ']':
			return true
		}
		return false
	}
	// 走到结尾：这是最后一个字符串，后面没有分隔符。
	return true
}
