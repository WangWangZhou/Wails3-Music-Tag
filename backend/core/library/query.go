package library

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

const (
	defaultPageSize = 100
	maxPageSize     = 500
	maxSnapshots    = 6
)

// snapshot 是一次过滤 + 排序的结果集。
//
// 为什么需要它：后端做分页时，如果每页都重新过滤，用户在滚动过程中
// 保存了几个文件、或懒加载读了几个标签，结果集就会变，页码随之错位，
// 表现为"翻着翻着重复了、或者漏了"。冻结一份 ID 序列可以彻底避免这个问题。
type snapshot struct {
	token   string
	items   []*item
	keyword string
	format  string
	status  string
	dirty   string
	sortBy  model.SortField
	desc    bool
	created time.Time
}

func (sn *snapshot) matches(q model.ListQuery) bool {
	return sn.keyword == q.Keyword &&
		sn.format == q.Format &&
		sn.status == q.Status &&
		sn.dirty == q.Dirty &&
		sn.sortBy == normalizeSort(q.SortBy) &&
		sn.desc == q.Desc
}

// Query 返回一页数据。返回的 Token 应当被前端保存，并在后续翻页时原样带回。
func (s *Store) Query(q model.ListQuery) model.ListResult {
	limit := q.Limit
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	q.SortBy = string(normalizeSort(q.SortBy))

	s.mu.Lock()
	defer s.mu.Unlock()

	sn, ok := s.snaps[q.Token]
	if !ok || !sn.matches(q) {
		sn = s.buildSnapshotLocked(q)
	}

	total := len(sn.items)
	items := make([]model.Track, 0, limit)
	if offset < total {
		end := offset + limit
		if end > total {
			end = total
		}
		for _, it := range sn.items[offset:end] {
			items = append(items, it.view())
		}
	}

	return model.ListResult{
		Token:      sn.token,
		Total:      total,
		Offset:     offset,
		Limit:      limit,
		Items:      items,
		DirtyCount: s.dirtyCountLocked(),
		AllProbed:  s.pendingLocked() == 0,
	}
}

func (s *Store) buildSnapshotLocked(q model.ListQuery) *snapshot {
	field := normalizeSort(q.SortBy)
	filtered := make([]*item, 0, len(s.items))
	for _, it := range s.items {
		if !matchKeyword(it, q.Keyword) {
			continue
		}
		if q.Format != "" && string(it.format) != q.Format {
			continue
		}
		if q.Status != "" && string(it.status) != q.Status {
			continue
		}
		if q.Dirty == "only" && !it.dirty {
			continue
		}
		filtered = append(filtered, it)
	}
	sortItems(filtered, field, q.Desc)

	sn := &snapshot{
		token:   fmt.Sprintf("s%d", time.Now().UnixNano()),
		items:   filtered,
		keyword: q.Keyword,
		format:  q.Format,
		status:  q.Status,
		dirty:   q.Dirty,
		sortBy:  field,
		desc:    q.Desc,
		created: time.Now(),
	}

	// 容量上限按创建顺序淘汰最旧的一份，避免用户反复改筛选条件时内存只增不减。
	if len(s.snapSeq) >= maxSnapshots {
		oldest := s.snapSeq[0]
		delete(s.snaps, oldest)
		s.snapSeq = s.snapSeq[1:]
	}
	s.snaps[sn.token] = sn
	s.snapSeq = append(s.snapSeq, sn.token)
	return sn
}

func (s *Store) dirtyCountLocked() int {
	n := 0
	for _, it := range s.items {
		if it.dirty {
			n++
		}
	}
	return n
}

func (s *Store) pendingLocked() int {
	n := 0
	for _, it := range s.items {
		if !it.props.Probed {
			n++
		}
	}
	return n
}

func normalizeSort(v string) model.SortField {
	// 表格列与排序字段共用同一份白名单：界面上能点的列后端一定认识。
	if model.ValidColumn(v) {
		return model.SortField(v)
	}
	return model.SortFileName
}

func matchKeyword(it *item, keyword string) bool {
	kw := strings.TrimSpace(keyword)
	if kw == "" {
		return true
	}
	kw = strings.ToLower(kw)
	return strings.Contains(strings.ToLower(it.name), kw) ||
		strings.Contains(strings.ToLower(it.tags.Title), kw) ||
		strings.Contains(strings.ToLower(it.tags.Artist), kw) ||
		strings.Contains(strings.ToLower(it.tags.Album), kw)
}

