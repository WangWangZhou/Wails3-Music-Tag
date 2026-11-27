package tag

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alexballas/tunetag/flac"
	"github.com/alexballas/tunetag/id3v2"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/audio"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// TestPreserveFrames 验证"保存时不得丢弃未编辑帧"。
//
// 这是标签编辑器最容易出数据事故的地方：很多库会把标签区整体重建，
// 结果用户自定义的 TXXX、PRIV、歌词帧、章节帧全部消失，
// 而界面只改了标题，用户根本不知道丢了什么。
func TestPreserveFrames(t *testing.T) {
	dir := os.Getenv("MELOTAG_TEST_AUDIO")
	if dir == "" {
		t.Skip("未设置 MELOTAG_TEST_AUDIO，跳过帧保留测试")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取样本目录失败: %v", err)
	}

	work := t.TempDir()
	tested := 0
	for _, e := range entries {
		if e.IsDir() || !audio.IsSupportedExt(e.Name()) {
			continue
		}
		name := e.Name()
		ext := filepath.Ext(name)
		dst := filepath.Join(work, name)
		if err := copyForTest(filepath.Join(dir, name), dst); err != nil {
			t.Fatalf("准备副本失败: %v", err)
		}

		before := frameIDs(t, dst, ext)
		if len(before) == 0 {
			continue
		}

		doc, err := Read(dst)
		if err != nil {
			t.Fatalf("%s 读取失败: %v", name, err)
		}
		next := doc.Fields
		next.Title = doc.Fields.Title + "·保留测试"
		if err := Write(dst, next, Options{}); err != nil {
			t.Fatalf("%s 写入失败: %v", name, err)
		}

		after := frameIDs(t, dst, ext)
		for id := range before {
			if _, ok := after[id]; ok {
				continue
			}
			if isEditedFrame(id) {
				continue
			}
			t.Errorf("%s: 未编辑帧 %s 在保存后消失", name, id)
		}
		tested++
	}
	if tested == 0 {
		t.Skip("样本里没有带标签的文件，跳过")
	}
	t.Logf("共验证 %d 个文件的帧保留", tested)
}

// isEditedFrame 是写入流程明确会改动的帧，允许其出现或消失。
func isEditedFrame(id string) bool {
	switch id {
	case "TIT2", "TPE1", "TPE2", "TALB", "TCOM", "TCON", "TYER", "TDRC", "TRCK", "TPOS", "COMM",
		"DESCRIPTION", "DATE", "TRACKNUMBER", "TRACKTOTAL", "DISCNUMBER", "DISCTOTAL",
		"ALBUMARTIST", "COMPOSER", "GENRE", "TITLE", "ARTIST", "ALBUM", "COMMENT":
		return true
	}
	return false
}

func frameIDs(t *testing.T, path, ext string) map[string]int {
	t.Helper()
	out := make(map[string]int)
	switch ext {
	case ".mp3":
		tag, err := id3v2.ReadFile(path)
		if err != nil {
			return out
		}
		for _, f := range tag.Frames {
			out[f.ID()]++
		}
	case ".flac":
		f, err := flac.ReadFile(path)
		if err != nil {
			return out
		}
		vc := f.VorbisComment()
		if vc == nil {
			return out
		}
		for _, c := range vc.Comments {
			if i := indexByte(c, '='); i > 0 {
				out[c[:i]]++
			}
		}
	}
	return out
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

var _ = model.TagFields{}
