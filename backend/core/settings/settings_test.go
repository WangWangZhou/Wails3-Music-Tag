package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

func tempManager(t *testing.T) (*Manager, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.jsonc")
	m, err := Open(path, nil)
	if err != nil {
		t.Fatalf("打开设置失败: %v", err)
	}
	return m, path
}

// 模板与 Defaults 必须等价：两处各写一遍默认值是必要的（一处带注释供人读，
// 一处供程序用），但一旦漂移就会导致"首次启动的值"和"重置后的值"不一样。
func TestDefaultTemplateMatchesDefaults(t *testing.T) {
	want := Defaults()
	raw := defaultFile(want)

	got, err := decode(raw)
	if err != nil {
		t.Fatalf("模板解析失败: %v", err)
	}
	got = Normalize(got)

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("模板与默认值不一致:\n got=%+v\nwant=%+v", got, want)
	}
}

func TestOpenWritesTemplateThenReads(t *testing.T) {
	m, path := tempManager(t)

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("首次打开应写出配置文件: %v", err)
	}
	if !strings.Contains(string(raw), "// Melotag 设置文件") {
		t.Fatal("默认文件应带注释")
	}

	got := m.Get()
	if got.Providers.TimeoutSeconds != 8 || len(got.Providers.Order) != len(ProviderIDs) {
		t.Fatalf("读取结果异常: %+v", got.Providers)
	}
	if !got.Providers.Enabled["netease"] || !got.Providers.Enabled["qq"] {
		t.Fatal("QQ 与网易应默认开启")
	}
	if got.Providers.Enabled["kugou"] || got.Providers.Enabled["kuwo"] {
		t.Fatal("酷狗与酷我应默认关闭")
	}
}

// 用户手写的注释在程序保存后必须还在，否则 JSONC 就只剩下"多写了逗号"。
func TestUpdateKeepsComments(t *testing.T) {
	m, path := tempManager(t)

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "  // 界面", "  // 这是我自己加的注释\n  // 界面", 1)
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	next, err := m.Update(map[string]any{
		"ui": map[string]any{"theme": "dark", "locale": "ja-JP"},
	})
	if err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if next.UI.Theme != "dark" || next.UI.Locale != "ja-JP" {
		t.Fatalf("返回值不是生效后的设置: %+v", next.UI)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(after)
	if !strings.Contains(text, "这是我自己加的注释") {
		t.Fatalf("用户注释丢失:\n%s", text)
	}
	if !strings.Contains(text, `"theme": "dark"`) {
		t.Fatalf("值未写入:\n%s", text)
	}
	// 其它分组的注释也要在。
	if !strings.Contains(text, "// 在线源：order 即优先级") {
		t.Fatal("未修改分组的注释丢失")
	}
}

