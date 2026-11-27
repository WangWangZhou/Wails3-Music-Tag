package tag

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// 重试间隔。Windows 上目标文件被播放器占用时 rename 会立刻失败，
// 但用户往往只是"正在听"，等一秒就能成。
var renameBackoff = []time.Duration{0, 100 * time.Millisecond, 250 * time.Millisecond, 500 * time.Millisecond, time.Second}

// atomicReplace 用"复制-修改-替换"完成写入。
//
// 为什么不直接原地写：
//   - 原地写在写到一半断电时会得到半个标签，原文件直接报废；
//   - 先复制再改，原文件在 rename 之前始终完好，失败只需删临时文件；
//   - 临时文件必须放在同一目录，跨分区 rename 会退化成拷贝并失去原子性。
func atomicReplace(path string, keepMtime bool, mutate func(tmp string) error) error {
	fi, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return model.NewError(model.CodeNotFound, path, "文件不存在或已被移动")
		}
		if errors.Is(err, os.ErrPermission) {
			return model.NewError(model.CodePermission, path, "没有修改该文件的权限")
		}
		return model.WrapError(model.CodeInternal, path, "无法读取文件状态", err)
	}
	if fi.IsDir() {
		return model.NewError(model.CodeInvalidInput, path, "目标是目录，不是音频文件")
	}

	dir := filepath.Dir(path)
	tmp := filepath.Join(dir, ".melotag-"+randomSuffix()+"-"+filepath.Base(path))

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()

	if err := copyFile(path, tmp, fi.Mode().Perm()); err != nil {
		return err
	}
	if err := mutate(tmp); err != nil {
		return err
	}
	// 标签库写完可能仍有页缓存没落盘，先 fsync 再替换，
	// 否则断电后可能拿到"名字对了但内容是旧的"文件。
	if err := syncFile(tmp); err != nil {
		return err
	}
	if keepMtime {
		_ = os.Chtimes(tmp, fi.ModTime(), fi.ModTime())
	}
	if err := renameWithRetry(tmp, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return model.NewError(model.CodePermission, src, "没有读取该文件的权限")
		}
		return model.WrapError(model.CodeInternal, src, "打开源文件失败", err)
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return model.NewError(model.CodePermission, dst, "目录不可写，无法创建临时文件").
				WithHint("请检查该目录是否只读，或改用其他目录保存")
		}
		return model.WrapError(model.CodeInternal, dst, "创建临时文件失败", err)
	}
	defer func() { _ = out.Close() }()

	// 1MB 缓冲对机械硬盘与固态都足够，也不至于把大文件读进内存。
	buf := make([]byte, 1<<20)
	if _, err := io.CopyBuffer(out, in, buf); err != nil {
		return model.WrapError(model.CodeInternal, src, "复制文件内容失败", err)
	}
	return nil
}

func syncFile(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return model.WrapError(model.CodeInternal, path, "打开临时文件失败", err)
	}
	defer func() { _ = f.Close() }()
	if err := f.Sync(); err != nil {
		return model.WrapError(model.CodeInternal, path, "写入磁盘失败", err)
	}
	return nil
}

func renameWithRetry(src, dst string) error {
	var last error
	for _, wait := range renameBackoff {
		if wait > 0 {
			time.Sleep(wait)
		}
		if err := os.Rename(src, dst); err == nil {
			return nil
		} else {
			last = err
			if errors.Is(err, os.ErrNotExist) {
				break
			}
		}
	}
	return model.WrapError(model.CodeLocked, dst, "文件正被其他程序占用，替换失败", last).
		WithHint("请关闭正在播放或编辑该文件的程序后重试")
}

func randomSuffix() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "tmp"
	}
	return hex.EncodeToString(b[:])
}
