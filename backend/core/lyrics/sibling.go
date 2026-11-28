// Package lyrics 负责 LRC 的解析、编码识别与清洗。
package lyrics

import (
	"path/filepath"
	"strings"
)

// SiblingBaseNames 返回同目录同名歌词可能使用的主干名，按优先级从高到低。
//
// stem 是歌曲文件名去掉扩展名后的部分，title 是标签里的标题（可能为空）。
// 覆盖的命名习惯：`歌名.lrc`、`歌名-歌词.lrc`、`歌名_歌词.lrc`、
// `歌名 - 歌词.lrc`，以及 `歌名 - 标签标题.lrc`。
func SiblingBaseNames(stem, title string) []string {
	wants := []string{stem, stem + "-歌词", stem + "_歌词", stem + " - 歌词"}
	title = strings.TrimSpace(title)
	// 标题与文件名主干相同时不必再加一条，否则候选里会出现重复项。
	if title != "" && !strings.EqualFold(title, stem) {
		wants = append(wants, stem+" - "+title)
	}
	return wants
}

// MatchSibling 在一批 .lrc 文件名里挑出与这首歌对应的那个。
//
// 先用主干名做精确匹配（忽略大小写），命中即返回；找不到再放宽为
// "以歌曲主干开头且带歌词/lyric 字样"，此时取遍历顺序里的第一个。
// 两轮都没有则返回空串与 false，由调用方决定提示文案。
func MatchSibling(names []string, stem, title string) (string, bool) {
	lrcs := make([]string, 0, len(names))
	for _, name := range names {
		if strings.EqualFold(filepath.Ext(name), ".lrc") {
			lrcs = append(lrcs, name)
		}
	}

	for _, want := range SiblingBaseNames(stem, title) {
		for _, name := range lrcs {
			base := strings.TrimSuffix(name, filepath.Ext(name))
			if strings.EqualFold(base, want) {
				return name, true
			}
		}
	}

	stemLower := strings.ToLower(stem)
	for _, name := range lrcs {
		base := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
		if !strings.HasPrefix(base, stemLower) {
			continue
		}
		if strings.Contains(base, "歌词") || strings.Contains(base, "lyric") {
			return name, true
		}
	}
	return "", false
}
