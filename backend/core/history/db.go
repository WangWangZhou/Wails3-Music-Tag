// Package history 用 SQLite 保存"写盘之前的样子"，供用户按批次还原。
//
// 三条设计约束：
//  1. 快照只在**真正写盘前**捕获，没保存的改动不占空间；
//  2. 封面按内容寻址单独存文件（blobs），同一张图重复保存只占一份；
//  3. 清理用增量回收（PRAGMA auto_vacuum=INCREMENTAL + incremental_vacuum），
//     不用 VACUUM：VACUUM 会把整个库重写一遍，100GB 的历史会卡住应用。
package history

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // 纯 Go 实现，Android 上无法依赖 cgo

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// schema 是建表语句。auto_vacuum 必须在建表前设置，之后改需要 VACUUM，
// 所以放在同一批 PRAGMA 里先执行。
const schema = `
PRAGMA journal_mode = WAL;
PRAGMA synchronous = NORMAL;
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS batches (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at INTEGER NOT NULL,
    op         TEXT    NOT NULL,
    note       TEXT    NOT NULL DEFAULT '',
    count      INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS snapshots (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    batch_id   INTEGER NOT NULL REFERENCES batches(id) ON DELETE CASCADE,
    track_id   TEXT    NOT NULL,
    path       TEXT    NOT NULL,
    created_at INTEGER NOT NULL,
    tags       TEXT    NOT NULL DEFAULT '',
    has_cover  INTEGER NOT NULL DEFAULT 0,
    cover_hash TEXT    NOT NULL DEFAULT '',
    cover_mime TEXT    NOT NULL DEFAULT '',
    cover_size INTEGER NOT NULL DEFAULT 0,
    lyrics     TEXT    NOT NULL DEFAULT '',
    -- captured=0 表示这一条没存封面/歌词（设置里关掉了）。
    -- 没有这个标记时，还原会把"没记录"误判成"当时没有"，从而删掉封面。
    captured   INTEGER NOT NULL DEFAULT 1
);

CREATE INDEX IF NOT EXISTS idx_snapshots_batch ON snapshots(batch_id);
CREATE INDEX IF NOT EXISTS idx_snapshots_time  ON snapshots(created_at DESC);

CREATE TABLE IF NOT EXISTS blobs (
    hash       TEXT PRIMARY KEY,
    size       INTEGER NOT NULL,
    refcount   INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL
);
`

// DB 是历史库的句柄。所有方法都假定调用方已串行化（Store 持锁）。
type DB struct {
	sql     *sql.DB
	dir     string
	blobDir string
	logger  *slog.Logger
	now     func() time.Time
}

// Open 打开（或创建）历史库。dir 下会有 history.db 与 blobs/ 两个条目。
func Open(dir string, logger *slog.Logger) (*DB, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, model.WrapError(model.CodePermission, dir, "无法创建历史目录", err)
	}

	path := filepath.Join(dir, "history.db")
	// auto_vacuum 只有在库为空时才生效：先按普通连接建库并设置，
	// 之后打开时该设置会被持久化在文件头里。
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", filepath.ToSlash(path))
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, model.WrapError(model.CodeInternal, path, "无法打开历史库", err)
	}
	// 单连接：历史写入是低频操作，避免并发写导致的 SQLITE_BUSY，
	// 也避免 modernc 驱动在多连接下的锁竞争。
	conn.SetMaxOpenConns(1)

	db := &DB{
		sql:     conn,
		dir:     dir,
		blobDir: filepath.Join(dir, "blobs"),
		logger:  logger,
		now:     time.Now,
	}

	if _, err := conn.Exec("PRAGMA auto_vacuum = INCREMENTAL"); err != nil {
		_ = conn.Close()
		return nil, model.WrapError(model.CodeInternal, path, "无法设置自动回收模式", err)
	}
	if _, err := conn.Exec(schema); err != nil {
		_ = conn.Close()
		return nil, model.WrapError(model.CodeInternal, path, "无法初始化历史表", err)
	}
	if err := os.MkdirAll(db.blobDir, 0o755); err != nil {
		_ = conn.Close()
		return nil, model.WrapError(model.CodePermission, db.blobDir, "无法创建封面存储目录", err)
	}
	return db, nil
}

// Close 关闭数据库。
func (d *DB) Close() error {
	if d == nil || d.sql == nil {
		return nil
	}
	// WAL 在关闭时会自动检查点；这里显式 truncate 一次，
	// 避免 -wal 文件长期占着磁盘却不出现在统计里。
	_, _ = d.sql.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return d.sql.Close()
}

// Path 返回数据库文件位置，历史页要展示给用户。
func (d *DB) Path() string {
	if d == nil {
		return ""
	}
	return filepath.Join(d.dir, "history.db")
}

// Dir 返回历史数据目录。
func (d *DB) Dir() string {
	if d == nil {
		return ""
	}
	return d.dir
}

// fileSize 返回文件大小，不存在时返回 0。
func fileSize(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return 0
		}
		return 0
	}
	return fi.Size()
}

// reclaim 把空闲页还给文件系统。
//
// 用 incremental_vacuum 而不是 VACUUM：后者要重写整个数据库文件，
// 一个 100GB 的历史库会让界面冻结几分钟且期间占用翻倍。
// 代价是空间回收是渐进的，删除后文件不会立刻缩小到最小。
func (d *DB) reclaim() {
	if d == nil || d.sql == nil {
		return
	}
	_, _ = d.sql.Exec("PRAGMA incremental_vacuum")
}
