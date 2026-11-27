package provider

import (
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// Normalize 把标题/艺术家归一化后再比较。
//
// 不做归一化的话，"夜曲 (Live)"、"夜曲【现场版】"、"夜曲 - Live"
// 会被当成三首不同的歌，候选列表里全是同一首歌的不同写法。
func Normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	// 全角转半角：中文曲库里大量存在全角括号与全角字母。
	s = string(foldWidth([]rune(s)))
	s = stripBrackets(s)
	s = cutFeaturing(s)
	s = stripNoise(s)
	// 折叠空白
	return strings.Join(strings.Fields(s), " ")
}

func foldWidth(in []rune) []rune {
	out := make([]rune, 0, len(in))
	for _, r := range in {
		if r >= 0xFF01 && r <= 0xFF5E {
			out = append(out, r-0xFEE0)
			continue
		}
		if r == 0x3000 {
			out = append(out, ' ')
			continue
		}
		out = append(out, r)
	}
	return out
}

// stripBrackets 去掉括号及其内容。括号里通常是版本信息，
// 不承载"这首歌是哪首"的语义。中英文括号都要处理：
// 中文曲库里 【现场版】 与 (Live) 一样常见。
func stripBrackets(s string) string {
	open := map[rune]rune{
		'(': ')', '[': ']', '{': '}',
		0x3010: 0x3011, // 【】
		0x300C: 0x300D, // 「」
		0x3008: 0x3009, // 〈〉
		0xFF08: 0xFF09, // （）
	}
	closeAll := map[rune]bool{}
	for _, c := range open {
		closeAll[c] = true
	}

	var b strings.Builder
	depth := 0
	for _, r := range s {
		if _, ok := open[r]; ok {
			depth++
			continue
		}
		if depth > 0 {
			if closeAll[r] {
				depth--
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// cutFeaturing 从 "feat." 起截断。
//
// 与合作歌手的名字一起比较会让"原唱版"和"feat. 版"变成两首歌，
// 而它们在标签意义上其实是同一首，所以直接截断而不是删词。
func cutFeaturing(s string) string {
	for _, marker := range []string{" feat", " ft", " featuring", " with "} {
		if i := strings.Index(s, marker); i > 0 {
			s = s[:i]
		}
	}
	return s
}

// noiseWords 是版本与修饰词，比较时忽略。
var noiseWords = []string{
	"feat.", "feat", "ft.", "ft", "featuring",
	"remaster", "remastered", "remasterd", "live", "demo",
	"explicit", "clean", "radio edit", "version", "edit",
	"现场版", "伴奏", "纯音乐", "重制版", "正式版", "完整版",
}

func stripNoise(s string) string {
	for _, w := range noiseWords {
		s = strings.ReplaceAll(s, w, " ")
	}
	return s
}

// Similarity 返回 0..1 的相似度。
//
// 用"编辑距离比 + 包含关系"两级判断：先处理完全相等与包含
// （"夜曲" 与 "夜曲 - 周杰伦" 属于包含），再退回编辑距离。
func Similarity(a, b string) float64 {
	a, b = Normalize(a), Normalize(b)
	if a == "" || b == "" {
		return 0
	}
	if a == b {
		return 1
	}
	if strings.Contains(a, b) || strings.Contains(b, a) {
		return 0.85
	}
	short, long := a, b
	if len([]rune(short)) > len([]rune(long)) {
		short, long = long, short
	}
	// 长度差距过大时不必算编辑距离：3 个字的差异在 40 个字的标题里
	// 只是局部噪声，在 4 个字的标题里就是另一首歌。
	if float64(len([]rune(short)))/float64(len([]rune(long))) < 0.5 {
		return 0
	}
	dist := levenshtein([]rune(a), []rune(b))
	maxLen := len([]rune(a))
	if n := len([]rune(b)); n > maxLen {
		maxLen = n
	}
	if maxLen == 0 {
		return 0
	}
	return 1 - float64(dist)/float64(maxLen)
}

func levenshtein(a, b []rune) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min3(cur[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func min3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}

// Score 计算候选与查询的匹配度，用于排序。
//
// 权重：标题 0.5、艺术家 0.3、时长 0.2。
// 查询里没有艺术家时把权重让给标题与时长，避免"空字段照样满分"。
func Score(q Query, c model.MatchCandidate) float64 {
	titleSim := Similarity(q.Title, c.Title)

	artistWeight, titleWeight, durationWeight := 0.3, 0.5, 0.2
	artistSim := 0.0
	if strings.TrimSpace(q.Artist) == "" {
		artistWeight, titleWeight, durationWeight = 0.0, 0.75, 0.25
	} else {
		artistSim = Similarity(q.Artist, c.Artist)
	}

	durationSim := 0.6 // 任一方时长未知时给中性分，不奖励也不惩罚
	if q.Duration > 0 && c.DurationSec > 0 {
		diff := q.Duration.Seconds() - c.DurationSec
		if diff < 0 {
			diff = -diff
		}
		switch {
		case diff <= 2:
			durationSim = 1
		case diff >= 10:
			durationSim = 0
		default:
			durationSim = 1 - (diff-2)/8
		}
	}

	return titleWeight*titleSim + artistWeight*artistSim + durationWeight*durationSim
}

// Merge 合并多源候选：同一首歌只保留一条，来源记在 Provenance 里。
//
// 注意能力标记不做并集：HasCover 描述的是"代表项所在的源能不能给封面"。
// 若把别的源的能力并进来，应用时会出现"显示有封面但取不到"的假象。
func Merge(in []model.MatchCandidate) []model.MatchCandidate {
	if len(in) == 0 {
		return nil
	}

	sorted := make([]model.MatchCandidate, len(in))
	copy(sorted, in)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Score != sorted[j].Score {
			return sorted[i].Score > sorted[j].Score
		}
		if sorted[i].HasCover != sorted[j].HasCover {
			return sorted[i].HasCover
		}
		return sorted[i].ProviderID < sorted[j].ProviderID
	})

	used := make([]bool, len(sorted))
	out := make([]model.MatchCandidate, 0, len(sorted))
	for i := range sorted {
		if used[i] {
			continue
		}
		rep := sorted[i]
		used[i] = true
		rep.Provenance = appendUnique(rep.Provenance, rep.ProviderName)

		for j := i + 1; j < len(sorted); j++ {
			if used[j] {
				continue
			}
			if !sameTrack(sorted[i], sorted[j]) {
				continue
			}
			used[j] = true
			rep.Provenance = appendUnique(rep.Provenance, sorted[j].ProviderName)
		}
		out = append(out, rep)
	}
	return out
}

// sameTrack 判断两条候选是否同一首歌。
// 标题与艺术家归一化后相同，且时长差不超过 5 秒。
// 时长未知时按"同一首"处理：宁可少一条重复项，也不要把同一首歌拆成两条。
func sameTrack(a, b model.MatchCandidate) bool {
	if Normalize(a.Title) != Normalize(b.Title) {
		return false
	}
	if Normalize(a.Artist) != Normalize(b.Artist) {
		return false
	}
	if a.DurationSec > 0 && b.DurationSec > 0 {
		diff := a.DurationSec - b.DurationSec
		if diff < 0 {
			diff = -diff
		}
		if diff > 5 {
			return false
		}
	}
	return true
}

func appendUnique(list []string, v string) []string {
	if v == "" {
		return list
	}
	for _, item := range list {
		if item == v {
			return list
		}
	}
	return append(list, v)
}

// FormatDuration 把秒数转成便于展示的时长文本。
func FormatDuration(sec float64) time.Duration {
	return time.Duration(sec * float64(time.Second))
}

// IsCJK 判断文本是否以中日韩字符为主。
// 源适配器用它决定要不要带上专辑名做联合查询：日文源对拉丁专辑名
// 往往直接返回空结果。
func IsCJK(s string) bool {
	total, cjk := 0, 0
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			continue
		}
		total++
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) {
			cjk++
		}
	}
	return total > 0 && cjk*2 > total
}
