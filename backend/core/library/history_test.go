package library

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/audio"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// fakeRecorder 记录收到的历史条目，用来验证"写盘前抓原样"。
type fakeRecorder struct {
	entries []model.HistoryEntry
	batches int
}

func (f *fakeRecorder) Record(entries []model.HistoryEntry, op, note string) int64 {
	f.batches++
	f.entries = append(f.entries, entries...)
	return int64(f.batches)
}

// setupOne 复制一个真实样本并导入，返回 store、曲目 ID 与工作目录。
func setupOne(t *testing.T) (*Store, string) {
	t.Helper()

	dir := os.Getenv("MELOTAG_TEST_AUDIO")
	if dir == "" {
		t.Skip("未设置 MELOTAG_TEST_AUDIO，跳过历史快照测试")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取样本目录失败: %v", err)
	}

	work := t.TempDir()
	name := ""
	for _, e := range entries {
		if e.IsDir() || !audio.IsSupportedExt(e.Name()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		if err := os.WriteFile(filepath.Join(work, e.Name()), data, 0o644); err != nil {
			t.Fatalf("复制样本失败: %v", err)
		}
		name = e.Name()
		break
	}
	if name == "" {
		t.Skip("样本目录中没有可用文件")
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := NewStore(filepath.Join(work, "cache.json"), logger)
	t.Cleanup(func() { _ = store.Close() })

	h, err := task.NewManager(nil).Begin(task.KindScan, 0)
	if err != nil {
		t.Fatalf("创建扫描任务失败: %v", err)
	}
	if _, err := store.Import(context.Background(), model.ImportRequest{Paths: []string{work}}, h); err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	h.Finish(model.TaskStatusDone, "")

	res := store.Query(model.ListQuery{Limit: 10})
	if len(res.Items) != 1 {
		t.Fatalf("列表条数不符: %d", len(res.Items))
	}
	return store, res.Items[0].ID
}

// TestSaveRecordsBeforeState 断言快照抓的是"写盘之前"的内容。
//
// 如果实现把捕获放在写盘之后，用户还原时拿到的就是新值，
// 历史会变成一份"和现在一模一样"的无用记录，而这种错误
// 在界面上几乎无法察觉。
func TestSaveRecordsBeforeState(t *testing.T) {
	store, id := setupOne(t)

	detail, err := store.Detail(id)
	if err != nil {
		t.Fatalf("读取详情失败: %v", err)
	}
	original := detail.Tags.Title

	rec := &fakeRecorder{}
	store.SetRecorder(rec)

	if _, _, err := store.ApplyPatch(id, model.FieldPatch{Title: strPtr("改过的标题")}); err != nil {
		t.Fatalf("应用补丁失败: %v", err)
	}
	if _, err := store.SaveOne(id, model.SaveOptions{KeepMtime: true}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}

	if rec.batches != 1 {
		t.Fatalf("应产生 1 个历史批次，实际 %d", rec.batches)
	}
	if len(rec.entries) != 1 {
		t.Fatalf("应有 1 条历史条目，实际 %d", len(rec.entries))
	}
	if rec.entries[0].Tags.Title != original {
		t.Errorf("快照标题是 %q，应为写盘前的 %q", rec.entries[0].Tags.Title, original)
	}
	if rec.entries[0].Path != detail.Track.Path {
		t.Errorf("快照路径不符: %q", rec.entries[0].Path)
	}

	// 落盘之后再读，应该是新值：说明快照与写入各归各位。
	after, err := store.Detail(id)
	if err != nil {
		t.Fatalf("读取详情失败: %v", err)
	}
	if after.Tags.Title != "改过的标题" {
		t.Errorf("磁盘上的标题未更新: %q", after.Tags.Title)
	}
}

// TestSaveManyRecordsOneBatch 批量保存只产生一个批次。
func TestSaveManyRecordsOneBatch(t *testing.T) {
	store, id := setupOne(t)

	rec := &fakeRecorder{}
	store.SetRecorder(rec)

	if _, _, err := store.ApplyPatch(id, model.FieldPatch{Artist: strPtr("批量艺人")}); err != nil {
		t.Fatalf("应用补丁失败: %v", err)
	}
	h, err := task.NewManager(nil).Begin(task.KindSave, 1)
	if err != nil {
		t.Fatalf("创建保存任务失败: %v", err)
	}
	report := store.SaveMany(context.Background(), []string{id}, model.SaveOptions{KeepMtime: true}, h)
	h.Finish(model.TaskStatusDone, "")

	if report.OK != 1 {
		t.Fatalf("保存未成功: %+v", report)
	}
	if rec.batches != 1 {
		t.Errorf("批量保存应只产生 1 个批次，实际 %d", rec.batches)
	}
}

// TestNoRecorderNoSnapshot 没有记录器时保存照常工作。
func TestNoRecorderNoSnapshot(t *testing.T) {
	store, id := setupOne(t)

	if _, _, err := store.ApplyPatch(id, model.FieldPatch{Genre: strPtr("测试")}); err != nil {
		t.Fatalf("应用补丁失败: %v", err)
	}
	if _, err := store.SaveOne(id, model.SaveOptions{KeepMtime: true}); err != nil {
		t.Fatalf("没有历史记录器时保存失败: %v", err)
	}
}

func strPtr(s string) *string { return &s }
