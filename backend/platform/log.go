package platform

import (
	"log/slog"
	"os"
	"sync"
)

// maxLogBytes 是单个日志文件的上限，超出后滚动为 .1 备份。
// 只保留一份备份，避免长期运行无限增长。
const maxLogBytes = 5 << 20

// rotatingWriter 是按大小滚动的文件写入器。
type rotatingWriter struct {
	mu   sync.Mutex
	path string
	file *os.File
}

func newRotatingWriter(path string) (*rotatingWriter, error) {
	w := &rotatingWriter{path: path}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *rotatingWriter) open() error {
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	w.file = f
	return nil
}

func (w *rotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.file == nil {
		return 0, os.ErrClosed
	}
	if info, err := w.file.Stat(); err == nil && info.Size()+int64(len(p)) > maxLogBytes {
		_ = w.file.Close()
		// Windows 上 os.Rename 不能覆盖已存在的目标文件，先删除备份。
		_ = os.Remove(w.path + ".1")
		_ = os.Rename(w.path, w.path+".1")
		if err := w.open(); err != nil {
			return 0, err
		}
	}
	return w.file.Write(p)
}

func (w *rotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

// NewLogger 创建写入指定文件的日志器，返回日志器与关闭函数。
func NewLogger(path string) (*slog.Logger, func() error, error) {
	w, err := newRotatingWriter(path)
	if err != nil {
		return nil, nil, err
	}
	handler := slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo})
	return slog.New(handler), w.Close, nil
}
