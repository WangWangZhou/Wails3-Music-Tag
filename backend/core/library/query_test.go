package library

import (
	"testing"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/tag"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// 标签列排序必须把未读的行放最后，否则用户看到的是一堆空行在最前面。
func TestSortByTagFieldKeepsUnreadLast(t *testing.T) {
	items := []*item{
		{id: "c", name: "c.mp3", tagsRead: false},
		{id: "b", name: "b.mp3", tagsRead: true, tags: model.TagFields{Title: "Beta", Year: 2020}},
		{id: "a", name: "a.mp3", tagsRead: true, tags: model.TagFields{Title: "Alpha", Year: 2019}},
	}

	sortItems(items, model.SortTitle, false)
	if items[0].id != "a" || items[1].id != "b" || items[2].id != "c" {
		t.Fatalf("标题排序异常: %s %s %s", items[0].id, items[1].id, items[2].id)
	}

	sortItems(items, model.SortYear, true)
	if items[0].id != "b" || items[1].id != "a" || items[2].id != "c" {
		t.Fatalf("年份倒序异常: %s %s %s", items[0].id, items[1].id, items[2].id)
	}
}

// 封面/歌词列排序：有内容的排前面，未读的排最后。
func TestSortByMediaPresence(t *testing.T) {
	items := []*item{
		{id: "none", name: "none.mp3", tagsRead: true},
		{id: "cover", name: "cover.mp3", tagsRead: true, hasCover: true},
		{id: "unread", name: "unread.mp3", tagsRead: false, pendingCover: &tag.CoverAction{}},
	}

	sortItems(items, model.SortCover, false)
	if items[0].id != "cover" {
		t.Fatalf("有封面的应排前面: %s", items[0].id)
	}
	if items[2].id != "unread" {
		t.Fatalf("未读的应排最后: %s", items[2].id)
	}
}

// view 必须把标签投影带出来，否则表格上看得到列却永远显示空。
func TestViewIncludesTagProjections(t *testing.T) {
	it := &item{
		id: "x", name: "x.mp3", tagsRead: true, hasCover: true, hasLyrics: true,
		tags: model.TagFields{
			Title: "标题", AlbumArtist: "合辑", Composer: "作曲", Lyricist: "作词",
			Genre: "流行", Comment: "备注", Year: 2024, TrackNumber: 3,
		},
	}
	v := it.view()
	if v.AlbumArtist != "合辑" || v.Lyricist != "作词" || v.Year != 2024 || v.TrackNumber != 3 {
		t.Fatalf("标签投影缺失: %+v", v)
	}
	if !v.HasCover || !v.HasLyrics {
		t.Fatal("封面与歌词标记缺失")
	}
}
