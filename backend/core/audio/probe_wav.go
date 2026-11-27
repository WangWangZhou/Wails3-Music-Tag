package audio

import (
	"errors"
	"os"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// probeWAV 遍历 RIFF 块。data 块可能极大，这里只取块头里的长度，
// 绝不读取块内容。
func probeWAV(f *os.File) (model.AudioProps, error) {
	fi, err := f.Stat()
	if err != nil {
		return model.AudioProps{}, err
	}
	size := fi.Size()

	var (
		channels   int
		sampleRate int
		bits       int
		byteRate   int
		dataSize   int64 = -1
	)

	pos := int64(12)
	for pos+8 <= size {
		hdr := readAt(f, pos, 8)
		if len(hdr) < 8 {
			break
		}
		id := string(hdr[0:4])
		sz := int64(be32(hdr[4:8]))

		switch id {
		case "fmt ":
			buf := readAt(f, pos+8, 16)
			if len(buf) >= 16 {
				channels = be16(buf[2:4])
				sampleRate = int(be32(buf[4:8]))
				byteRate = int(be32(buf[8:12]))
				bits = be16(buf[14:16])
			}
		case "data":
			if sz <= 0 || pos+8+sz > size {
				// 流式写出的 WAV 常把 data 长度写成 0，按剩余字节算。
				sz = size - pos - 8
			}
			dataSize = sz
		}
		if id == "data" {
			break
		}
		// RIFF 块按偶数字节对齐，奇数长度要补一个填充字节。
		pos += 8 + sz + sz&1
	}

	if sampleRate <= 0 || channels <= 0 {
		return model.AudioProps{}, errors.New("audio: WAV 缺少 fmt 块")
	}
	if byteRate <= 0 {
		byteRate = sampleRate * channels * bits / 8
	}
	if dataSize <= 0 || byteRate <= 0 {
		return model.AudioProps{}, errors.New("audio: WAV 缺少 data 块")
	}

	props := model.AudioProps{
		SampleRate: sampleRate,
		Channels:   channels,
		BitDepth:   bits,
		Duration:   round(float64(dataSize) / float64(byteRate)),
		Bitrate:    kbps(dataSize, float64(dataSize)/float64(byteRate)),
	}
	return props, nil
}
