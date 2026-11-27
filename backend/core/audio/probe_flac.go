package audio

import (
	"errors"
	"os"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// probeFLAC 只读元数据块，遇到 STREAMINFO 就够算出精确时长：
// total_samples / sample_rate 是权威值，比按文件大小估算可靠得多。
func probeFLAC(f *os.File) (model.AudioProps, error) {
	fi, err := f.Stat()
	if err != nil {
		return model.AudioProps{}, err
	}
	size := fi.Size()

	pos := int64(4)
	var props model.AudioProps
	var totalSamples int64
	audioStart := int64(0)

	for pos+4 <= size {
		hdr := readAt(f, pos, 4)
		if len(hdr) < 4 {
			break
		}
		last := hdr[0]&0x80 != 0
		blockType := hdr[0] & 0x7F
		blockSize := int64(hdr[1])<<16 | int64(hdr[2])<<8 | int64(hdr[3])

		if blockType == 0 {
			si := readAt(f, pos+4, 34)
			if len(si) < 34 {
				return model.AudioProps{}, errors.New("audio: FLAC STREAMINFO 被截断")
			}
			if si[0] != 0 || si[1] != 0 {
				// minBlockSize 必须是 16 的倍数且不小于 16，否则多半不是真的 STREAMINFO。
			}
			props.SampleRate = int(si[10])<<12 | int(si[11])<<4 | int(si[12])>>4
			props.Channels = int(si[12]>>1&0x07) + 1
			props.BitDepth = (int(si[12]&0x01)<<4 | int(si[13])>>4) + 1
			totalSamples = int64(si[13]&0x0F)<<32 |
				int64(si[14])<<24 | int64(si[15])<<16 | int64(si[16])<<8 | int64(si[17])
		}

		pos += 4 + blockSize
		if last {
			audioStart = pos
			break
		}
	}

	if props.SampleRate <= 0 {
		return model.AudioProps{}, errors.New("audio: FLAC 缺少 STREAMINFO")
	}
	if audioStart <= 0 || audioStart > size {
		audioStart = pos
	}

	if totalSamples > 0 {
		props.Duration = round(float64(totalSamples) / float64(props.SampleRate))
	}
	if props.Duration <= 0 {
		return model.AudioProps{}, errors.New("audio: FLAC 时长解析失败")
	}
	if audioStart < size {
		props.Bitrate = kbps(size-audioStart, props.Duration)
		props.Approx = true // 无损码率随内容浮动，这里给的是整文件均值
	}
	return props, nil
}
