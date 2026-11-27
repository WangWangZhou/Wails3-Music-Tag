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
	if got.Providers.Enabled["netease"] {
		t.Fatal("国内源应默认关闭")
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

// v1 的"用户没改过"的配置要迁移到新默认（只开前两个源）。
func TestMigrateUntouchedProviders(t *testing.T) {
	s := Defaults()
	s.Version = 1
	got := Normalize(s)
	if !got.Providers.Enabled["musicbrainz"] || !got.Providers.Enabled["coverart"] {
		t.Fatal("迁移后应保留前两个源")
	}
	if got.Providers.Enabled["itunes"] || got.Providers.Enabled["lrclib"] {
		t.Fatal("迁移后其余源应关闭")
	}
	if got.Version != CurrentVersion {
		t.Fatalf("版本未更新: %d", got.Version)
	}
}

// 用户自己勾过的源不能被迁移覆盖，否则一次升级就把选择清空了。
func TestMigrateKeepsUserChoice(t *testing.T) {
	s := Defaults()
	s.Version = 1
	s.Providers.Enabled = map[string]bool{"netease": true, "musicbrainz": true}
	got := Normalize(s)
	if !got.Providers.Enabled["netease"] {
		t.Fatal("用户显式开启的源被迁移覆盖")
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
}
