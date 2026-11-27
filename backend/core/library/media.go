package library

import (
	"encoding/base64"
	"sync"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/cover"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/tag"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// 封面缩略图的内存缓存。
//
// 为什么不落盘：封面是用户曲库的一部分内容，写到缓存目录既占空间
// 又有隐私顾虑；而且缩略图重新生成的成本只有几十毫秒。
// 用 path+mtime 作键，文件一变自然失效。
type thumbKey struct {
	path  string
	mtime int64
	size  int
}

var thumbCache = struct {
	sync.Mutex
	data  map[thumbKey]string
	order []thumbKey
}{data: map[thumbKey]string{}}

const thumbCacheLimit = 256

// Cover 读取内嵌封面并转成 Base64。
func (s *Store) Cover(id string) (*model.CoverData, error) {
	it := s.item(id)
	if it == nil {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}
	s.mu.RLock()
	path := it.path
	s.mu.RUnlock()

	c, err := tag.ReadCover(path)
	if err != nil {
		return nil, err
	}
	return &model.CoverData{
		MIME:   c.MIME,
		Base64: base64.StdEncoding.EncodeToString(c.Data),
		Width:  c.Width,
		Height: c.Height,
		Size:   len(c.Data),
		Type:   c.Type,
	}, nil
}

// Thumbnail 返回指定边长的缩略图。列表与编辑面板共用，
// 避免一屏几十行每次都解码几 MB 的原图。
func (s *Store) Thumbnail(id string, size int) (*model.CoverData, error) {
	it := s.item(id)
	if it == nil {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}
	s.mu.RLock()
	path := it.path
	mtime := it.mtime
	s.mu.RUnlock()

	if size <= 0 {
		size = 96
	}
	key := thumbKey{path: path, mtime: mtime, size: size}
	if data, ok := thumbGet(key); ok {
		return &model.CoverData{MIME: "image/jpeg", Base64: data, Size: len(data)}, nil
	}

	c, err := tag.ReadCover(path)
	if err != nil {
		return nil, err
	}
	res, err := cover.Compress(c.Data, cover.Options{
		MaxBytes:  256 << 10,
		MaxWidth:  size,
		MaxHeight: size,
	})
	if err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(res.Data)
	thumbPut(key, encoded)
	return &model.CoverData{
		MIME: res.MIME, Base64: encoded, Width: res.Width, Height: res.Height, Size: len(res.Data),
	}, nil
}

func thumbGet(k thumbKey) (string, bool) {
	thumbCache.Lock()
	defer thumbCache.Unlock()
	v, ok := thumbCache.data[k]
	return v, ok
}

func thumbPut(k thumbKey, v string) {
	thumbCache.Lock()
	defer thumbCache.Unlock()
	if _, exists := thumbCache.data[k]; !exists {
		if len(thumbCache.order) >= thumbCacheLimit {
			oldest := thumbCache.order[0]
			thumbCache.order = thumbCache.order[1:]
			delete(thumbCache.data, oldest)
		}
		thumbCache.order = append(thumbCache.order, k)
	}
	thumbCache.data[k] = v
}

// SetCover 写入封面。图片会先按三级约束压缩，再与标签字段一起写入，
// 因此只会重写一次文件。
func (s *Store) SetCover(id string, data []byte, opt cover.Options) (*model.TrackDetail, error) {
	it := s.item(id)
	if it == nil {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}
	if err := s.ensureTagsLoaded(it); err != nil {
		return nil, err
	}

	res, err := cover.Compress(data, opt)
	if err != nil {
		return nil, err
	}

	s.mu.RLock()
	path := it.path
	fields := it.tags
	s.mu.RUnlock()

	if err := tag.WriteAll(path, tag.Request{
		Fields: fields,
		Cover: &tag.CoverAction{
			Data: res.Data,
			MIME: res.MIME,
			Type: tag.DefaultCoverType,
		},
	}); err != nil {
		return nil, err
	}

	s.refreshAfterWrite(it, path)
	s.invalidateThumbs(path)
	return s.Detail(id)
}

// RemoveCover 删除前封面。保留其它类型（封底、艺人照），
// 这与"覆盖前封面"保持同一粒度。
func (s *Store) RemoveCover(id string) (*model.TrackDetail, error) {
	it := s.item(id)
	if it == nil {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}
	if err := s.ensureTagsLoaded(it); err != nil {
		return nil, err
	}

	s.mu.RLock()
	path := it.path
	fields := it.tags
	s.mu.RUnlock()

	if err := tag.WriteAll(path, tag.Request{
		Fields: fields,
		Cover:  &tag.CoverAction{Remove: true, Type: tag.DefaultCoverType},
	}); err != nil {
		return nil, err
	}

	s.refreshAfterWrite(it, path)
	s.invalidateThumbs(path)
	return s.Detail(id)
}

func (s *Store) invalidateThumbs(path string) {
	thumbCache.Lock()
	defer thumbCache.Unlock()
	kept := thumbCache.order[:0]
	for _, key := range thumbCache.order {
		if key.path == path {
			delete(thumbCache.data, key)
			continue
		}
		kept = append(kept, key)
	}
	thumbCache.order = kept
}

// Lyrics 读取内嵌歌词。
func (s *Store) Lyrics(id string) (*model.LyricsData, error) {
	it := s.item(id)
	if it == nil {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}
	s.mu.RLock()
	path := it.path
	s.mu.RUnlock()

	l, err := tag.ReadLyrics(path)
	if err != nil {
		return nil, err
	}
	return &model.LyricsData{Text: l.Text, Timed: l.Timed, Source: l.Source}, nil
}

// SetLyrics 写入歌词。text 为空串表示删除。
func (s *Store) SetLyrics(id, text string) (*model.TrackDetail, error) {
	it := s.item(id)
	if it == nil {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}
	if err := s.ensureTagsLoaded(it); err != nil {
		return nil, err
	}

	s.mu.RLock()
	path := it.path
	fields := it.tags
	s.mu.RUnlock()

	if err := tag.WriteAll(path, tag.Request{
		Fields: fields,
		Lyrics: &tag.LyricsUpdate{Text: text},
	}); err != nil {
		return nil, err
	}

	s.refreshAfterWrite(it, path)
	if s.logger != nil {
		s.logger.Debug("歌词已写入", "id", id, "chars", len(text))
	}
	return s.Detail(id)
}
