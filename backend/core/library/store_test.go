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

// TestPipeline 覆盖"M1 扫描 + 排序 + M2 编辑保存"的完整链路。
// 这是唯一能在没有界面的情况下验证后端行为的测试，值得保留。
func TestPipeline(t *testing.T) {
	dir := os.Getenv("MELOTAG_TEST_AUDIO")
	if dir == "" {
		t.Skip("未设置 MELOTAG_TEST_AUDIO，跳过链路测试")
	}

	work := t.TempDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取样本目录失败: %v", err)
	}
	// 只取 3 个文件，链路验证不需要全量。
	copied := 0
	for _, e := range entries {
		if e.IsDir() || !audio.IsSupportedExt(e.Name()) || copied >= 3 {
			continue
		}
		if err := copyFileForTest(filepath.Join(dir, e.Name()), filepath.Join(work, e.Name())); err != nil {
			t.Fatalf("复制样本失败: %v", err)
		}
		copied++
	}
	if copied == 0 {
		t.Skip("样本目录中没有可用文件")
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := NewStore(filepath.Join(work, "cache.json"), logger)
	defer func() { _ = store.Close() }()

	manager := task.NewManager(nil)
	handle, err := manager.Begin(task.KindScan, 0)
	if err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}

	report, err := store.Import(context.Background(), model.ImportRequest{
		Paths:     []string{work},
		Recursive: true,
	}, handle)
	handle.Finish(model.TaskStatusDone, "")
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if report.Added != copied {
		t.Fatalf("导入数量不符: want %d got %d", copied, report.Added)
	}

	// 扫描阶段只做嗅探，属性应当是未探测状态。
	res := store.Query(model.ListQuery{Limit: 10})
	if res.Total != copied {
		t.Fatalf("列表总数不符: want %d got %d", copied, res.Total)
	}
	for _, it := range res.Items {
		if it.Props.Probed {
			t.Errorf("%s 不应在扫描阶段完成属性解析", it.FileName)
		}
	}

	// 扫描阶段也不读标签。服务层（LibraryService.ImportPaths）据此在导入后
	// 补一次 LoadAllTags，否则列表里的标题/艺术家/专辑全是空值，
	// 用户必须逐行点开才看得到，关键词语也搜不到标签。
	if pending := store.PendingTags(); pending != copied {
		t.Fatalf("导入后待读标签数不符: want %d got %d", copied, pending)
	}
	tagHandle, err := manager.Begin(task.KindTags, copied)
	if err != nil {
		t.Fatalf("创建标签任务失败: %v", err)
	}
	loaded, tagFailed := store.LoadAllTags(context.Background(), tagHandle)
	tagHandle.Finish(model.TaskStatusDone, "")
	if loaded == 0 {
		t.Fatalf("没有任何文件读到标签（失败 %d 个）", tagFailed)
	}
	if pending := store.PendingTags(); pending != 0 {
		t.Errorf("仍有 %d 个文件未读标签", pending)
	}
	// 读完标签后列表行必须带上投影，否则列里还是空。
	if rows := store.Query(model.ListQuery{Limit: 10}); len(rows.Items) > 0 && !rows.Items[0].TagsRead {
		t.Error("标签已读完，列表行却仍标记为未读")
	}

	// 模拟"按时长排序"触发的全量补探测。
	probeHandle, err := manager.Begin(task.KindProbe, 0)
	if err != nil {
		t.Fatalf("创建探测任务失败: %v", err)
	}
	ok, failed, probeErr := store.ProbeAll(context.Background(), probeHandle)
	probeHandle.Finish(model.TaskStatusDone, "")
	if probeErr != nil {
		t.Fatalf("探测失败: %v", probeErr)
	}
	if ok == 0 {
		t.Fatalf("没有任何文件探测成功（失败 %d 个）", failed)
	}
	if store.PendingProbe() != 0 {
		t.Errorf("仍有 %d 个文件未探测", store.PendingProbe())
	}

	sorted := store.Query(model.ListQuery{Limit: 10, SortBy: "duration", Desc: true})
	prev := -1.0
	for _, it := range sorted.Items {
		if !it.Props.Probed {
			t.Fatalf("%s 未探测却出现在按时长排序的结果里", it.FileName)
		}
		if it.Props.Duration > prev+0.001 && prev >= 0 {
			t.Errorf("降序排序不成立: %f 出现在 %f 之后", it.Props.Duration, prev)
		}
		prev = it.Props.Duration
	}

	// 缓存命中：重新建一个 store，属性应当立即就绪。
	second := NewStore(filepath.Join(work, "cache.json"), logger)
	defer func() { _ = second.Close() }()
	h2, _ := manager.Begin(task.KindScan, 0)
	if _, err := second.Import(context.Background(), model.ImportRequest{Paths: []string{work}, Recursive: true}, h2); err != nil {
		t.Fatalf("二次导入失败: %v", err)
	}
	h2.Finish(model.TaskStatusDone, "")
	if pending := second.PendingProbe(); pending != 0 {
		t.Errorf("缓存未生效，仍有 %d 个文件需要重新探测", pending)
	}

	// 编辑 + 保存单条。
	first := sorted.Items[0]
	detail, err := store.Detail(first.ID)
	if err != nil {
		t.Fatalf("读取详情失败: %v", err)
	}
	if !detail.Track.TagsRead {
		t.Error("详情读取后标签应标记为已读取")
	}

	title := "集成测试标题"
	fields, dirty, err := store.ApplyPatch(first.ID, model.FieldPatch{Title: &title})
	if err != nil {
		t.Fatalf("应用补丁失败: %v", err)
	}
	if !dirty {
		t.Error("修改标题后应标记为脏")
	}
	if fields.Title != title {
		t.Errorf("内存字段未更新: %q", fields.Title)
	}

	if _, err := store.SaveOne(first.ID, model.SaveOptions{KeepMtime: true}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}

	after, found := store.Get(first.ID)
	if !found {
		t.Fatalf("保存后读取失败")
	}
	if after.Dirty {
		t.Error("保存后不应仍是脏状态")
	}
	if after.Title != title {
		t.Errorf("保存后标题未生效: %q", after.Title)
	}

	reloaded, err := store.Detail(first.ID)
	if err != nil {
		t.Fatalf("保存后读取详情失败: %v", err)
	}
	if reloaded.Tags.Title != title {
		t.Errorf("磁盘上的标题未更新: %q", reloaded.Tags.Title)
	}

	// 移除只影响列表，不删文件。
	removed := store.Remove([]string{first.ID})
	if removed != 1 {
		t.Errorf("移除数量不符: %d", removed)
	}
	if _, err := os.Stat(reloaded.Track.Path); err != nil {
		t.Errorf("移除曲目不应删除磁盘文件: %v", err)
	}
}

func copyFileForTest(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	_, err = io.Copy(out, in)
	return err
}
