package history

import (
	"encoding/json"
	"os"
	"sync"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/platform/diskfree"
)

// Store 是历史的对外门面：负责加锁、把字节交给 blob 层、把文本塞进表。
//
// 所有方法对 nil 安全：历史是"锦上添花"的能力，数据库打不开时
// 保存流程必须照常进行，只是没有还原点。
type Store struct {
	db  *DB
	mu  sync.Mutex
	lim int64 // 容量上限（字节），超限时按最旧优先裁剪
	// storeCover / storeLyrics 跟随设置：关掉封面快照能让历史占用骤降，
	// 但还原时就真的恢复不出封面了，所以设置页要写清楚。
	storeCover  bool
	storeLyrics bool
}

// New 包装一个已打开的数据库。db 为 nil 时返回的 Store 所有方法都是空操作。
func New(db *DB) *Store {
	return &Store{db: db, storeCover: true, storeLyrics: true}
}

// Configure 应用设置里的历史策略。
func (s *Store) Configure(set model.HistorySettings) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lim = set.LimitBytes
	s.storeCover = set.StoreCover
	s.storeLyrics = set.StoreLyrics
}

// Enabled 表示历史功能是否可用（数据库打开成功）。
func (s *Store) Enabled() bool {
	return s != nil && s.db != nil
}

