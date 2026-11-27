package tag

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/audio"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// TestRoundTrip 是 M2 的准入门槛：真实文件读 -> 改 -> 写 -> 再读。
//
// 判定标准有三条，缺一不可：
//  1. 改过的字段确实变了；
//  2. 没改的字段原样保留（防止"写一个域，抹掉其他域"）；
//  3. 音频负载区哈希完全一致（防止容器重写时损坏音频）。
//
// 样本通过 MELOTAG_TEST_AUDIO 指定目录，测试只操作临时副本，
// 绝不碰原始文件。
func TestRoundTrip(t *testing.T) {
	dir := os.Getenv("MELOTAG_TEST_AUDIO")
	if dir == "" {
		t.Skip("未设置 MELOTAG_TEST_AUDIO，跳过往返测试")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取样本目录失败: %v", err)
	}

	work := t.TempDir()
	checked := 0
	for _, e := range entries {
		if e.IsDir() || !audio.IsSupportedExt(e.Name()) {
			continue
		}
		name := e.Name()
		t.Run(name, func(t *testing.T) {
			src := filepath.Join(dir, name)
			dst := filepath.Join(work, name)
			if err := copyForTest(src, dst); err != nil {
				t.Fatalf("准备副本失败: %v", err)
			}

			beforeHash := audioHash(t, dst)
			beforeProps, _ := audio.Probe(dst)

			doc, err := Read(dst)
			if err != nil {
				t.Fatalf("读取标签失败: %v", err)
			}
			orig := doc.Fields

			next := orig
			next.Title = orig.Title + "·往返"
			next.Genre = "测试流派"
			next.Year = 1999
			next.TrackNumber = 7
			next.TrackTotal = 12
			next.Comment = "melotag roundtrip"

			if err := Write(dst, next, Options{KeepMtime: true}); err != nil {
				t.Fatalf("写入失败: %v", err)
			}

			got, err := Read(dst)
			if err != nil {
				t.Fatalf("写后读取失败: %v", err)
			}

			if got.Fields.Title != next.Title {
				t.Errorf("标题未生效: want %q got %q", next.Title, got.Fields.Title)
			}
			if got.Fields.Genre != next.Genre {
				t.Errorf("流派未生效: want %q got %q", next.Genre, got.Fields.Genre)
			}
			if got.Fields.Year != next.Year {
				t.Errorf("年份未生效: want %d got %d", next.Year, got.Fields.Year)
			}
			if got.Fields.TrackNumber != next.TrackNumber || got.Fields.TrackTotal != next.TrackTotal {
				t.Errorf("音轨号未生效: want %d/%d got %d/%d",
					next.TrackNumber, next.TrackTotal, got.Fields.TrackNumber, got.Fields.TrackTotal)
			}
			if got.Fields.Artist != orig.Artist || got.Fields.Album != orig.Album {
				t.Errorf("未编辑字段被改动: artist %q->%q album %q->%q",
					orig.Artist, got.Fields.Artist, orig.Album, got.Fields.Album)
			}

			if afterHash := audioHash(t, dst); afterHash != beforeHash {
				t.Errorf("音频负载被改动: %s -> %s", beforeHash, afterHash)
			}
			if afterProps, err := audio.Probe(dst); err == nil && beforeProps.Probed {
				if afterProps.SampleRate != beforeProps.SampleRate ||
					afterProps.Channels != beforeProps.Channels ||
					diff(afterProps.Duration, beforeProps.Duration) > 0.05 {
					t.Errorf("音频属性被改动: %+v -> %+v", beforeProps, afterProps)
				}
			}

			// 图片数量必须原样保留：这是"未知块不得丢弃"最容易被忽略的一项。
			if len(got.Pictures) != len(doc.Pictures) {
				t.Errorf("封面数量变化: %d -> %d", len(doc.Pictures), len(got.Pictures))
			}
		})
		checked++
	}
	if checked == 0 {
		t.Fatal("样本目录里没有可识别的音频文件")
	}
}

func diff(a, b float64) float64 {
	if a > b {
		return a - b
	}
	return b - a
}

func copyForTest(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	_, err = io.Copy(out, in)
	return err
}

// audioHash 只哈希音频负载区，跳过标签区。
// 整文件哈希没有意义：标签长度必然变化。跳过标签区之后，
// 任何一位音频数据的变化都会被抓到。
func audioHash(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取文件失败: %v", err)
	}
	var payload []byte
	switch {
	case strings.EqualFold(filepath.Ext(path), ".flac"):
		payload = data[flacAudioOffset(t, data):]
	case strings.EqualFold(filepath.Ext(path), ".mp3"):
		start := 0
		if len(data) > 10 && string(data[0:3]) == "ID3" {
			size := int64(data[6]&0x7F)<<21 | int64(data[7]&0x7F)<<14 |
				int64(data[8]&0x7F)<<7 | int64(data[9]&0x7F)
			start = int(10 + size)
			if data[5]&0x10 != 0 {
				start += 10
			}
		}
		end := len(data)
		if end >= 128 && string(data[end-128:end-125]) == "TAG" {
			end -= 128
		}
		if start > end {
			start = end
		}
		payload = data[start:end]
	default:
		payload = data
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:8])
}

func flacAudioOffset(t *testing.T, data []byte) int {
	t.Helper()
	pos := 4
	for pos+4 <= len(data) {
		last := data[pos]&0x80 != 0
		size := int(binary.BigEndian.Uint32([]byte{0, data[pos+1], data[pos+2], data[pos+3]}))
		pos += 4 + size
		if last {
			return pos
		}
	}
	return len(data)
}

var _ = model.TagFields{}
