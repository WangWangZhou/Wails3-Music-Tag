package rename

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Unique 在目标目录里为新名字找一个不冲突的版本。
//
// taken 是本批次已确定的名字集合（大小写已归一），exists 用于查磁盘。
// 两个来源都必须查：只查磁盘会漏掉"本批次里后面的条目也要用这个名字"，
// 只查 taken 会覆盖磁盘上原本就存在的文件。
func Unique(dir, stem, ext string, taken map[string]bool, exists func(string) bool) (string, bool) {
	build := func(n int) string {
		if n <= 1 {
			return stem + ext
		}
		return fmt.Sprintf("%s (%d)%s", stem, n, ext)
	}

	for n := 1; n <= 999; n++ {
		name := build(n)
		key := strings.ToLower(filepath.Join(dir, name))
		if taken[key] {
			continue
		}
		if exists != nil && exists(filepath.Join(dir, name)) {
			continue
		}
		taken[key] = true
		return name, n > 1
	}
	// 999 个同名的概率极低，出现时说明目录本身有问题。
	// 兜底加时间戳式后缀，宁可名字难看也不能覆盖。
	name := fmt.Sprintf("%s (~%d)%s", stem, os.Getpid(), ext)
	taken[strings.ToLower(filepath.Join(dir, name))] = true
	return name, true
}

// isImageExt 判断是否为封面常见的图片扩展名。
// 只认同名图片，不碰 cover.jpg / folder.jpg：
// 后者通常是整张专辑共享的，跟着一首歌改名会破坏其它曲目。
func isImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg", ".png", ".webp", ".bmp", ".gif":
		return true
	}
	return false
}

// FollowTargets 找出需要跟着改名的关联文件。
// 返回的路径已按"目标是否存在"过滤，避免生成一堆空计划。
func FollowTargets(oldPath, newPath string) []FollowTarget {
	dir := filepath.Dir(oldPath)
	oldStem, _ := StemAndExt(filepath.Base(oldPath))
	newStem, _ := StemAndExt(filepath.Base(newPath))

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var out []FollowTarget
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		stem, ext := StemAndExt(name)
		if !strings.EqualFold(stem, oldStem) {
			continue
		}
		// 音频本体由主流程处理，这里只管附属文件。
		if strings.EqualFold(name, filepath.Base(oldPath)) {
			continue
		}
		if !strings.EqualFold(ext, ".lrc") && !isImageExt(ext) {
			continue
		}
		out = append(out, FollowTarget{
			OldPath: filepath.Join(dir, name),
			NewPath: filepath.Join(dir, newStem+ext),
		})
	}
	return out
}

// FollowTarget 是一个关联文件的改名计划。
type FollowTarget struct {
	OldPath string
	NewPath string
}