// Record 写入一批快照。op 取值 save / restore / import。
//
// 失败不返回错误给调用方：写历史失败绝不能让"保存"失败——
// 用户按了保存，最要紧的是把标签写进文件。
func (s *Store) Record(entries []model.HistoryEntry, op, note string) int64 {
	if s == nil || s.db == nil || len(entries) == 0 {
		return 0
	}

	// 写之前先看磁盘：历史是"锦上添花"，把用户的系统盘写满
	// 会让整个应用（甚至系统）出问题，这个代价远大于少一条还原点。
	if !s.spaceAvailable(entries) {
		s.logf("磁盘剩余空间不足，本次跳过历史快照", nil)
		return 0
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.sql.Begin()
	if err != nil {
		s.logf("开启历史事务失败", err)
		return 0
	}

	now := s.db.now().UnixMilli()
	res, err := tx.Exec(
		`INSERT INTO batches(created_at, op, note, count) VALUES(?, ?, ?, ?)`,
		now, op, note, len(entries),
	)
	if err != nil {
		_ = tx.Rollback()
		s.logf("写入历史批次失败", err)
		return 0
	}
	batchID, _ := res.LastInsertId()

	var hashes []string
	for _, e := range entries {
		tags, jerr := json.Marshal(e.Tags)
		if jerr != nil {
			tags = []byte("{}")
		}

		var hash, mime string
		var coverSize int
		if s.storeCover && e.HasCover && len(e.Cover) > 0 {
			h, berr := s.db.putBlob(tx, e.Cover)
			if berr != nil {
				// 单张封面存不下不影响整批：其余字段的历史仍然有价值。
				s.logf("封面入库失败", berr)
			} else {
				hash, mime, coverSize = h, e.CoverMIME, len(e.Cover)
				hashes = append(hashes, h)
			}
		}

		lyrics := ""
		if s.storeLyrics {
			lyrics = e.Lyrics
		}

		captured := boolInt(s.storeCover || s.storeLyrics)
		if _, err := tx.Exec(
			`INSERT INTO snapshots(batch_id, track_id, path, created_at, tags, has_cover, cover_hash, cover_mime, cover_size, lyrics, captured)
			 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			batchID, e.TrackID, e.Path, now, string(tags), boolInt(hash != ""), hash, mime, coverSize, lyrics, captured,
		); err != nil {
			// 回滚时已写入的 blob 引用也要退掉，否则 refcount 会永远涨。
			_ = tx.Rollback()
			s.pruneOrphanBlobs()
			s.logf("写入快照失败", err)
			return 0
		}
	}

	if err := tx.Commit(); err != nil {
		s.logf("提交历史事务失败", err)
		return 0
	}

	if s.lim > 0 {
		s.pruneLocked()
	}
	return batchID
}

// List 返回批次列表（新到旧），total 是批次总数。
func (s *Store) List(offset, limit int) ([]model.HistoryBatch, int, error) {
	if s == nil || s.db == nil {
		return []model.HistoryBatch{}, 0, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var total int
	if err := s.db.sql.QueryRow(`SELECT COUNT(*) FROM batches`).Scan(&total); err != nil {
		return nil, 0, model.WrapError(model.CodeInternal, "", "无法统计历史批次", err)
	}
	if limit <= 0 {
		limit = 50
	}

	rows, err := s.db.sql.Query(
		`SELECT b.id, b.created_at, b.op, b.note, b.count,
		        COALESCE((SELECT json_extract(tags, '$.title') FROM snapshots s WHERE s.batch_id = b.id ORDER BY s.id LIMIT 1), '')
		   FROM batches b
		  ORDER BY b.created_at DESC, b.id DESC
		  LIMIT ? OFFSET ?`, limit, offset,
	)
	if err != nil {
		return nil, 0, model.WrapError(model.CodeInternal, "", "无法读取历史批次", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]model.HistoryBatch, 0, limit)
	for rows.Next() {
		var b model.HistoryBatch
		if err := rows.Scan(&b.ID, &b.CreatedAt, &b.Op, &b.Note, &b.Count, &b.TrackHint); err != nil {
			return nil, 0, model.WrapError(model.CodeInternal, "", "无法解析历史批次", err)
		}
		out = append(out, b)
	}
	return out, total, nil
}

// Items 返回某个批次内的快照摘要。
func (s *Store) Items(batchID int64) ([]model.HistoryItem, error) {
	if s == nil || s.db == nil {
		return []model.HistoryItem{}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.sql.Query(
		`SELECT id, batch_id, path, tags, has_cover, cover_size, lyrics, captured
		   FROM snapshots WHERE batch_id = ? ORDER BY id`, batchID,
	)
	if err != nil {
		return nil, model.WrapError(model.CodeInternal, "", "无法读取历史条目", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]model.HistoryItem, 0, 16)
	for rows.Next() {
		var (
			item   model.HistoryItem
			tags   string
			lyrics string
		)
		if err := rows.Scan(&item.ID, &item.BatchID, &item.Path, &tags, &item.HasCover, &item.CoverSize, &lyrics, &item.Captured); err != nil {
			return nil, model.WrapError(model.CodeInternal, "", "无法解析历史条目", err)
		}
		_ = json.Unmarshal([]byte(tags), &item.Tags)
		item.HasLyrics = lyrics != ""
		item.LyricsLen = len(lyrics)
		if _, err := os.Stat(item.Path); err != nil {
			item.Missing = true
		}
		out = append(out, item)
	}
	return out, nil
}

// Restore 是"还原点"的原始内容，由上层决定怎么写回去。
type Restore struct {
	Item   model.HistoryItem
	Tags   model.TagFields
	Cover  []byte
	MIME   string
	Lyrics string
}

// Load 取出某个批次里全部快照的完整内容。
func (s *Store) Load(batchID int64) ([]Restore, error) {
	if s == nil || s.db == nil {
		return nil, model.NewError(model.CodeNotFound, "", "历史功能不可用")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.sql.Query(
		`SELECT s.id, s.batch_id, s.path, s.tags, s.has_cover, s.cover_hash, s.cover_mime, s.cover_size, s.lyrics, s.captured
		   FROM snapshots s WHERE s.batch_id = ? ORDER BY s.id`, batchID,
	)
	if err != nil {
		return nil, model.WrapError(model.CodeInternal, "", "无法读取历史条目", err)
	}

	type raw struct {
		item   model.HistoryItem
		tags   string
		hash   string
		mime   string
		lyrics string
	}
	var list []raw
	for rows.Next() {
		var r raw
		if err := rows.Scan(&r.item.ID, &r.item.BatchID, &r.item.Path, &r.tags,
			&r.item.HasCover, &r.hash, &r.mime, &r.item.CoverSize, &r.lyrics, &r.item.Captured); err != nil {
			_ = rows.Close()
			return nil, model.WrapError(model.CodeInternal, "", "无法解析历史条目", err)
		}
		list = append(list, r)
	}
	_ = rows.Close()

	out := make([]Restore, 0, len(list))
	for _, r := range list {
		item := r.item
		_ = json.Unmarshal([]byte(r.tags), &item.Tags)
		item.HasLyrics = r.lyrics != ""
		item.LyricsLen = len(r.lyrics)
		if _, err := os.Stat(item.Path); err != nil {
			item.Missing = true
		}

		cover, err := s.db.readBlob(r.hash)
		if err != nil {
			// 封面丢失不阻断整批还原：标签与歌词仍然是最有价值的。
			cover = nil
		}
		out = append(out, Restore{
			Item:   item,
			Tags:   item.Tags,
			Cover:  cover,
			MIME:   r.mime,
			Lyrics: r.lyrics,
		})
	}
	return out, nil
}

// Clear 清空全部历史。
func (s *Store) Clear() error {
	if s == nil || s.db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.db.sql.Exec(`DELETE FROM snapshots`); err != nil {
		return model.WrapError(model.CodeInternal, "", "无法清空历史条目", err)
	}
	if _, err := s.db.sql.Exec(`DELETE FROM batches`); err != nil {
		return model.WrapError(model.CodeInternal, "", "无法清空历史批次", err)
	}
	if _, err := s.db.sql.Exec(`DELETE FROM blobs`); err != nil {
		return model.WrapError(model.CodeInternal, "", "无法清空封面记录", err)
	}
	// 文件系统上的 blob 目录直接删掉再建：逐个删几万个文件比整目录删慢得多。
	_ = os.RemoveAll(s.db.blobDir)
	_ = os.MkdirAll(s.db.blobDir, 0o755)
	s.db.reclaim()
	return nil
}

// Stats 返回占用情况。
func (s *Store) Stats() model.HistoryStats {
	if s == nil || s.db == nil {
		return model.HistoryStats{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var st model.HistoryStats
	_ = s.db.sql.QueryRow(`SELECT COUNT(*) FROM batches`).Scan(&st.Batches)
	_ = s.db.sql.QueryRow(`SELECT COUNT(*) FROM snapshots`).Scan(&st.Snapshots)
	st.DBBytes = fileSize(s.db.Path()) + fileSize(s.db.Path()+"-wal")
	st.BlobBytes = s.db.blobBytes()
	st.TotalBytes = st.DBBytes + st.BlobBytes
	st.LimitBytes = s.lim
	return st
}

// Delete 删除单个批次。
func (s *Store) Delete(batchID int64) error {
	if s == nil || s.db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var hashes []string
	rows, err := s.db.sql.Query(`SELECT cover_hash FROM snapshots WHERE batch_id = ? AND cover_hash <> ''`, batchID)
	if err == nil {
		for rows.Next() {
			var h string
			if rows.Scan(&h) == nil {
				hashes = append(hashes, h)
			}
		}
		_ = rows.Close()
	}

	if _, err := s.db.sql.Exec(`DELETE FROM snapshots WHERE batch_id = ?`, batchID); err != nil {
		return model.WrapError(model.CodeInternal, "", "无法删除历史条目", err)
	}
	if _, err := s.db.sql.Exec(`DELETE FROM batches WHERE id = ?`, batchID); err != nil {
		return model.WrapError(model.CodeInternal, "", "无法删除历史批次", err)
	}
	s.db.releaseBlobs(hashes)
	s.db.reclaim()
	return nil
}

// pruneLocked 在超限时按最旧优先删批次，直到使用量降到上限的 90%。
//
// 留 10% 余量是为了避免"每次保存都触发一次裁剪"：
// 卡在上限边缘时逐条裁剪会让每次保存都变慢。
func (s *Store) pruneLocked() {
	total := fileSize(s.db.Path()) + s.db.blobBytes()
	if total <= s.lim {
		return
	}
	target := s.lim * 9 / 10
	if target < 1 {
		target = 1
	}

	for total > target {
		// 永远保留最新一批：刚保存就发现"历史里没有还原点"
		// 比占用超限更让人困惑，容量问题可以提示用户手动清理。
		var count int
		if err := s.db.sql.QueryRow(`SELECT COUNT(*) FROM batches`).Scan(&count); err != nil || count <= 1 {
			return
		}

		var oldest int64
		if err := s.db.sql.QueryRow(`SELECT id FROM batches ORDER BY created_at ASC, id ASC LIMIT 1`).Scan(&oldest); err != nil {
			return
		}
		var hashes []string
		rows, err := s.db.sql.Query(`SELECT cover_hash FROM snapshots WHERE batch_id = ? AND cover_hash <> ''`, oldest)
		if err == nil {
			for rows.Next() {
				var h string
				if rows.Scan(&h) == nil {
					hashes = append(hashes, h)
				}
			}
			_ = rows.Close()
		}
		if _, err := s.db.sql.Exec(`DELETE FROM snapshots WHERE batch_id = ?`, oldest); err != nil {
			return
		}
		if _, err := s.db.sql.Exec(`DELETE FROM batches WHERE id = ?`, oldest); err != nil {
			return
		}
		s.db.releaseBlobs(hashes)
		s.db.reclaim()
		total = fileSize(s.db.Path()) + s.db.blobBytes()
	}
	s.logf("历史超限，已按最旧优先裁剪", nil)
}

// pruneOrphanBlobs 清理 refcount 为 0 的残留记录。
// 事务回滚后 blob 引用会多算一次，靠这里兜底。
func (s *Store) pruneOrphanBlobs() {
	rows, err := s.db.sql.Query(`SELECT hash FROM blobs WHERE refcount <= 0`)
	if err != nil {
		return
	}
	var dead []string
	for rows.Next() {
		var h string
		if rows.Scan(&h) == nil {
			dead = append(dead, h)
		}
	}
	_ = rows.Close()
	for _, h := range dead {
		_, _ = s.db.sql.Exec(`DELETE FROM blobs WHERE hash = ?`, h)
		_ = os.Remove(s.db.blobPath(h))
	}
}

func (s *Store) logf(msg string, err error) {
	if s == nil || s.db == nil || s.db.logger == nil {
		return
	}
	if err != nil {
		s.db.logger.Warn("历史记录："+msg, "error", err)
		return
	}
	s.db.logger.Info("历史记录：" + msg)
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// spaceAvailable 判断是否有足够空间写入这批快照。
//
// 按"快照体积的两倍 + 64MB"做要求：SQLite 写 WAL 时会额外占用
// 与页数相当的空间，而且这一批写完之后用户还会继续保存。
func (s *Store) spaceAvailable(entries []model.HistoryEntry) bool {
	var need int64
	for _, e := range entries {
		if s.storeCover && e.HasCover {
			need += int64(len(e.Cover))
		}
		if s.storeLyrics {
			need += int64(len(e.Lyrics))
		}
	}
	if need == 0 {
		return true
	}
	need = need*2 + 64<<20

	free, err := diskfree.Free(s.db.dir)
	if err != nil {
		// 查不到就照常写：宁可写失败也不能因为"测不出空间"而不留历史。
		return true
	}
	return free > need
}

// Path 返回历史库文件位置；历史不可用时返回空串。
func (s *Store) Path() string {
	if s == nil || s.db == nil {
		return ""
	}
	return s.db.Path()
}

// Close 关闭底层数据库。历史不可用时是空操作。
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.db.Close()
	s.db = nil
	return err
}
