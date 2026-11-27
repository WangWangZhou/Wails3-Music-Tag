package library

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/cover"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

func taskBegin(t *testing.T) *task.Handle {
	t.Helper()
	h, err := task.NewManager(nil).Begin(task.KindRename, 1)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func testJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 60, B: 60, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCoverLifecycle(t *testing.T) {
	dir := t.TempDir()
	path := copySample(t, dir)

	store := NewStore(filepath.Join(dir, "cache.json"), nil)
	_, _, _ = store.Add(path)
	id := store.Query(model.ListQuery{}).Items[0].ID
	_, _, _ = store.ApplyPatch(id, model.FieldPatch{Title: ptr("夜曲"), Artist: ptr("周杰伦")})

	// 大图会被压到限制之内，验证的是"写进去能读出来"而不是压缩算法本身。
	detail, err := store.SetCover(id, testJPEG(t, 1600, 1600), cover.Options{})
	if err != nil {
		t.Fatalf("写入封面失败: %v", err)
	}
	if len(detail.Pictures) == 0 {
		t.Fatal("详情里没有封面摘要")
	}
	if detail.Pictures[0].Width > 1200 {
		t.Fatalf("封面未被压缩: %d", detail.Pictures[0].Width)
	}

	full, err := store.Cover(id)
	if err != nil {
		t.Fatalf("读取封面失败: %v", err)
	}
	if full.Base64 == "" || full.MIME != "image/jpeg" {
		t.Fatalf("封面数据异常: mime=%q len=%d", full.MIME, len(full.Base64))
	}
	if _, err := base64.StdEncoding.DecodeString(full.Base64); err != nil {
		t.Fatalf("Base64 非法: %v", err)
	}

	thumb, err := store.Thumbnail(id, 64)
	if err != nil {
		t.Fatalf("缩略图失败: %v", err)
	}
	if thumb.Size == 0 || thumb.Size >= full.Size {
		t.Fatalf("缩略图应有更小的体积: thumb=%d full=%d", thumb.Size, full.Size)
	}
	// 第二次取缩略图应命中缓存（不会报错即可，这里只验证可用性）。
	if _, err := store.Thumbnail(id, 64); err != nil {
		t.Fatalf("缩略图缓存失效: %v", err)
	}

	after, err := store.RemoveCover(id)
	if err != nil {
		t.Fatalf("移除封面失败: %v", err)
	}
	if len(after.Pictures) != 0 {
		t.Fatalf("移除后仍有封面: %+v", after.Pictures)
	}
}

func TestLyricsLifecycle(t *testing.T) {
	dir := t.TempDir()
	path := copySample(t, dir)

	store := NewStore(filepath.Join(dir, "cache.json"), nil)
	_, _, _ = store.Add(path)
	id := store.Query(model.ListQuery{}).Items[0].ID
	_, _, _ = store.ApplyPatch(id, model.FieldPatch{Title: ptr("夜曲")})

	text := "[ti:夜曲]\n[00:12.00]一群嗜血的蚂蚁"
	if _, err := store.SetLyrics(id, text); err != nil {
		t.Fatalf("写入歌词失败: %v", err)
	}

	got, err := store.Lyrics(id)
	if err != nil {
		t.Fatalf("读取歌词失败: %v", err)
	}
	if got.Text != text {
		t.Fatalf("歌词 = %q", got.Text)
	}
	if !got.Timed {
		t.Fatal("应识别为同步歌词")
	}

	// 写歌词不应把标签字段清空。
	detail, err := store.Detail(id)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Tags.Title != "夜曲" {
		t.Fatalf("标题被覆盖: %+v", detail.Tags)
	}
}

// 改名之后封面与歌词必须还能按新路径读到。
func TestMediaSurvivesRename(t *testing.T) {
	dir := t.TempDir()
	path := copySample(t, dir)

	store := NewStore(filepath.Join(dir, "cache.json"), nil)
	_, _, _ = store.Add(path)
	id := store.Query(model.ListQuery{}).Items[0].ID
	_, _, _ = store.ApplyPatch(id, model.FieldPatch{Title: ptr("夜曲"), Artist: ptr("周杰伦")})

	if _, err := store.SetCover(id, testJPEG(t, 400, 400), cover.Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetLyrics(id, "[00:01.00]test"); err != nil {
		t.Fatal(err)
	}

	h := taskBegin(t)
	if report := store.ApplyRename(h.Context(), model.RenameRequest{
		IDs: []string{id}, Template: "{artist} - {title}",
	}, h); report.Renamed != 1 {
		t.Fatalf("改名失败: %+v", report)
	}

	if _, err := store.Cover(id); err != nil {
		t.Fatalf("改名后封面丢失: %v", err)
	}
	if l, err := store.Lyrics(id); err != nil || l.Text != "[00:01.00]test" {
		t.Fatalf("改名后歌词丢失: %v %q", err, l.Text)
	}

	// 纯大小写重命名在 Windows 上必须走两段式，否则会静默失败。
	ext := filepath.Ext(path)
	h2 := taskBegin(t)
	if report := store.ApplyRename(h2.Context(), model.RenameRequest{
		IDs: []string{id}, Template: "case test",
	}, h2); report.Renamed != 1 {
		t.Fatalf("第一次改名失败: %+v", report)
	}
	h3 := taskBegin(t)
	if report := store.ApplyRename(h3.Context(), model.RenameRequest{
		IDs: []string{id}, Template: "CASE TEST",
	}, h3); report.Renamed != 1 {
		t.Fatalf("大小写改名失败: %+v", report)
	}
	if _, err := os.Stat(filepath.Join(dir, "CASE TEST"+ext)); err != nil {
		t.Fatalf("大小写改名后文件不存在: %v", err)
	}
}
