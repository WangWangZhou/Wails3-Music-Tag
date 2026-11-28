package match

import (
	"bytes"
	"context"
	"crypto/sha256"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/audio"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/provider"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// fakeProvider 是可控的在线源：搜索结果与详情都由测试写死，
// 这样"匹配—应用"链路可以在完全离线的情况下被验证。
type fakeProvider struct {
	title  string
	artist string
	cover  []byte
	lyrics string
}

func (f *fakeProvider) Info() provider.Info {
	return provider.Info{
		ID:   "fake",
		Name: "假源",
		Capabilities: []string{
			model.CapabilityTags, model.CapabilityCover, model.CapabilityLyrics,
		},
	}
}

func (f *fakeProvider) Search(ctx context.Context, q provider.Query, limit int) ([]provider.Candidate, error) {
	return []provider.Candidate{{
		ProviderID: "fake",
		ReleaseID:  "r-1",
		Title:      f.title,
		Artist:     f.artist,
		Album:      "测试专辑",
		Year:       2024,
		HasCover:   len(f.cover) > 0,
		HasLyrics:  f.lyrics != "",
	}}, nil
}

func (f *fakeProvider) Detail(ctx context.Context, c provider.Candidate) (*provider.Detail, error) {
	return &provider.Detail{
		Tags: model.TagFields{
			Title:  f.title,
			Artist: f.artist,
			Album:  "测试专辑",
			Year:   2024,
		},
		Cover:     f.cover,
		CoverMIME: "image/jpeg",
		Lyrics:    f.lyrics,
	}, nil
}

func testJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 30, G: 120, B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// prepareStore 复制一个真实样本到临时目录并导入，返回 store 与曲目 ID。
func prepareStore(t *testing.T, work string) (*library.Store, string) {
	t.Helper()

	dir := os.Getenv("MELOTAG_TEST_AUDIO")
	if dir == "" {
		t.Skip("未设置 MELOTAG_TEST_AUDIO，跳过匹配链路测试")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取样本目录失败: %v", err)
	}

	copied := ""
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
		copied = e.Name()
		break
	}
	if copied == "" {
		t.Skip("样本目录中没有可用文件")
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := library.NewStore(filepath.Join(work, "cache.json"), logger)

	h, err := task.NewManager(nil).Begin(task.KindScan, 0)
	if err != nil {
		t.Fatalf("创建扫描任务失败: %v", err)
	}
	report, err := store.Import(context.Background(), model.ImportRequest{Paths: []string{work}}, h)
	h.Finish(model.TaskStatusDone, "")
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if report.Added != 1 {
		t.Fatalf("导入数量不符: %d", report.Added)
	}

	res := store.Query(model.ListQuery{Limit: 10})
	if len(res.Items) != 1 {
		t.Fatalf("列表条数不符: %d", len(res.Items))
	}
	return store, res.Items[0].ID
}

func shaOf(t *testing.T, path string) [32]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取文件失败: %v", err)
	}
	return sha256.Sum256(data)
}

// TestApplyStagesWithoutWriting 是匹配链路上最关键的断言：
// 应用候选必须只改内存。一旦这里写盘，"批量匹配中断"就会留下
// 一半已改一半未改的曲库，而历史还原也就无从谈起。
func TestApplyStagesWithoutWriting(t *testing.T) {
	work := t.TempDir()
	store, id := prepareStore(t, work)
	defer func() { _ = store.Close() }()

	track, ok := store.Get(id)
	if !ok {
		t.Fatal("取不到曲目")
	}
	before := shaOf(t, track.Path)

	reg := provider.NewRegistry()
	reg.Register(&fakeProvider{
		title:  "夜曲",
		artist: "周杰伦",
		cover:  testJPEG(t, 640, 640),
		lyrics: "[00:01.00]一群嗜血的蚂蚁\n[00:05.00]被腐肉所吸引",
	})
	engine := New(reg)

	cands, failures, err := engine.SearchTrack(context.Background(), store, id, model.CapabilityTags, nil, 0)
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}
	if len(failures) != 0 {
		t.Fatalf("假源不应失败: %v", failures)
	}
	if len(cands) != 1 {
		t.Fatalf("候选数量不符: %d", len(cands))
	}
	if !cands[0].HasCover || !cands[0].HasLyrics {
		t.Error("候选未声明封面/歌词能力")
	}

	// 缓存应当立即可读：前端在对话框关闭再打开时靠它恢复。
	cached, _ := engine.Candidates(id)
	if len(cached) != 1 {
		t.Fatalf("候选缓存未命中: %d", len(cached))
	}

	res, err := engine.Apply(store, id, cands[0].ID, model.StrategyOverwrite, nil, false)
	if err != nil {
		t.Fatalf("应用候选失败: %v", err)
	}
	if !res.Dirty {
		t.Fatal("应用后应为脏状态")
	}

	after, err := store.Detail(id)
	if err != nil {
		t.Fatalf("读取详情失败: %v", err)
	}
	if after.Tags.Title != "夜曲" || after.Tags.Artist != "周杰伦" {
		t.Errorf("标签未写入: %+v", after.Tags)
	}
	if after.Tags.Album != "测试专辑" || after.Tags.Year != 2024 {
		t.Errorf("专辑/年份未写入: %+v", after.Tags)
	}
	if len(after.Pictures) == 0 {
		t.Error("封面未暂存")
	}
	if !after.Track.Dirty {
		t.Error("曲目未标记为脏")
	}

	lyrics, err := store.Lyrics(id)
	if err != nil {
		t.Fatalf("读取歌词失败: %v", err)
	}
	if !strings.Contains(lyrics.Text, "一群嗜血的蚂蚁") {
		t.Errorf("歌词未暂存: %q", lyrics.Text)
	}
	if !lyrics.Timed {
		t.Error("LRC 歌词应被识别为带时间轴")
	}

	// 关键断言：磁盘上的字节一个都没变。
	if shaOf(t, track.Path) != before {
		t.Fatal("应用候选不应写盘，但文件内容已改变")
	}
}