// sortItems 按字段排序。属性相关字段的特殊之处在于：
// 未探测的条目一律排在最后，无论升序降序。
// 否则用户点"按时长升序"会看到一屏 0 秒的条目排在前面，像是数据坏了。
func sortItems(items []*item, field model.SortField, desc bool) {
	probeField := field.RequiresProbe()
	tagField := field.RequiresTags()

	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]

		if probeField && a.props.Probed != b.props.Probed {
			return a.props.Probed
		}
		// 标签未读的行排在最后，无论升降序；
		// 否则用户点"按年份排序"会看到一堆空值在最前面。
		if tagField && a.tagsRead != b.tagsRead {
			return a.tagsRead
		}

		v := compareField(a, b, field)
		if desc {
			v = -v
		}
		if v != 0 {
			return v < 0
		}
		return strings.ToLower(a.name) < strings.ToLower(b.name)
	})
}

func compareField(a, b *item, field model.SortField) int {
	switch field {
	case model.SortSize:
		return cmpInt64(a.size, b.size)
	case model.SortModTime:
		return cmpInt64(a.mtime, b.mtime)
	case model.SortDuration:
		return cmpFloat(a.props.Duration, b.props.Duration)
	case model.SortBitrate:
		return cmpInt(a.props.Bitrate, b.props.Bitrate)
	case model.SortSampleRate:
		return cmpInt(a.props.SampleRate, b.props.SampleRate)
	case model.SortFormat:
		return strings.Compare(string(a.format), string(b.format))
	case model.SortTitle:
		return strings.Compare(strings.ToLower(displayTitle(a)), strings.ToLower(displayTitle(b)))
	case model.SortArtist:
		return strings.Compare(strings.ToLower(a.tags.Artist), strings.ToLower(b.tags.Artist))
	case model.SortAlbum:
		return strings.Compare(strings.ToLower(a.tags.Album), strings.ToLower(b.tags.Album))
	case model.SortDir:
		return strings.Compare(strings.ToLower(a.dir), strings.ToLower(b.dir))
	case model.SortAlbumArtist:
		return strings.Compare(strings.ToLower(a.tags.AlbumArtist), strings.ToLower(b.tags.AlbumArtist))
	case model.SortComposer:
		return strings.Compare(strings.ToLower(a.tags.Composer), strings.ToLower(b.tags.Composer))
	case model.SortLyricist:
		return strings.Compare(strings.ToLower(a.tags.Lyricist), strings.ToLower(b.tags.Lyricist))
	case model.SortGenre:
		return strings.Compare(strings.ToLower(a.tags.Genre), strings.ToLower(b.tags.Genre))
	case model.SortComment:
		return strings.Compare(strings.ToLower(a.tags.Comment), strings.ToLower(b.tags.Comment))
	case model.SortYear:
		return cmpInt(a.tags.Year, b.tags.Year)
	case model.SortTrackNumber:
		return cmpInt(a.tags.TrackNumber, b.tags.TrackNumber)
	case model.SortCover:
		return cmpBool(effectiveCover(a), effectiveCover(b))
	case model.SortLyrics:
		return cmpBool(effectiveLyrics(a), effectiveLyrics(b))
	case model.SortBitDepth:
		return cmpInt(a.props.BitDepth, b.props.BitDepth)
	case model.SortChannels:
		return cmpInt(a.props.Channels, b.props.Channels)
	case model.SortStatus:
		return strings.Compare(string(a.status), string(b.status))
	}
	return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
}

// displayTitle 与列表展示保持同一口径：有标题用标题，没有就用文件名。
// 排序口径和显示口径不一致，是"看起来没排序"的常见原因。
func displayTitle(it *item) string {
	if it.tags.Title != "" {
		return it.tags.Title
	}
	return it.name
}

func effectiveCover(it *item) bool {
	return it.hasCover || it.pendingCover != nil
}

func effectiveLyrics(it *item) bool {
	return it.hasLyrics || it.pendingLyric != nil
}

// 有内容的排在前面，所以 true < false。
func cmpBool(a, b bool) int {
	switch {
	case a && !b:
		return -1
	case !a && b:
		return 1
	}
	return 0
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
