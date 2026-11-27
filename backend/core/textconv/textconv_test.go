package textconv

import (
	"strings"
	"testing"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// TestConvertDirections 覆盖四个方向的基本正确性。
func TestConvertDirections(t *testing.T) {
	cases := []struct {
		in        string
		direction string
		want      string
	}{
		{"后来", DirectionS2T, "後來"},
		{"後來", DirectionT2S, "后来"},
		{"里面", DirectionS2TW, "裡面"},
	}
	for _, c := range cases {
		got, err := Text(c.in, c.direction)
		if err != nil {
			t.Fatalf("Text(%q, %q) 出错: %v", c.in, c.direction, err)
		}
		if got != c.want {
			t.Errorf("Text(%q, %q) = %q，期望 %q", c.in, c.direction, got, c.want)
		}
	}
}

// TestKanaUntouched 日文假名必须原样保留，混排时只转中文段。
//
// 这是"给日文曲库做简繁转换"不会把歌名弄坏的前提：
// 一旦假名被词典改写，用户看到的是一串看不懂的字。
func TestKanaUntouched(t *testing.T) {
	cases := []string{
		"ひまわりの約束",
		"ノラガミ 夜ト",
		"アイドル 后来",
	}
	for _, in := range cases {
		got, err := Text(in, DirectionS2T)
		if err != nil {
			t.Fatalf("转换失败: %v", err)
		}
		// 假名部分逐字出现在结果里。
		for _, r := range in {
			if isKana(r) && !strings.ContainsRune(got, r) && r != ' ' {
				t.Errorf("%q 中的假名 %q 在结果 %q 里丢失或被改写", in, r, got)
			}
		}
	}

	// 混排时中文段仍要转换。
	got, err := Text("アイドル 后来", DirectionS2T)
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if !strings.Contains(got, "後來") {
		t.Errorf("中文段未转换: %q", got)
	}
}

// TestTextEmpty 空串与纯空白原样返回，不触发词典加载。
func TestTextEmpty(t *testing.T) {
	for _, in := range []string{"", "   "} {
		got, err := Text(in, DirectionS2T)
		if err != nil {
			t.Fatalf("空串转换失败: %v", err)
		}
		if got != in {
			t.Errorf("空串被改写: %q → %q", in, got)
		}
	}
}

// TestInvalidDirection 未知方向必须报错而不是静默返回原文。
func TestInvalidDirection(t *testing.T) {
	if _, err := Text("后来", "s2jp"); err == nil {
		t.Fatal("未知方向应当报错")
	}
	if Valid("s2jp") {
		t.Error("Valid 判断错误")
	}
}

// TestFieldsOnlyTouchesChanged 只返回真正变化的字段名。
func TestFieldsOnlyTouchesChanged(t *testing.T) {
	in := model.TagFields{
		Title:       "后来",
		Artist:      "刘若英",
		Album:       "后来",
		Year:        1999,
		TrackNumber: 3,
	}
	out, changed, err := Fields(in, DirectionS2T)
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}

	if out.Title != "後來" {
		t.Errorf("标题未转换: %q", out.Title)
	}
	if out.Year != 1999 || out.TrackNumber != 3 {
		t.Error("数字字段被改动了")
	}
	want := map[string]bool{"title": true, "artist": true, "album": true}
	if len(changed) != len(want) {
		t.Fatalf("changed=%v，期望 3 项", changed)
	}
	for _, f := range changed {
		if !want[f] {
			t.Errorf("多报了字段 %q", f)
		}
	}
}

// TestFieldsNoChange 已经是目标字形时不应产生改动。
func TestFieldsNoChange(t *testing.T) {
	in := model.TagFields{Title: "ABC", Artist: "123"}
	out, changed, err := Fields(in, DirectionS2T)
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if len(changed) != 0 {
		t.Errorf("纯 ASCII 不应产生改动: %v", changed)
	}
	if out != in {
		t.Errorf("字段被改写: %+v", out)
	}
}

// TestSplitByKana 切段结果要能拼回原文，这是"不丢字"的基本保证。
func TestSplitByKana(t *testing.T) {
	inputs := []string{"アイドル 后来", "后来", "ひまわり", "AB 後 イロ", ""}
	for _, in := range inputs {
		var sb strings.Builder
		for _, seg := range splitByKana(in) {
			sb.WriteString(seg.text)
		}
		if sb.String() != in {
			t.Errorf("切段后拼不回原文: %q → %q", in, sb.String())
		}
	}
}
