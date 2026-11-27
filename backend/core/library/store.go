package library

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/audio"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/tag"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// item 是曲目的内部表示。
// 与 model.Track 分开是为了把"是否已读标签""是否脏"这类状态留在 core，
// 而不是让前端能直接改。
type item struct {
	id      string
	path    string
	dir     string
	name    string
	size    int64
	mtime   int64
	format  model.AudioFormat
	status  model.TrackStatus
	errCode string
	errMsg  string
	props   model.AudioProps
	tags    model.TagFields
	// base 是磁盘上的原始标签，用来精确判断"脏"：
	// 用户改了又改回去，dirty 必须自动变回 false，否则他会以为还有未保存修改。
	base     model.TagFields
	tagsRead bool
	dirty    bool

	// pendingCover / pendingLyrics 是尚未落盘的封面与歌词。
	//
	// 它们是"匹配应用只改内存"的前提：如果换封面立即写盘，
	// 批量应用的 100 首歌就会产生 100 次整文件重写和 100 条历史记录，
	// 而且字段还在内存里、封面已经进了文件，中断后无法整体撤销。
	pendingCover  *tag.CoverAction
	pendingCoverW int
	pendingCoverH int
	pendingLyric  *string

	// 封面与歌词的存在标记只在标签读取时确定，
	// 让"按这两列排序"能直接使用，不必逐行再开一次文件。
	hasCover  bool
	hasLyrics bool
}

// refreshDirty 统一计算脏标记。
//
// 三个来源任一存在即为脏：标签字段与磁盘不同、有待写封面、有待写歌词。
// 集中在一处算，避免出现"换了封面但保存按钮仍灰着"这类状态不一致。
func (it *item) refreshDirty() {
	it.dirty = it.tags != it.base || it.pendingCover != nil || it.pendingLyric != nil
}

// clearPending 丢弃未落盘的封面与歌词，回到磁盘状态。
func (it *item) clearPending() {
	it.pendingCover = nil
	it.pendingLyric = nil
}

// view 投影成前端 DTO。标签未读取时 Title/Artist/Album 保持空串，
// 由前端回落到文件名，绝不用文件名伪造标签值。
func (it *item) view() model.Track {
	return model.Track{
		ID:          it.id,
		Path:        it.path,
		Dir:         it.dir,
		FileName:    it.name,
		Title:       it.tags.Title,
		Artist:      it.tags.Artist,
		Album:       it.tags.Album,
		AlbumArtist: it.tags.AlbumArtist,
		Composer:    it.tags.Composer,
		Lyricist:    it.tags.Lyricist,
		Genre:       it.tags.Genre,
		Comment:     it.tags.Comment,
		Year:        it.tags.Year,
		TrackNumber: it.tags.TrackNumber,
		HasCover:    it.hasCover || it.pendingCover != nil,
		HasLyrics:   it.hasLyrics || it.pendingLyric != nil,
		Format:      it.format,
		Size:        it.size,
		ModTime:     it.mtime,
		Status:      it.status,
		ErrCode:     it.errCode,
		ErrMsg:      it.errMsg,
		Props:       it.props,
		TagsRead:    it.tagsRead,
		Dirty:       it.dirty,
	}
}

// Store 是进程内的曲库。所有方法可并发调用。
type Store struct {
	mu      sync.RWMutex
	items   []*item
	byPath  map[string]*item
	byID    map[string]*item
	seq     uint64
	cache   *ProbeCache
	logger  *slog.Logger
	snaps   map[string]*snapshot
	snapSeq []string

	// recorder 在写盘前接收"原样"，用于历史还原。
	// 为 nil 时整套快照逻辑都不执行，连一次额外的文件解析都不会发生。
	recMu    sync.RWMutex
	recorder Recorder

	// probeMu 保证同一时刻只有一次全量补探测，避免用户连点排序时并行跑十遍。
	probeMu sync.Mutex
	// detailMu 串行化单条详情读取，防止同一行被快速来回点选时重复解析。
	detailMu sync.Mutex
}

func NewStore(cachePath string, logger *slog.Logger) *Store {
	return &Store{
		byPath: make(map[string]*item),
		byID:   make(map[string]*item),
		cache:  LoadProbeCache(cachePath),
		logger: logger,
		snaps:  make(map[string]*snapshot),
	}
}

// Recorder 在写盘前接收"原样"快照。
//
// 用接口而不是直接依赖 history 包：library 是最底层，让它反过来
// 依赖 history（进而依赖 SQLite）会让"不装历史也要能编辑"变成空话。
type Recorder interface {
	Record(entries []model.HistoryEntry, op, note string) int64
}

