package library

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// copySample 把第一首真实样本复制到临时目录，避免测试改动原始文件。
func copySample(t *testing.T, dir string) string {
	t.Helper()
	src := os.Getenv("MELOTAG_TEST_AUDIO")
	if src == "" {
		t.Skip("未设置 MELOTAG_TEST_AUDIO，跳过需要真实样本的测试")
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Skipf("样本目录不可读: %v", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			continue
		}
		dst := filepath.Join(dir, "sample"+filepath.Ext(e.Name()))
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return dst
	}
	t.Skip("样本目录为空")
	return ""
}

func TestRenameKeepsIDAndUpdatesPath(t *testing.T) {
	dir := t.TempDir()
	path := copySample(t, dir)

	store := NewStore(filepath.Join(dir, "cache.json"), nil)
	if _, _, err := store.Add(path); err != nil {
		t.Fatalf("加入曲库失败: %v", err)
	}

	tracks := store.Query(model.ListQuery{}).Items
	if len(tracks) != 1 {
		t.Fatalf("曲目数 = %d", len(tracks))
	}
	id := tracks[0].ID

	// 写入确定的标签，避免依赖样本原有内容。
	if _, _, err := store.ApplyPatch(id, model.FieldPatch{
		Title:  ptr("夜曲"),
		Artist: ptr("周杰伦"),
	}); err != nil {
		t.Fatalf("设置标签失败: %v", err)
	}

	req := model.RenameRequest{IDs: []string{id}, Template: "{artist} - {title}"}
	previews, err := store.PreviewRename(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(previews) != 1 || !previews[0].Changed {
		t.Fatalf("预览结果异常: %+v", previews)
	}
	wantName := "周杰伦 - 夜曲" + filepath.Ext(path)
	if previews[0].NewName != wantName {
		t.Fatalf("新名字 = %q, want %q", previews[0].NewName, wantName)
	}

	h, _ := task.NewManager(nil).Begin(task.KindRename, 1)
	report := store.ApplyRename(h.Context(), req, h)
	if report.Renamed != 1 || len(report.Errors) != 0 {
		t.Fatalf("改名报告异常: %+v", report)
	}

	newPath := filepath.Join(dir, wantName)
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("新文件不存在: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("旧文件仍然存在")
	}

	// id 必须保持不变，否则选区、脏标记、快照全部失效。
	track, ok := store.Get(id)
	if !ok {
		t.Fatal("改名后 id 失效")
	}
	if track.Path != newPath || track.FileName != wantName {
		t.Fatalf("路径未更新: %+v", track)
	}

	// 再做一次同样模板的预览，应当全部 Unchanged。
	again, err := store.PreviewRename(req)
	if err != nil {
		t.Fatal(err)
	}
	if !again[0].Unchanged {
		t.Fatalf("重复改名应识别为未变化: %+v", again[0])
	}
}

func TestRenameDedupesOnConflict(t *testing.T) {
	dir := t.TempDir()
	path := copySample(t, dir)

	store := NewStore(filepath.Join(dir, "cache.json"), nil)
	_, _, _ = store.Add(path)
	id := store.Query(model.ListQuery{}).Items[0].ID
	_, _, _ = store.ApplyPatch(id, model.FieldPatch{Title: ptr("夜曲"), Artist: ptr("周杰伦")})

	ext := filepath.Ext(path)
	// 预先占用目标名字，模拟目录里已有同名文件。
	occupied := filepath.Join(dir, "周杰伦 - 夜曲"+ext)
	if err := os.WriteFile(occupied, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	previews, err := store.PreviewRename(model.RenameRequest{IDs: []string{id}, Template: "{artist} - {title}"})
	if err != nil {
		t.Fatal(err)
	}
	if !previews[0].Conflict {
		t.Fatal("目标已存在时应标记冲突")
	}
	if previews[0].NewName != "周杰伦 - 夜曲 (2)"+ext {
		t.Fatalf("未追加序号: %q", previews[0].NewName)
	}
}

func TestRenameFollowsLRC(t *testing.T) {
	dir := t.TempDir()
	path := copySample(t, dir)

	stem := trimExt(filepath.Base(path))
	lrc := filepath.Join(dir, stem+".lrc")
	if err := os.WriteFile(lrc, []byte("[00:01.00]test"), 0o644); err != nil {
		t.Fatal(err)
	}

	store := NewStore(filepath.Join(dir, "cache.json"), nil)
	_, _, _ = store.Add(path)
	id := store.Query(model.ListQuery{}).Items[0].ID
	_, _, _ = store.ApplyPatch(id, model.FieldPatch{Title: ptr("夜曲"), Artist: ptr("周杰伦")})

	req := model.RenameRequest{IDs: []string{id}, Template: "{artist} - {title}", FollowFiles: true}
	h, _ := task.NewManager(nil).Begin(task.KindRename, 1)
	if report := store.ApplyRename(h.Context(), req, h); report.Renamed != 1 {
		t.Fatalf("改名失败: %+v", report)
	}

	newLRC := filepath.Join(dir, "周杰伦 - 夜曲.lrc")
	if _, err := os.Stat(newLRC); err != nil {
		t.Fatalf("歌词未跟随改名: %v", err)
	}
	if _, err := os.Stat(lrc); !os.IsNotExist(err) {
		t.Fatal("旧歌词文件仍然存在")
	}
}

func TestDirectRenameKeepsExtension(t *testing.T) {
	dir := t.TempDir()
	path := copySample(t, dir)
	ext := filepath.Ext(path)

	store := NewStore(filepath.Join(dir, "cache.json"), nil)
	if _, _, err := store.Add(path); err != nil {
		t.Fatalf("加入曲库失败: %v", err)
	}
	id := store.Query(model.ListQuery{}).Items[0].ID

	// 只给主干名：扩展名必须由后端原样保留，否则改个名字就换了容器。
	req := model.RenameRequest{
		IDs: []string{id}, Mode: model.RenameDirect,
		Names: map[string]string{id: "新的文件名"},
	}
	h, _ := task.NewManager(nil).Begin(task.KindRename, 1)
	if report := store.ApplyRename(h.Context(), req, h); report.Renamed != 1 {
		t.Fatalf("改名失败: %+v", report)
	}

	want := filepath.Join(dir, "新的文件名"+ext)
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("新文件不存在: %v", err)
	}
	// id 不变是行内编辑能安全刷新的前提。
	track, ok := store.Get(id)
	if !ok || track.Path != want {
		t.Fatalf("路径未按预期更新: %+v", track)
	}
}

func TestDirectRenameRejectsExistingName(t *testing.T) {
	dir := t.TempDir()
	path := copySample(t, dir)
	ext := filepath.Ext(path)

	store := NewStore(filepath.Join(dir, "cache.json"), nil)
	_, _, _ = store.Add(path)
	id := store.Query(model.ListQuery{}).Items[0].ID

	occupied := filepath.Join(dir, "已被占用"+ext)
	if err := os.WriteFile(occupied, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 与模板模式不同：直接输入的名字撞名必须报错，不能悄悄加 (2)。
	req := model.RenameRequest{
		IDs: []string{id}, Mode: model.RenameDirect,
		Names: map[string]string{id: "已被占用"},
	}
	previews, err := store.PreviewRename(req)
	if err != nil {
		t.Fatal(err)
	}
	if previews[0].Skipped == "" {
		t.Fatalf("撞名应跳过而不是消歧: %+v", previews[0])
	}

	h, _ := task.NewManager(nil).Begin(task.KindRename, 1)
	report := store.ApplyRename(h.Context(), req, h)
	if report.Renamed != 0 || len(report.Skipped) != 1 {
		t.Fatalf("撞名不应改名: %+v", report)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("原文件不应被移动")
	}
}

func TestDirectRenameRejectsExtensionChange(t *testing.T) {
	dir := t.TempDir()
	path := copySample(t, dir)

	store := NewStore(filepath.Join(dir, "cache.json"), nil)
	_, _, _ = store.Add(path)
	id := store.Query(model.ListQuery{}).Items[0].ID

	// 用户把扩展名一起打进来且与原格式不符：拒绝，避免"改名换容器"。
	req := model.RenameRequest{
		IDs: []string{id}, Mode: model.RenameDirect,
		Names: map[string]string{id: "换个名字.ogg"},
	}
	previews, err := store.PreviewRename(req)
	if err != nil {
		t.Fatal(err)
	}
	if previews[0].Skipped == "" {
		t.Fatalf("改扩展名应被拒绝: %+v", previews[0])
	}
}

func TestParseWritesBackOnlyMatchedFields(t *testing.T) {
	dir := t.TempDir()
	path := copySample(t, dir)
	renamed := filepath.Join(dir, "周杰伦 - 夜曲"+filepath.Ext(path))
	if err := os.Rename(path, renamed); err != nil {
		t.Fatal(err)
	}

	store := NewStore(filepath.Join(dir, "cache.json"), nil)
	_, _, _ = store.Add(renamed)
	id := store.Query(model.ListQuery{}).Items[0].ID

	// 先写入一个专辑值，验证反解不会把它清空。
	_, _, _ = store.ApplyPatch(id, model.FieldPatch{Album: ptr("十一月的萧邦")})

	res, err := store.ApplyParse(model.RenameRequest{
		IDs: []string{id}, Template: "{artist} - {title}",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.DirtyCount != 1 {
		t.Fatalf("应有 1 条变脏: %+v", res)
	}

	detail, err := store.Detail(id)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Tags.Artist != "周杰伦" || detail.Tags.Title != "夜曲" {
		t.Fatalf("反解未写回: %+v", detail.Tags)
	}
	if detail.Tags.Album != "十一月的萧邦" {
		t.Fatalf("未被解析的字段被清空了: %+v", detail.Tags)
	}
}

func ptr(s string) *string { return &s }

func trimExt(name string) string {
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] == '.' {
			return name[:i]
		}
	}
	return name
}
