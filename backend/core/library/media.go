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

// Cover 读取内嵌封面并转成 Base64。存在暂存封面时优先返回暂存值，
// 否则用户换了图却还看到旧图，会以为操作失败。
func (s *Store) Cover(id string) (*model.CoverData, error) {
	it := s.item(id)
	if it == nil {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}

	s.mu.RLock()
	pending := it.pendingCover
	width, height := it.pendingCoverW, it.pendingCoverH
	path := it.path
	s.mu.RUnlock()

	if pending != nil {
		if pending.Remove || len(pending.Data) == 0 {
			return nil, model.NewError(model.CodeNotFound, path, "封面已标记为移除，保存后生效")
		}
		return &model.CoverData{
			MIME:   pending.MIME,
			Base64: base64.StdEncoding.EncodeToString(pending.Data),
			Width:  width,
			Height: height,
			Size:   len(pending.Data),
			Type:   pending.Type,
			Staged: true,
		}, nil
	}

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

	if size <= 0 {
		size = 96
	}

	s.mu.RLock()
	pending := it.pendingCover
	path := it.path
	mtime := it.mtime
	s.mu.RUnlock()

	// 暂存封面直接从原图压缩略图：此时磁盘上还是旧图，
	// 走缓存会把旧图缓存下来，保存后缩略图仍然显示旧的。
	if pending != nil {
		if pending.Remove || len(pending.Data) == 0 {
			return nil, model.NewError(model.CodeNotFound, path, "封面已标记为移除")
		}
		res, err := cover.Compress(pending.Data, cover.Options{
			MaxBytes:  256 << 10,
			MaxWidth:  size,
			MaxHeight: size,
		})
		if err != nil {
			return nil, err
		}
		return &model.CoverData{
			MIME:   res.MIME,
			Base64: base64.StdEncoding.EncodeToString(res.Data),
			Width:  res.Width,
			Height: res.Height,
			Size:   len(res.Data),
			Staged: true,
		}, nil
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

// StageCover 暂存封面，不写盘。
//
// 图片在这里就按三级约束压好，保存时不必再解码一次，
// 用户在预览里看到的也就是最终会写进文件的字节。
func (s *Store) StageCover(id string, data []byte, opt cover.Options) (*model.StageResult, error) {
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

	s.mu.Lock()
	it.pendingCover = &tag.CoverAction{
		Data: res.Data,
		MIME: res.MIME,
		Type: tag.DefaultCoverType,
	}
	it.pendingCoverW, it.pendingCoverH = res.Width, res.Height
	it.refreshDirty()
	track := it.view()
	s.mu.Unlock()

	return &model.StageResult{
		Track: track,
		Cover: &model.CoverData{
			MIME:   res.MIME,
			Base64: base64.StdEncoding.EncodeToString(res.Data),
			Width:  res.Width,
			Height: res.Height,
			Size:   len(res.Data),
			Type:   tag.DefaultCoverType,
			Staged: true,
		},
		Dirty: true,
	}, nil
}

// StageRemoveCover 暂存"移除前封面"。只删主要封面，
// 保留封底与艺人照，与"覆盖前封面"保持同一粒度。
func (s *Store) StageRemoveCover(id string) (*model.StageResult, error) {
	it := s.item(id)
	if it == nil {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}
	if err := s.ensureTagsLoaded(it); err != nil {
		return nil, err
	}

	s.mu.Lock()
	it.pendingCover = &tag.CoverAction{Remove: true, Type: tag.DefaultCoverType}
	it.pendingCoverW, it.pendingCoverH = 0, 0
	it.refreshDirty()
	track := it.view()
	s.mu.Unlock()

	return &model.StageResult{Track: track, Dirty: true}, nil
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

// Lyrics 读取内嵌歌词。暂存歌词优先。
func (s *Store) Lyrics(id string) (*model.LyricsData, error) {
	it := s.item(id)
	if it == nil {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}

	s.mu.RLock()
	pending := it.pendingLyric
	path := it.path
	s.mu.RUnlock()

	if pending != nil {
		return &model.LyricsData{
			Text:   *pending,
			Timed:  tag.LooksTimed(*pending),
			Source: "staged",
			Staged: true,
		}, nil
	}

	l, err := tag.ReadLyrics(path)
	if err != nil {
		return nil, err
	}
	return &model.LyricsData{Text: l.Text, Timed: l.Timed, Source: l.Source}, nil
}

// StageLyrics 暂存歌词，不写盘。text 为空串表示保存时删除内嵌歌词。
func (s *Store) StageLyrics(id, text string) (*model.StageResult, error) {
	it := s.item(id)
	if it == nil {
		return nil, model.NewError(model.CodeNotFound, id, "曲目已不在列表中")
	}
	if err := s.ensureTagsLoaded(it); err != nil {
		return nil, err
	}

	s.mu.Lock()
	// 复制一份再取地址：调用方可能复用同一个缓冲区（例如拼接循环），
	// 不复制会让暂存内容在保存前被悄悄改掉。
	value := text
	it.pendingLyric = &value
	it.refreshDirty()
	track := it.view()
	s.mu.Unlock()

	return &model.StageResult{
		Track:  track,
		Lyrics: &model.LyricsData{Text: text, Timed: tag.LooksTimed(text), Source: "staged", Staged: true},
		Dirty:  true,
	}, nil
}
