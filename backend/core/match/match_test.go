package match

import (
	"strings"
	"testing"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// TestBuildPatchOverwrite 全量覆盖：源有值就写，源没值（零值）不写。
//
// 第二条断言是整条匹配链上最重要的保护：在线源经常只返回标题与艺人，
// 若把零值也当"要写入"，用户精心录的作曲、音轨号会在一次匹配里被清空。
func TestBuildPatchOverwrite(t *testing.T) {
	src := model.TagFields{Title: "夜曲", Artist: "周杰伦", Year: 2005}
	cur := model.TagFields{Title: "旧标题", Composer: "某人", TrackNumber: 3}

	p, changed := buildPatch(src, cur, model.StrategyOverwrite, nil)

	if p.Title == nil || *p.Title != "夜曲" {
		t.Fatalf("标题未写入，得到 %v", p.Title)
	}
	if p.Composer != nil {
		t.Error("源没有作曲，不应生成写入项")
	}
	if p.TrackNumber != nil {
		t.Error("源没有音轨号，不应生成写入项")
	}

	got := p.Apply(cur)
	if got.Composer != "某人" || got.TrackNumber != 3 {
		t.Errorf("原有字段被清空: composer=%q track=%d", got.Composer, got.TrackNumber)
	}
	if got.Year != 2005 {
		t.Errorf("年份未应用: %d", got.Year)
	}
	if len(changed) != 3 {
		t.Errorf("changed=%v，期望 3 项", changed)
	}
}

// TestBuildPatchFillEmpty 仅填补空字段：已有的一个都不能动。
func TestBuildPatchFillEmpty(t *testing.T) {
	src := model.TagFields{Title: "夜曲", Artist: "周杰伦", Album: "十一月的萧邦"}
	cur := model.TagFields{Title: "夜曲（自己改的）"}

	p, changed := buildPatch(src, cur, model.StrategyFillEmpty, nil)

	if p.Title != nil {
		t.Error("标题已有内容，fillEmpty 不应覆盖")
	}
	if p.Artist == nil || p.Album == nil {
		t.Error("空字段应当被填补")
	}
	if len(changed) != 2 {
		t.Errorf("changed=%v，期望 2 项", changed)
	}
}

// TestBuildPatchSelected 只写勾选字段。未勾选的即便为空也不填。
func TestBuildPatchSelected(t *testing.T) {
	src := model.TagFields{Title: "夜曲", Artist: "周杰伦", Album: "十一月的萧邦"}
	cur := model.TagFields{}

	selected := map[string]bool{"artist": true}
	p, changed := buildPatch(src, cur, model.StrategySelected, selected)

	if p.Artist == nil {
		t.Error("勾选的艺人未写入")
	}
	if p.Title != nil || p.Album != nil {
		t.Error("未勾选的字段被写入了")
	}
	if len(changed) != 1 || changed[0] != "artist" {
		t.Errorf("changed=%v，期望 [artist]", changed)
	}
}

// TestBuildPatchSelectedWithEmptyCurrent 勾选了但源没值时不生成写入项。
func TestBuildPatchSelectedWithEmptyCurrent(t *testing.T) {
	src := model.TagFields{}
	selected := map[string]bool{"title": true, "album": true}

	p, changed := buildPatch(src, model.TagFields{}, model.StrategySelected, selected)

	if len(changed) != 0 {
		t.Errorf("源全是零值却产生了改动: %v", changed)
	}
	if p.Title != nil || p.Album != nil {
		t.Error("源没有值却生成了补丁")
	}
}

// TestTitleFromName 文件名回落。只在有 " - " 分隔时拆艺人前缀。
func TestTitleFromName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"周杰伦 - 夜曲.mp3", "夜曲"},
		{"夜曲.flac", "夜曲"},
		{"B-Side.m4a", "B-Side"},
		{"a - b - c.wav", "b - c"},
		// 开头的 " - " 不算分隔（没有艺人），保留原样，只修掉首尾空白。
		{" - 只有标题.mp3", "- 只有标题"},
	}
	for _, c := range cases {
		if got := titleFromName(c.in); got != c.want {
			t.Errorf("titleFromName(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

// TestDecodeBase64 前端可能把整串 data URL 传回来。
func TestDecodeBase64(t *testing.T) {
	const raw = "AQID" // 0x01 0x02 0x03
	for _, in := range []string{
		raw,
		"data:image/jpeg;base64," + raw,
		"  " + raw + "\n",
	} {
		data, err := decodeBase64(in)
		if err != nil {
			t.Fatalf("decodeBase64(%q) 出错: %v", in, err)
		}
		if len(data) != 3 || data[0] != 1 {
			t.Errorf("decodeBase64(%q) = %v", in, data)
		}
	}

	if _, err := decodeBase64("这不是 base64"); err == nil {
		t.Error("非法输入应当报错")
	}
}

// TestPreviewOfKeepsRunes 摘要按字符截断，不能把汉字切成半个。
func TestPreviewOfKeepsRunes(t *testing.T) {
	long := strings.Repeat("歌", 300)
	got := previewOf(long)

	if len([]rune(got)) != 120 {
		t.Errorf("摘要长度 %d 个字符，期望 120", len([]rune(got)))
	}
	if !strings.HasPrefix(long, got) {
		t.Error("摘要不是原文前缀，可能切坏了多字节字符")
	}
}

// TestSortFailures 失败多的源排前面，次数相同按名称稳定排序。
func TestSortFailures(t *testing.T) {
	list := []model.ProviderFailure{
		{ProviderName: "B", Count: 1},
		{ProviderName: "A", Count: 3},
		{ProviderName: "C", Count: 1},
	}
	sortFailures(list)

	want := []string{"A", "B", "C"}
	for i, name := range want {
		if list[i].ProviderName != name {
			t.Fatalf("排序结果 %v，期望 %v", list, want)
		}
	}
}

// TestDurationOfRounds 秒转 Duration 不能因为浮点误差少 1 毫秒。
func TestDurationOfRounds(t *testing.T) {
	cases := []struct {
		sec  float64
		want time.Duration
	}{
		{0, 0},
		{-1, 0},
		{240, 240 * time.Second},
		{240.1234, 240*time.Second + 123*time.Millisecond},
	}
	for _, c := range cases {
		if got := durationOf(c.sec); got != c.want {
			t.Errorf("durationOf(%v) = %v，期望 %v", c.sec, got, c.want)
		}
	}
}
