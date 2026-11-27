package provider

import "testing"

// 酷我的伪 JSON 里，撇号既可能是字符串分隔符，也可能是歌名的一部分。
// 这六个用例覆盖了实际会遇到的形态，改动归一化逻辑时必须全过。
func TestParseKuwoListHandlesApostrophes(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "普通单曲",
			raw:  `{'abslist':[{'SONGNAME':'夜曲','ARTIST':'周杰伦','ALBUM':'十一月的萧邦','MUSICRID':'MUSIC_1','DURATION':'226','web_albumpic_short':'abc.jpg'}]}`,
			want: "夜曲",
		},
		{
			name: "歌名含撇号 Guns N' Roses",
			raw:  `{'abslist':[{'SONGNAME':'Guns N' Roses','ARTIST':'Guns N' Roses','MUSICRID':'MUSIC_2'}]}`,
			want: "Guns N' Roses",
		},
		{
			name: "歌名含撇号 Don't",
			raw:  `{'abslist':[{'SONGNAME':'Don't Stop','ARTIST':'某个歌手','MUSICRID':'MUSIC_3'}]}`,
			want: "Don't Stop",
		},
		{
			name: "歌名以撇号开头 O'Reilly",
			raw:  `{'abslist':[{'SONGNAME':'O'Reilly','ARTIST':'X','MUSICRID':'MUSIC_4'}]}`,
			want: "O'Reilly",
		},
		{
			name: "字符串里的裸双引号",
			raw:  `{'abslist':[{'SONGNAME':'他说"你好"','ARTIST':'X','MUSICRID':'MUSIC_5'}]}`,
			want: `他说"你好"`,
		},
		{
			name: "含 HTML 实体的歌名",
			raw:  `{'abslist':[{'SONGNAME':'A&amp;B','ARTIST':'X','MUSICRID':'MUSIC_6'}]}`,
			want: "A&B",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			items, err := parseKuwoList(tc.raw)
			if err != nil {
				t.Fatalf("解析失败: %v", err)
			}
			if len(items) != 1 {
				t.Fatalf("应解析出 1 条: %d", len(items))
			}
			if items[0].SongName != tc.want {
				t.Fatalf("歌名 = %q, want %q", items[0].SongName, tc.want)
			}
			if items[0].MusicRID == "" {
				t.Fatal("MUSICRID 不应为空")
			}
		})
	}
}

func TestParseKuwoListRejectsHTML(t *testing.T) {
	if _, err := parseKuwoList("<html>blocked</html>"); err == nil {
		t.Fatal("非 JSON 响应应返回错误")
	}
}

func TestNormalizeSingleQuotedUnclosedString(t *testing.T) {
	// 未闭合时补引号，交给 json 报具体错误，而不是静默丢弃整段。
	got := normalizeSingleQuoted(`{'a':'b`)
	if got != `{"a":"b"` {
		t.Fatalf("归一化结果 = %q", got)
	}
}
