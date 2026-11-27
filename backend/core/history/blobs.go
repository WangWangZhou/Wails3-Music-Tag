package history

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// putBlob 写入封面字节并返回内容哈希。
//
// 内容寻址的意义：一张专辑封面会用在十几首歌上，逐首存一份会让
// 历史容量以"曲目数 × 封面大小"的速度消耗，100GB 也撑不了太久。
// 用哈希之后重复内容只占一份，refcount 记录还有多少快照引用它。
// 注意第一个参数是事务而不是 d.sql：Record 在单连接上开了事务，
// 事务持有唯一连接时再走 d.sql 会永远等不到连接（自锁死）。
func (d *DB) putBlob(tx *sql.Tx, data []byte) (string, error) {
	if len(data) == 0 {
		return "", nil
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])

	path := d.blobPath(hash)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", model.WrapError(model.CodePermission, path, "无法创建封面目录", err)
		}
		// 先写临时文件再改名：写一半断电时不会留下"哈希正确但内容截断"的文件，
		// 而这种文件在还原时会静默产生一张坏图。
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			return "", model.WrapError(model.CodePermission, path, "无法写入封面", err)
		}
		if err := os.Rename(tmp, path); err != nil {
			_ = os.Remove(tmp)
			return "", model.WrapError(model.CodePermission, path, "无法保存封面", err)
		}
	}

	_, err := tx.Exec(
		`INSERT INTO blobs(hash, size, refcount, created_at) VALUES(?, ?, 1, ?)
		 ON CONFLICT(hash) DO UPDATE SET refcount = refcount + 1`,
		hash, len(data), d.now().UnixMilli(),
	)
	if err != nil {
		return "", model.WrapError(model.CodeInternal, hash, "无法记录封面引用", err)
	}
	return hash, nil
}

// readBlob 按哈希读取封面。文件被外部删掉时返回 not found，
// 而不是把空字节当成"这张封面本来是空的"。
func (d *DB) readBlob(hash string) ([]byte, error) {
	if hash == "" {
		return nil, nil
	}
	data, err := os.ReadFile(d.blobPath(hash))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, model.NewError(model.CodeNotFound, hash, "封面文件已丢失").
				WithHint("可以清理这段历史，或改用其他批次还原")
		}
		return nil, model.WrapError(model.CodePermission, hash, "无法读取封面", err)
	}
	return data, nil
}

// releaseBlobs 递减引用计数，归零时删除文件与记录。
func (d *DB) releaseBlobs(hashes []string) {
	for _, hash := range hashes {
		if hash == "" {
			continue
		}
		if _, err := d.sql.Exec(`UPDATE blobs SET refcount = refcount - 1 WHERE hash = ?`, hash); err != nil {
			continue
		}
		var refcount int
		if err := d.sql.QueryRow(`SELECT refcount FROM blobs WHERE hash = ?`, hash).Scan(&refcount); err != nil {
			continue
		}
		if refcount > 0 {
			continue
		}
		if _, err := d.sql.Exec(`DELETE FROM blobs WHERE hash = ?`, hash); err != nil {
			continue
		}
		_ = os.Remove(d.blobPath(hash))
	}
}

func (d *DB) blobPath(hash string) string {
	if len(hash) < 2 {
		return filepath.Join(d.blobDir, hash)
	}
	// 两级分片：单目录几十万文件会让某些文件系统（尤其 Windows）明显变慢。
	return filepath.Join(d.blobDir, hash[:2], hash+".bin")
}

// blobBytes 统计封面目录的实际占用。
func (d *DB) blobBytes() int64 {
	var total int64
	_ = filepath.Walk(d.blobDir, func(_ string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total
}
