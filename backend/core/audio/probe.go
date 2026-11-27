package audio

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// Probe 解析音频属性。返回值中的 Probed 字段由本函数负责置位，
// 调用方不需要也不应该自己改。
func Probe(path string) (model.AudioProps, error) {
	format, err := Sniff(path)
	if err != nil {
		return model.AudioProps{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return model.AudioProps{}, err
	}
	defer func() { _ = f.Close() }()

	var props model.AudioProps
	switch format {
	case model.FormatMP3:
		props, err = probeMP3(f)
	case model.FormatFLAC:
		props, err = probeFLAC(f)
	case model.FormatM4A:
		props, err = probeMP4(f)
	case model.FormatWAV:
		props, err = probeWAV(f)
	default:
		return model.AudioProps{}, fmt.Errorf("%w: %s", ErrNoProps, format)
	}
	if err != nil {
		return model.AudioProps{}, err
	}
	props.Probed = true
	return props, nil
}

// readAt 从指定偏移读取 n 字节，短读不算错误（文件尾允许不足）。
func readAt(rs io.ReaderAt, off int64, n int) []byte {
	if n <= 0 {
		return nil
	}
	buf := make([]byte, n)
	read, _ := rs.ReadAt(buf, off)
	return buf[:read]
}

func be16(b []byte) int {
	if len(b) < 2 {
		return 0
	}
	return int(binary.BigEndian.Uint16(b))
}

func be32(b []byte) uint32 {
	if len(b) < 4 {
		return 0
	}
	return binary.BigEndian.Uint32(b)
}

func be64(b []byte) uint64 {
	if len(b) < 8 {
		return 0
	}
	return binary.BigEndian.Uint64(b)
}

// round 把时长收敛到毫秒，避免前端显示 3.9999999。
func round(v float64) float64 {
	return float64(int64(v*1000+0.5)) / 1000
}

// kbps 由字节数与时长反推平均码率，用于 VBR 与无损格式。
func kbps(bytes int64, seconds float64) int {
	if seconds <= 0 || bytes <= 0 {
		return 0
	}
	return int(float64(bytes)*8/seconds/1000 + 0.5)
}
