package history

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := Open(t.TempDir(), logger)
	if err != nil {
		t.Fatalf("打开历史库失败: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	s := New(db)
	s.Configure(model.HistorySettings{LimitBytes: 0, StoreCover: true, StoreLyrics: true})
	return s
}

// TestRecordAndLoad 覆盖"写入—列出—取内容"的主链路。
func TestRecordAndLoad(t *testing.T) {
	s := newTestStore(t)
	cover := []byte("fake-jpeg-bytes-for-history")

	batchID := s.Record([]model.HistoryEntry{{
		TrackID:   "t1",
		Path:      "/music/a.mp3",
		Tags:      model.TagFields{Title: "旧标题", Artist: "旧艺人"},
		Cover:     cover,
		CoverMIME: "image/jpeg",
		HasCover:  true,
		Lyrics:    "[00:01.00]旧歌词",
	}}, "save", "/music/a.mp3")

	if batchID == 0 {
		t.Fatal("没有写入批次")
	}

	list, total, err := s.List(0, 10)
	if err != nil {
		t.Fatalf("列出批次失败: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("批次数不符: total=%d len=%d", total, len(list))
	}
	if list[0].TrackHint != "旧标题" {
		t.Errorf("批次摘要未取到标题: %q", list[0].TrackHint)
	}

	items, err := s.Items(batchID)
	if err != nil {
		t.Fatalf("列出条目失败: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("条目数不符: %d", len(items))
	}
	if items[0].Tags.Title != "旧标题" {
		t.Errorf("标签未还原: %+v", items[0].Tags)
	}
	if !items[0].HasCover || items[0].CoverSize != len(cover) {
		t.Errorf("封面信息不符: has=%v size=%d", items[0].HasCover, items[0].CoverSize)
	}
	if !items[0].HasLyrics || items[0].LyricsLen == 0 {
		t.Error("歌词信息不符")
	}
	if !items[0].Captured {
		t.Error("captured 应为真")
	}

	// 文件不在原路径时如实标记，界面据此提示"文件已移走"。
	if !items[0].Missing {
		t.Error("不存在的路径应被标记为 Missing")
	}

	loaded, err := s.Load(batchID)
	if err != nil {
		t.Fatalf("读取内容失败: %v", err)
	}
	if len(loaded) != 1 || !bytes.Equal(loaded[0].Cover, cover) {
		t.Fatal("封面字节不一致")
	}
	if loaded[0].Lyrics != "[00:01.00]旧歌词" {
		t.Errorf("歌词不一致: %q", loaded[0].Lyrics)
	}
}

// TestBlobDedupe 同一张封面在多条快照里只占一份文件与一行记录。
func TestBlobDedupe(t *testing.T) {
	s := newTestStore(t)
	cover := []byte("same-cover-bytes")

	entry := func(id, path string) model.HistoryEntry {
		return model.HistoryEntry{
			TrackID: id, Path: path,
			Tags:     model.TagFields{Title: id},
			Cover:    cover, CoverMIME: "image/jpeg", HasCover: true,
		}
	}
	batchID := s.Record([]model.HistoryEntry{entry("t1", "/a.mp3"), entry("t2", "/b.mp3")}, "save", "")
	if batchID == 0 {
		t.Fatal("没有写入批次")
	}

	var blobs int
	if err := s.db.sql.QueryRow(`SELECT COUNT(*) FROM blobs`).Scan(&blobs); err != nil {
		t.Fatalf("统计 blob 失败: %v", err)
	}
	if blobs != 1 {
		t.Errorf("相同封面应只存一份，实际 %d 份", blobs)
	}

	var refcount int
	if err := s.db.sql.QueryRow(`SELECT refcount FROM blobs`).Scan(&refcount); err != nil {
		t.Fatalf("读取引用计数失败: %v", err)
	}
	if refcount != 2 {
		t.Errorf("引用计数应为 2，实际 %d", refcount)
	}

	if err := s.Delete(batchID); err != nil {
		t.Fatalf("删除批次失败: %v", err)
	}
	if err := s.db.sql.QueryRow(`SELECT COUNT(*) FROM blobs`).Scan(&blobs); err != nil {
		t.Fatalf("统计 blob 失败: %v", err)
	}
	if blobs != 0 {
		t.Errorf("批次删除后 blob 记录应清空，实际 %d", blobs)
	}
}

// TestStoreWithoutMedia 关掉封面与歌词后，快照只保留字段，
// 并用 captured=0 告诉还原流程"别动媒体"。
func TestStoreWithoutMedia(t *testing.T) {
	s := newTestStore(t)
	s.Configure(model.HistorySettings{LimitBytes: 0, StoreCover: false, StoreLyrics: false})

	batchID := s.Record([]model.HistoryEntry{{
		TrackID: "t1", Path: "/a.mp3",
		Tags:      model.TagFields{Title: "只存字段"},
		Cover:     []byte("cover"),
		HasCover:  true,
		Lyrics:    "歌词",
	}}, "save", "")
	if batchID == 0 {
		t.Fatal("没有写入批次")
	}

	items, err := s.Items(batchID)
	if err != nil {
		t.Fatalf("列出条目失败: %v", err)
	}
	if items[0].Captured {
		t.Error("关闭媒体快照后 captured 应为假")
	}
	if items[0].HasCover || items[0].HasLyrics {
		t.Error("关闭媒体快照后不应记录封面与歌词")
	}
}

// TestClearRemovesAll 清空后批次、条目、封面全部归零。
func TestClearRemovesAll(t *testing.T) {
	s := newTestStore(t)
	s.Record([]model.HistoryEntry{{
		TrackID: "t1", Path: "/a.mp3", Tags: model.TagFields{Title: "x"},
		Cover: []byte("c"), HasCover: true,
	}}, "save", "")

	if err := s.Clear(); err != nil {
		t.Fatalf("清空失败: %v", err)
	}

	stats := s.Stats()
	if stats.Batches != 0 || stats.Snapshots != 0 || stats.BlobBytes != 0 {
		t.Errorf("清空后仍有残留: %+v", stats)
	}
	if _, err := os.Stat(s.db.blobDir); err != nil {
		t.Errorf("封面目录应被重建: %v", err)
	}
}

// TestPruneOversize 超限时按最旧优先裁剪，至少留一条最新的。
func TestPruneOversize(t *testing.T) {
	s := newTestStore(t)
	// 上限设成 1 字节，任何写入都会触发裁剪。
	s.Configure(model.HistorySettings{LimitBytes: 1, StoreCover: true, StoreLyrics: true})

	big := bytes.Repeat([]byte("x"), 64*1024)
	first := s.Record([]model.HistoryEntry{{
		TrackID: "t1", Path: "/a.mp3", Tags: model.TagFields{Title: "第一条"},
		Cover: big, HasCover: true,
	}}, "save", "")
	second := s.Record([]model.HistoryEntry{{
		TrackID: "t2", Path: "/b.mp3", Tags: model.TagFields{Title: "第二条"},
	}}, "save", "")

	if first == 0 || second == 0 {
		t.Fatal("批次未写入")
	}

	list, total, err := s.List(0, 100)
	if err != nil {
		t.Fatalf("列出批次失败: %v", err)
	}
	if total == 0 {
		t.Fatal("裁剪把历史清空了，至少应保留最新一批")
	}
	// 最新的那条一定还在。
	found := false
	for _, b := range list {
		if b.ID == second {
			found = true
		}
	}
	if !found {
		t.Error("最新批次被裁掉了")
	}
}