// SetRecorder 注入历史记录器。传 nil 表示关闭快照。
func (s *Store) SetRecorder(r Recorder) {
	s.recMu.Lock()
	s.recorder = r
	s.recMu.Unlock()
}

func (s *Store) rec() Recorder {
	s.recMu.RLock()
	defer s.recMu.RUnlock()
	return s.recorder
}

// FindByPath 按路径找曲目，供历史还原使用：
// 历史里存的是路径，而路径可能被重命名过，找不到时要如实报告。
func (s *Store) FindByPath(path string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	it, ok := s.byPath[pathKey(path)]
	if !ok {
		return "", false
	}
	return it.id, true
}

// pathKey 统一路径比较口径。Windows 文件系统大小写不敏感，
// 同一首歌可能以两种大小写出现在曲库里，必须归一到同一个键。
func pathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}

// Add 把单个文件纳入曲库。已存在则返回 false，不重复添加。
// 返回的 error 只表示"文件不可读"，此时条目仍会以 failed 状态入列，
// 让用户看到问题文件而不是神秘消失。
func (s *Store) Add(path string) (model.Track, bool, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return model.Track{}, false, err
	}
	if fi.IsDir() {
		return model.Track{}, false, nil
	}

	key := pathKey(path)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.byPath[key]; ok {
		return model.Track{}, false, nil
	}
	return s.addLocked(path, key, fi)
}

func (s *Store) addLocked(path, key string, fi os.FileInfo) (model.Track, bool, error) {
	s.seq++
	it := &item{
		id:     fmt.Sprintf("t%06d", s.seq),
		path:   path,
		dir:    filepath.Dir(path),
		name:   filepath.Base(path),
		size:   fi.Size(),
		mtime:  fi.ModTime().UnixMilli(),
		status: model.StatusUnread,
	}

	// 扫描阶段只做魔数嗅探，这是"快速探测"的全部内容：
	// 一次 open + 读 16 字节，一万个文件也只有几秒。
	format, err := audio.Sniff(path)
	if err != nil {
		it.format = model.FormatUnknown
		it.status = model.StatusFailed
		it.errCode = model.CodeUnsupportedFormat
		it.errMsg = "无法识别的音频格式"
	} else {
		it.format = format
	}

	// 命中缓存就直接带上属性，跳过稍后的补探测。
	// 这是"排序触发全量探测"在第二次使用时立刻完成的原因。
	if props, ok := s.cache.Get(key, it.size, it.mtime); ok && err == nil {
		it.props = props
		it.status = model.StatusReady
	}

	s.items = append(s.items, it)
	s.byPath[key] = it
	s.byID[it.id] = it
	s.invalidateSnapshotsLocked()

	return it.view(), true, nil
}

func (s *Store) Get(id string) (model.Track, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	it, ok := s.byID[id]
	if !ok {
		return model.Track{}, false
	}
	return it.view(), true
}

func (s *Store) item(id string) *item {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.byID[id]
}

// Remove 只把条目移出曲库，不删除磁盘文件。
func (s *Store) Remove(ids []string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	drop := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		drop[id] = struct{}{}
	}
	kept := s.items[:0]
	removed := 0
	for _, it := range s.items {
		if _, ok := drop[it.id]; ok {
			delete(s.byID, it.id)
			delete(s.byPath, pathKey(it.path))
			removed++
			continue
		}
		kept = append(kept, it)
	}
	s.items = kept
	s.invalidateSnapshotsLocked()
	return removed
}

func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = nil
	s.byPath = make(map[string]*item)
	s.byID = make(map[string]*item)
	s.invalidateSnapshotsLocked()
}

func (s *Store) Stats() model.LibraryStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var st model.LibraryStats
	st.Total = len(s.items)
	for _, it := range s.items {
		if it.props.Probed {
			st.Probed++
		}
		if it.dirty {
			st.DirtyCount++
		}
		if it.status == model.StatusFailed {
			st.Failed++
		}
	}
	return st
}

// PendingProbe 返回尚未解析属性的条目数量。
func (s *Store) PendingProbe() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := 0
	for _, it := range s.items {
		if !it.props.Probed {
			n++
		}
	}
	return n
}

func (s *Store) invalidateSnapshotsLocked() {
	s.snaps = make(map[string]*snapshot)
	s.snapSeq = nil
}

// Close 落盘属性缓存。由 main 在 app.Run 返回后调用。
func (s *Store) Close() error {
	return s.cache.Save()
}