// TestFillEmptyKeepsExisting 仅填补空字段时不得覆盖已有内容，
// 也不得替换已有封面与歌词。
func TestFillEmptyKeepsExisting(t *testing.T) {
	work := t.TempDir()
	store, id := prepareStore(t, work)
	defer func() { _ = store.Close() }()

	if _, _, err := store.ApplyPatch(id, model.FieldPatch{
		Title:  strPtr("原有标题"),
		Artist: strPtr("原有艺人"),
	}); err != nil {
		t.Fatalf("预置标签失败: %v", err)
	}

	reg := provider.NewRegistry()
	reg.Register(&fakeProvider{title: "在线标题", artist: "在线艺人", lyrics: "[00:02.00]在线歌词"})
	engine := New(reg)

	cands, _, err := engine.SearchTrack(context.Background(), store, id, model.CapabilityTags, nil, 0)
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}

	if _, err := engine.Apply(store, id, cands[0].ID, model.StrategyFillEmpty, nil, false); err != nil {
		t.Fatalf("应用失败: %v", err)
	}

	after, err := store.Detail(id)
	if err != nil {
		t.Fatalf("读取详情失败: %v", err)
	}
	if after.Tags.Title != "原有标题" || after.Tags.Artist != "原有艺人" {
		t.Errorf("fillEmpty 覆盖了已有字段: %+v", after.Tags)
	}
	// 专辑原本为空，应当被补上。
	if after.Tags.Album != "测试专辑" {
		t.Errorf("空字段未被填补: %+v", after.Tags)
	}
}

// TestApplyRejectsBadStrategy 未知策略必须报错而不是按覆盖处理。
func TestApplyRejectsBadStrategy(t *testing.T) {
	engine := New(provider.NewRegistry())
	if _, err := engine.Apply(nil, "id", "cid", "whatever", nil, false); err == nil {
		t.Fatal("未知策略应当报错")
	}
	// 勾选策略但一个字段都没勾，同样应当报错。
	if _, err := engine.Apply(nil, "id", "cid", model.StrategySelected, nil, false); err == nil {
		t.Fatal("未勾选字段应当报错")
	}
}

// TestApplyPartsOf 部件清单的归一化规则：空清单等价于全写，
// 未知部件被忽略，全是未知部件时退回全写。
func TestApplyPartsOf(t *testing.T) {
	all := map[string]bool{
		model.PartTags:   true,
		model.PartCover:  true,
		model.PartLyrics: true,
	}

	cases := []struct {
		name  string
		parts []string
		want  map[string]bool
	}{
		{name: "空清单表示全写", parts: nil, want: all},
		{name: "只有标签", parts: []string{model.PartTags}, want: map[string]bool{model.PartTags: true}},
		{name: "封面加歌词", parts: []string{model.PartCover, model.PartLyrics}, want: map[string]bool{model.PartCover: true, model.PartLyrics: true}},
		{name: "未知部件被忽略", parts: []string{model.PartLyrics, "unknown"}, want: map[string]bool{model.PartLyrics: true}},
		{name: "全是未知部件时退回全写", parts: []string{"bogus"}, want: all},
		{name: "重复部件去重", parts: []string{model.PartCover, model.PartCover}, want: map[string]bool{model.PartCover: true}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := applyPartsOf(tc.parts)
			if len(got) != len(tc.want) {
				t.Fatalf("部件数量不符: got %v want %v", got, tc.want)
			}
			for key := range tc.want {
				if !got[key] {
					t.Fatalf("缺少部件 %q: got %v", key, got)
				}
			}
		})
	}
}

func strPtr(s string) *string { return &s }
