package rename

import (
	"strings"
	"testing"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

func sample() model.TagFields {
	return model.TagFields{
		Title: "夜曲", Artist: "周杰伦", Album: "十一月的萧邦",
		AlbumArtist: "周杰伦", Composer: "周杰伦", Genre: "流行",
		Year: 2005, TrackNumber: 3, DiscNumber: 1,
	}
}

func TestRender(t *testing.T) {
	f := sample()
	cases := []struct {
		name     string
		template string
		want     string
	}{
		{"基本", "{artist} - {title}", "周杰伦 - 夜曲"},
		{"音轨补零", "{track}. {title}", "03. 夜曲"},
		{"专辑", "{album}/{title}", "十一月的萧邦/夜曲"},
		{"大小写不敏感", "{Artist}-{Title}", "周杰伦-夜曲"},
		{"空模板回落默认", "", "周杰伦 - 夜曲"},
		{"未闭合花括号按字面量", "{artist} {", "周杰伦 {"},
		{"未知占位符原样保留", "{artist}-{unknown}", "周杰伦-{unknown}"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Render(c.template, f); got != c.want {
				t.Fatalf("Render(%q) = %q, want %q", c.template, got, c.want)
			}
		})
	}
}

// 空字段留下的 " - " 必须被清掉，否则会生成 "- 夜曲" 或 "周杰伦 - " 这类名字。
func TestRenderDropsEmptySeparators(t *testing.T) {
	f := model.TagFields{Title: "夜曲"}
	if got := Render("{artist} - {title}", f); got != "夜曲" {
		t.Fatalf("got %q, want 夜曲", got)
	}
	if got := Render("{artist} - {album} - {title}", f); got != "夜曲" {
		t.Fatalf("got %q, want 夜曲", got)
	}
}