func TestUpdateRejectsInvalidAndKeepsFile(t *testing.T) {
	m, path := tempManager(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := m.Update(map[string]any{"ui": map[string]any{"locale": "fr-FR"}}); err == nil {
		t.Fatal("不支持的语言应被拒绝")
	}
	if _, err := m.Update(map[string]any{"providers": map[string]any{"timeoutSeconds": 999}}); err == nil {
		t.Fatal("越界的超时时间应被拒绝")
	}
	if _, err := m.Update(map[string]any{"write": map[string]any{"id3Version": "1.0"}}); err == nil {
		t.Fatal("不支持的 ID3 版本应被拒绝")
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("校验失败不应改动文件")
	}
	if m.Get().UI.Locale != "" {
		t.Fatal("校验失败不应改动内存值")
	}
}

func TestUpdateAppendsMissingMember(t *testing.T) {
	m, path := tempManager(t)

	// 模拟旧版配置文件：删掉 providers.lastfmApiKey 这一项。
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "    \"lastfmApiKey\": \"\"", "    \"unused\": 1", 1)
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := m.Update(map[string]any{
		"providers": map[string]any{"lastfmApiKey": "abc123"},
	}); err != nil {
		t.Fatalf("更新失败: %v", err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(after)
	if !strings.Contains(text, `"lastfmApiKey": "abc123"`) {
		t.Fatalf("缺失字段未被追加:\n%s", text)
	}
	// 追加时要独占一行，不能和上一个成员粘在一起。
	if strings.Contains(text, `},"lastfmApiKey"`) || strings.Contains(text, `1"lastfmApiKey"`) {
		t.Fatalf("新增成员缺少换行:\n%s", text)
	}
}

func TestResetGroup(t *testing.T) {
	m, _ := tempManager(t)
	if _, err := m.Update(map[string]any{"ui": map[string]any{"theme": "dark"}, "write": map[string]any{"keepMtime": false}}); err != nil {
		t.Fatal(err)
	}

	next, err := m.Reset("ui")
	if err != nil {
		t.Fatalf("重置分组失败: %v", err)
	}
	if next.UI.Theme != "system" {
		t.Fatalf("ui 未被重置: %+v", next.UI)
	}
	if next.Write.KeepMtime {
		t.Fatal("重置 ui 不应影响 write")
	}

	if _, err := m.Reset("nope"); err == nil {
		t.Fatal("未知分组应报错")
	}
}

func TestBrokenFileFallsBackToDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.jsonc")
	if err := os.WriteFile(path, []byte("{ \"ui\": {"), 0o644); err != nil {
		t.Fatal(err)
	}

	m, err := Open(path, nil)
	if err != nil {
		t.Fatalf("损坏文件不应阻断启动: %v", err)
	}
	if m.Get().Providers.TimeoutSeconds != Defaults().Providers.TimeoutSeconds {
		t.Fatal("损坏后应回退默认值")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var backup string
	for _, e := range entries {
		if strings.Contains(e.Name(), ".bad-") {
			backup = e.Name()
		}
	}
	if backup == "" {
		t.Fatal("损坏文件应改名留档，而不是直接删除")
	}
}

func TestUnknownProviderInOrderIsDropped(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.jsonc")
	raw := `{ "providers": { "order": ["bogus", "netease"], "enabled": { "netease": true } } }`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	m, err := Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	order := m.Get().Providers.Order
	if order[0] == "bogus" {
		t.Fatalf("未知源应被剔除: %v", order)
	}
	if len(order) != len(ProviderIDs) {
		t.Fatalf("应补齐全部已知源: %v", order)
	}
	if !m.Get().Providers.Enabled["netease"] {
		t.Fatal("配置中显式开启的源应保留")
	}
}

func TestNormalizeClampsZeroValues(t *testing.T) {
	s := Normalize(model.Settings{})
	d := Defaults()
	if s.Providers.TimeoutSeconds != d.Providers.TimeoutSeconds || s.Cover.Resize.MaxBytes != d.Cover.Resize.MaxBytes {
		t.Fatalf("零值未被收敛: %+v", s)
	}
	if s.History.LimitBytes != d.History.LimitBytes {
		t.Fatalf("历史容量零值未被收敛: %d", s.History.LimitBytes)
	}
}

// 新默认只启用 QQ 与网易两个国内 Web 接口。
func TestDefaultEnabledProviders(t *testing.T) {
	got := Defaults().Providers.Enabled
	if !got["qq"] || !got["netease"] {
		t.Fatalf("QQ 与网易应默认启用: %+v", got)
	}
	for _, id := range []string{"musicbrainz", "coverart", "itunes", "lrclib", "lastfm", "kugou", "kuwo"} {
		if got[id] {
			t.Fatalf("%s 不应默认启用", id)
		}
	}
}

// v1/v2 里"用户没改过"的配置要迁移到新默认（QQ + 网易）。
func TestMigrateUntouchedProviders(t *testing.T) {
	for _, version := range []int{1, 2} {
		s := Defaults()
		s.Version = version
		s.Providers.Enabled = map[string]bool{
			"musicbrainz": true, "coverart": true, "itunes": false, "lrclib": false,
			"lastfm": false, "netease": false, "qq": false, "kugou": false, "kuwo": false,
		}
		got := Normalize(s)
		if !got.Providers.Enabled["qq"] || !got.Providers.Enabled["netease"] {
			t.Fatalf("v%d 迁移后应启用 QQ 与网易", version)
		}
		if got.Providers.Enabled["musicbrainz"] || got.Providers.Enabled["coverart"] {
			t.Fatalf("v%d 迁移后旧默认源应关闭", version)
		}
		if got.Version != CurrentVersion {
			t.Fatalf("版本未更新: %d", got.Version)
		}
	}
}

// 老版本配置（哪怕启用集合是稀疏的）必须迁移到新默认并落盘，
// 否则用户看到的仍然是旧的勾选状态。
func TestOpenMigratesAndPersistsProviderDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.jsonc")
	raw := `{
  "version": 1,
  "providers": {
    "enabled": {"coverart": true, "kugou": true, "qq": true},
    "order": ["musicbrainz", "coverart", "itunes", "lrclib", "lastfm", "netease", "qq", "kugou", "kuwo"]
  }
}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	m, err := Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := m.Get()
	if !got.Providers.Enabled["qq"] || !got.Providers.Enabled["netease"] {
		t.Fatalf("迁移后 QQ 与网易应启用: %+v", got.Providers.Enabled)
	}
	if got.Providers.Enabled["coverart"] || got.Providers.Enabled["kugou"] {
		t.Fatalf("迁移后旧启用项应关闭: %+v", got.Providers.Enabled)
	}

	// 版本号和完整启用集合都要写回文件，否则下次启动会重复迁移。
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	onDisk, err := decode(saved)
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.Version != CurrentVersion {
		t.Fatalf("磁盘版本号未更新: %d", onDisk.Version)
	}
	if len(onDisk.Providers.Enabled) != len(ProviderIDs) {
		t.Fatalf("磁盘启用集合不完整: %+v", onDisk.Providers.Enabled)
	}
	if onDisk.Providers.Enabled["kugou"] {
		t.Fatal("磁盘上仍保留旧的启用项")
	}

	// 迁移落盘后，用户再改的开关属于 v3 配置，不能被下一次启动覆盖。
	if _, err := m.Update(map[string]any{
		"providers": map[string]any{"enabled": map[string]bool{"qq": true, "kugou": true}},
	}); err != nil {
		t.Fatal(err)
	}
	m2, err := Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !m2.Get().Providers.Enabled["kugou"] {
		t.Fatal("迁移后用户再次勾选的源未被保留")
	}
}

// 匹配策略默认只勾「封面」与「歌词」：批量应用不会顺手盖掉十几个文本字段。
func TestDefaultMatchFieldsOnlyMedia(t *testing.T) {
	fields := DefaultMatchFields()
	if !fields["cover"].Enabled || !fields["lyrics"].Enabled {
		t.Fatal("封面与歌词应默认启用")
	}
	for _, k := range []string{
		"title", "artist", "album", "albumArtist", "composer", "lyricist",
		"genre", "year", "trackNumber", "trackTotal", "discNumber", "discTotal", "comment",
	} {
		rule, ok := fields[k]
		if !ok {
			t.Fatalf("%s 未出现在默认策略里", k)
		}
		if rule.Enabled {
			t.Fatalf("%s 不应默认启用", k)
		}
	}
}

// v3 写出的配置里 15 个字段全是勾选，升到 v4 必须收敛为只留媒体字段，
// 同时保留用户自己调过的「跳过伴奏」开关，并且落盘后不再重复迁移。
func TestMigrateMatchFieldsFromV3(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.jsonc")
	raw := `{
  "version": 3,
  "match": {
    "fields": {
      "cover": {"enabled": true, "overwrite": true},
      "lyrics": {"enabled": true, "overwrite": true},
      "title": {"enabled": true, "overwrite": true},
      "artist": {"enabled": true, "overwrite": true}
    },
    "skipInstrumental": false
  }
}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	m, err := Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := m.Get()
	if !got.Match.Fields["cover"].Enabled || !got.Match.Fields["lyrics"].Enabled {
		t.Fatalf("迁移后封面与歌词仍应启用: %+v", got.Match.Fields)
	}
	if got.Match.Fields["title"].Enabled || got.Match.Fields["artist"].Enabled {
		t.Fatalf("迁移后文本字段不应再默认勾选: %+v", got.Match.Fields)
	}
	// 用户主动关掉的开关不能被迁移翻回默认的 true。
	if got.Match.SkipInstrumental {
		t.Fatal("迁移不应覆盖用户的跳过伴奏设置")
	}

	// 迁移结果要落盘，否则下次启动读到旧的 v3 配置又会重置一次。
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	onDisk, err := decode(saved)
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.Version != CurrentVersion {
		t.Fatalf("磁盘版本号未更新: %d", onDisk.Version)
	}
	if onDisk.Match.Fields["title"].Enabled {
		t.Fatal("磁盘上仍是旧的匹配策略")
	}

	// 用户在 v4 上重新勾选后，再启动必须保持。
	if _, err := m.Update(map[string]any{
		"match": map[string]any{
			"fields": map[string]any{"title": map[string]any{"enabled": true, "overwrite": true}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	m2, err := Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !m2.Get().Match.Fields["title"].Enabled {
		t.Fatal("用户重新勾选的字段未被保留")
	}
}

// 版本号已是最新、但文件里没有 match 段时也要补写：
// 内存里有默认值兜底，不落盘用户就看不出当前策略是什么。
func TestOpenBackfillsMissingMatchSection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.jsonc")
	raw := `{
  "version": 4,
  "lyrics": { "defaultEncoding": "utf-8" }
}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path, nil); err != nil {
		t.Fatal(err)
	}

	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	onDisk, err := decode(saved)
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.Match.Fields == nil {
		t.Fatal("match 段未补写到配置文件")
	}
	if !onDisk.Match.Fields["cover"].Enabled || onDisk.Match.Fields["title"].Enabled {
		t.Fatalf("补写的匹配策略不是默认值: %+v", onDisk.Match.Fields)
	}
}

// 编辑卡片停靠侧：默认右侧，非法值收敛到默认，合法值原样保留。
func TestEditorSideNormalize(t *testing.T) {
	if got := Defaults().UI.EditorSide; got != "right" {
		t.Fatalf("默认停靠侧应为 right: %q", got)
	}

	s := Defaults()
	s.UI.EditorSide = "top"
	if got := Normalize(s).UI.EditorSide; got != "right" {
		t.Fatalf("非法值应回落 right: %q", got)
	}

	s = Defaults()
	s.UI.EditorSide = "left"
	if got := Normalize(s).UI.EditorSide; got != "left" {
		t.Fatalf("left 应原样保留: %q", got)
	}

	m, _ := tempManager(t)
	if _, err := m.Update(map[string]any{"ui": map[string]any{"editorSide": "top"}}); err == nil {
		t.Fatal("非法停靠侧应被拒绝")
	}
	next, err := m.Update(map[string]any{"ui": map[string]any{"editorSide": "left"}})
	if err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if next.UI.EditorSide != "left" {
		t.Fatalf("停靠侧未生效: %q", next.UI.EditorSide)
	}
}

func TestSearchLimitAndCapabilities(t *testing.T) {
	m, _ := tempManager(t)
	if _, err := m.Update(map[string]any{"providers": map[string]any{"searchLimit": 999}}); err == nil {
		t.Fatal("搜索上限越界应被拒绝")
	}
	next, err := m.Update(map[string]any{
		"providers": map[string]any{
			"searchLimit": 25,
			"capabilities": map[string]any{
				"musicbrainz": map[string]any{"tags": false},
			},
		},
	})
	if err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if next.Providers.SearchLimit != 25 {
		t.Fatalf("搜索上限未生效: %d", next.Providers.SearchLimit)
	}
	if next.Providers.Capabilities["musicbrainz"]["tags"] {
		t.Fatal("能力开关未生效")
	}
	// 未提到的能力要补默认，不能因为少写一个键就把整个源的能力清空。
	if !next.Providers.Capabilities["musicbrainz"]["cover"] {
		t.Fatal("缺失的能力应补默认值")
	}
}

func TestColumnLayoutNormalize(t *testing.T) {
	s := model.Settings{}
	s.UI.ColumnOrder = []string{"title", "bogus", "title"}
	s.UI.VisibleColumns = []string{"bogus"}
	got := Normalize(s)
	if got.UI.ColumnOrder[0] != "title" || len(got.UI.ColumnOrder) != len(model.ColumnKeys) {
		t.Fatalf("列顺序异常: %v", got.UI.ColumnOrder)
	}
	if len(got.UI.VisibleColumns) == 0 || got.UI.VisibleColumns[0] != "fileName" {
		t.Fatalf("可见列应回退默认值: %v", got.UI.VisibleColumns)
	}
	if got.UI.ColumnWidths["fileName"] <= 0 {
		t.Fatal("列宽应补齐默认值")
	}
	if got.UI.ColumnWidthMode != "auto" {
		t.Fatalf("列宽默认应铺满: %q", got.UI.ColumnWidthMode)
	}
}

// 老默认列里没有 fileName，升级时要补；用户主动隐藏的列不能被强行加回。
func TestVisibleColumnsMigration(t *testing.T) {
	s := Defaults()
	s.UI.VisibleColumns = []string{"title", "artist", "album", "format", "duration", "bitrate", "status"}
	got := Normalize(s)
	if got.UI.VisibleColumns[0] != "fileName" {
		t.Fatalf("旧默认配置应补上文件名列: %v", got.UI.VisibleColumns)
	}

	custom := Defaults()
	custom.UI.VisibleColumns = []string{"title", "artist"}
	kept := Normalize(custom)
	if len(kept.UI.VisibleColumns) != 2 || kept.UI.VisibleColumns[0] != "title" {
		t.Fatalf("用户自定义可见列不应被覆盖: %v", kept.UI.VisibleColumns)
	}
}

func TestColumnWidthModeValidate(t *testing.T) {
	m, _ := tempManager(t)
	if _, err := m.Update(map[string]any{"ui": map[string]any{"columnWidthMode": "stretch"}}); err == nil {
		t.Fatal("未知列宽模式应被拒绝")
	}
	next, err := m.Update(map[string]any{"ui": map[string]any{"columnWidthMode": "fixed"}})
	if err != nil || next.UI.ColumnWidthMode != "fixed" {
		t.Fatalf("固定列宽模式未生效: mode=%q err=%v", next.UI.ColumnWidthMode, err)
	}
}

func TestLegacyLastFMKeyMigratesToAPIKeys(t *testing.T) {
	s := Defaults()
	s.Providers.LastFMAPIKey = "legacy-key"
	s.Providers.APIKeys = nil
	got := Normalize(s)
	if got.Providers.APIKeys["lastfm"] != "legacy-key" {
		t.Fatalf("旧 Key 未迁移: %+v", got.Providers.APIKeys)
	}
}

func TestUpdateProviderAPIKey(t *testing.T) {
	m, _ := tempManager(t)
	next, err := m.Update(map[string]any{
		"providers": map[string]any{
			"apiKeys": map[string]any{"lastfm": "abc123"},
		},
	})
	if err != nil {
		t.Fatalf("更新 Key 失败: %v", err)
	}
	if next.Providers.APIKeys["lastfm"] != "abc123" {
		t.Fatalf("Key 未生效: %+v", next.Providers.APIKeys)
	}
}
