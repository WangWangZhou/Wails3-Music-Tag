package lyrics

import "testing"

// TestSiblingBaseNames 候选名按优先级排列，且不和主干重复。
func TestSiblingBaseNames(t *testing.T) {
	got := SiblingBaseNames("青花瓷-周杰伦", "青花瓷")
	want := []string{"青花瓷-周杰伦", "青花瓷-周杰伦-歌词", "青花瓷-周杰伦_歌词", "青花瓷-周杰伦 - 歌词", "青花瓷-周杰伦 - 青花瓷"}
	if len(got) != len(want) {
		t.Fatalf("候选数量不符: got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 项不符: got %q want %q", i, got[i], want[i])
		}
	}

	// 标题与主干相同（常见于已经规整过的文件名）时不该多出一条重复候选。
	if got := SiblingBaseNames("青花瓷", "青花瓷"); len(got) != 4 {
		t.Fatalf("标题等于主干时不应追加候选: %v", got)
	}
	// 标题为空同理。
	if got := SiblingBaseNames("青花瓷", "  "); len(got) != 4 {
		t.Fatalf("空标题不应追加候选: %v", got)
	}
}

// TestMatchSibling 精确匹配优先于模糊匹配，非 .lrc 一律忽略。
func TestMatchSibling(t *testing.T) {
	cases := []struct {
		name  string
		names []string
		stem  string
		title string
		want  string
		ok    bool
	}{
		{
			name:  "完全同名",
			names: []string{"青花瓷-周杰伦.lrc"},
			stem:  "青花瓷-周杰伦",
			want:  "青花瓷-周杰伦.lrc",
			ok:    true,
		},
		{
			name:  "加歌词后缀",
			names: []string{"青花瓷-周杰伦-歌词.lrc"},
			stem:  "青花瓷-周杰伦",
			want:  "青花瓷-周杰伦-歌词.lrc",
			ok:    true,
		},
		{
			name:  "精确优先于带歌词后缀",
			names: []string{"青花瓷-周杰伦-歌词.lrc", "青花瓷-周杰伦.lrc"},
			stem:  "青花瓷-周杰伦",
			want:  "青花瓷-周杰伦.lrc",
			ok:    true,
		},
		{
			name:  "带标题的命名",
			names: []string{"青花瓷-周杰伦 - 青花瓷.lrc"},
			stem:  "青花瓷-周杰伦",
			title: "青花瓷",
			want:  "青花瓷-周杰伦 - 青花瓷.lrc",
			ok:    true,
		},
		{
			name:  "大小写与扩展名不敏感",
			names: []string{"QingHuaCi.LRC"},
			stem:  "qinghuaci",
			want:  "QingHuaCi.LRC",
			ok:    true,
		},
		{
			name:  "模糊匹配兜底",
			names: []string{"青花瓷-周杰伦(歌词).lrc"},
			stem:  "青花瓷-周杰伦",
			want:  "青花瓷-周杰伦(歌词).lrc",
			ok:    true,
		},
		{
			name:  "忽略其它扩展名",
			names: []string{"青花瓷-周杰伦.txt"},
			stem:  "青花瓷-周杰伦",
			ok:    false,
		},
		{
			name:  "无关的歌词文件不匹配",
			names: []string{"另一首歌-歌词.lrc"},
			stem:  "青花瓷-周杰伦",
			ok:    false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := MatchSibling(tc.names, tc.stem, tc.title)
			if ok != tc.ok {
				t.Fatalf("命中结果不符: got %v want %v", ok, tc.ok)
			}
			if got != tc.want {
				t.Fatalf("文件名不符: got %q want %q", got, tc.want)
			}
		})
	}
}