func TestSanitize(t *testing.T) {
	cases := []struct{ in, want string }{
		{`a/b:c*d?e"f<g>h|i`, "a_b_c_d_e_f_g_h_i"},
		{"结尾点...", "结尾点"},
		{"结尾空格   ", "结尾空格"},
		{"CON", "_CON"},
		{"con.mp3", "_con.mp3"},
		{"COM1", "_COM1"},
		{"", "未命名"},
		{"  ", "未命名"},
		{"正常名字", "正常名字"},
	}
	for _, c := range cases {
		if got := Sanitize(c.in); got != c.want {
			t.Fatalf("Sanitize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTruncateKeepsRunes(t *testing.T) {
	long := strings.Repeat("夜", 300)
	got := Truncate(long, 200)
	if len([]rune(got)) != 200 {
		t.Fatalf("len = %d, want 200", len([]rune(got)))
	}
	short := "夜曲"
	if Truncate(short, 200) != short {
		t.Fatal("短名字不应被改动")
	}
}

func TestUnique(t *testing.T) {
	taken := map[string]bool{}
	exists := func(p string) bool { return strings.HasSuffix(p, "existing.mp3") }

	name, deduped := Unique("/dir", "existing", ".mp3", taken, exists)
	if name != "existing (2).mp3" || !deduped {
		t.Fatalf("got %q deduped=%v", name, deduped)
	}

	// 本批次内重名也要继续加序号。
	name2, _ := Unique("/dir", "existing", ".mp3", taken, exists)
	if name2 != "existing (3).mp3" {
		t.Fatalf("got %q", name2)
	}

	name3, _ := Unique("/dir", "fresh", ".mp3", taken, exists)
	if name3 != "fresh.mp3" {
		t.Fatalf("got %q", name3)
	}
}

// 模板反解的往返验证：渲染出来的名字必须能被同一模板解析回去。
func TestTemplateRoundTrip(t *testing.T) {
	templates := []string{
		"{artist} - {title}",
		"{track}. {title}",
		"{album}/{artist} - {title}",
		"[{year}] {artist} - {title}",
	}
	f := sample()
	for _, tpl := range templates {
		t.Run(tpl, func(t *testing.T) {
			name := Render(tpl, f)
			// 模板里的 "/" 在真实文件名中会被 Sanitize 成 "_"，这里只验证字段能还原。
			got, missing, err := ParseByTemplate(name, tpl)
			if err != nil {
				t.Fatalf("解析 %q 失败: %v", name, err)
			}
			if len(missing) != 0 {
				t.Fatalf("字段缺失: %v", missing)
			}
			// 只校验模板里真正出现的字段，模板不含 artist 时该字段本就为空。
			if got.Title != f.Title {
				t.Fatalf("标题未还原: %+v", got)
			}
			if strings.Contains(tpl, "{artist}") && got.Artist != f.Artist {
				t.Fatalf("艺术家未还原: %+v", got)
			}
			if strings.Contains(tpl, "{track}") && got.TrackNumber != f.TrackNumber {
				t.Fatalf("音轨号未还原: %+v", got)
			}
			if strings.Contains(tpl, "{year}") && got.Year != f.Year {
				t.Fatalf("年份未还原: %+v", got)
			}
		})
	}
}

// 非贪婪与贪婪的组合：艺术家含 " - " 时不能把标题吞掉。
func TestParseByTemplateGreedyLast(t *testing.T) {
	f, _, err := ParseByTemplate("AC-DC -  Thunderstruck", "{artist} - {title}")
	if err != nil {
		t.Fatal(err)
	}
	if f.Artist != "AC-DC" || f.Title != "Thunderstruck" {
		t.Fatalf("got artist=%q title=%q", f.Artist, f.Title)
	}
}

func TestParseByRegexNamedGroups(t *testing.T) {
	f, _, err := ParseByRegex("01 - 周杰伦 - 夜曲", `^(?P<track>\d+) - (?P<artist>.+?) - (?P<title>.+)$`, map[string]string{
		"track": "track", "artist": "artist", "title": "title",
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.TrackNumber != 1 || f.Artist != "周杰伦" || f.Title != "夜曲" {
		t.Fatalf("got %+v", f)
	}
}

func TestParseByRegexPositional(t *testing.T) {
	f, _, err := ParseByRegex("周杰伦 - 夜曲", `^(.+?) - (.+)$`, map[string]string{"1": "artist", "2": "title"})
	if err != nil {
		t.Fatal(err)
	}
	if f.Artist != "周杰伦" || f.Title != "夜曲" {
		t.Fatalf("got %+v", f)
	}
}

func TestParseRejectsBadNumber(t *testing.T) {
	_, _, err := ParseByRegex("abc - 夜曲", `^(?P<track>\w+) - (?P<title>.+)$`, map[string]string{"track": "track", "title": "title"})
	if err == nil {
		t.Fatal("音轨号不是数字时应当报错，而不是写入 0")
	}
}

// 补丁不能包含空值，否则一次失败的解析会清空整批标签。
func TestPatchOfSkipsEmpty(t *testing.T) {
	p := PatchOf(model.TagFields{Title: "夜曲"})
	if p.Title == nil || *p.Title != "夜曲" {
		t.Fatal("标题应当进入补丁")
	}
	if p.Artist != nil || p.Album != nil || p.Year != nil {
		t.Fatal("空字段不应进入补丁")
	}
}

func TestCheck(t *testing.T) {
	ok := Check("{artist} - {title}")
	if !ok.OK || len(ok.Unknown) != 0 {
		t.Fatalf("合法模板被判为非法: %+v", ok)
	}
	bad := Check("{artist} - {nope}")
	if bad.OK || len(bad.Unknown) != 1 || bad.Unknown[0] != "nope" {
		t.Fatalf("未识别占位符: %+v", bad)
	}
	if !strings.Contains(bad.Sample, "周杰伦") {
		t.Fatalf("样例应使用真实数据渲染: %q", bad.Sample)
	}
}

func TestStemAndExt(t *testing.T) {
	cases := []struct{ name, stem, ext string }{
		{"a.mp3", "a", ".mp3"},
		{"a.b.flac", "a.b", ".flac"},
		{"noext", "noext", ""},
	}
	for _, c := range cases {
		stem, ext := StemAndExt(c.name)
		if stem != c.stem || ext != c.ext {
			t.Fatalf("StemAndExt(%q) = %q,%q", c.name, stem, ext)
		}
	}
}
