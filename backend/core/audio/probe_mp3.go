package audio

import (
	"errors"
	"os"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

var (
	bitrateV1L1   = [16]int{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448, 0}
	bitrateV1L2   = [16]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 0}
	bitrateV1L3   = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	bitrateV2L1   = [16]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256, 0}
	bitrateV2L23  = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
	mpeg1Rates    = [3]int{44100, 48000, 32000}
	mpeg2Rates    = [3]int{22050, 24000, 16000}
	mpeg25Rates   = [3]int{11025, 12000, 8000}
	mp3ScanWindow = 256 * 1024
)

type mp3Header struct {
	version    int // 1 / 2 / 25
	layer      int // 1 / 2 / 3
	bitrate    int // kbps
	sampleRate int
	padding    int
	channels   int
}

// parseMP3Header 校验 4 字节帧头。任何一项落在保留值上都判为无效，
// 否则随机字节里出现 0xFF 就会被误当成帧同步。
func parseMP3Header(b []byte) (mp3Header, bool) {
	if len(b) < 4 || b[0] != 0xFF || b[1]&0xE0 != 0xE0 {
		return mp3Header{}, false
	}
	var h mp3Header
	switch (b[1] >> 3) & 0x03 {
	case 0:
		h.version = 25
	case 2:
		h.version = 2
	case 3:
		h.version = 1
	default:
		return h, false
	}
	switch (b[1] >> 1) & 0x03 {
	case 1:
		h.layer = 3
	case 2:
		h.layer = 2
	case 3:
		h.layer = 1
	default:
		return h, false
	}

	brIdx := int(b[2] >> 4)
	srIdx := int((b[2] >> 2) & 0x03)
	if brIdx == 0 || brIdx == 15 || srIdx == 3 {
		return h, false
	}
	h.padding = int((b[2] >> 1) & 0x01)

	switch {
	case h.version == 1 && h.layer == 1:
		h.bitrate = bitrateV1L1[brIdx]
	case h.version == 1 && h.layer == 2:
		h.bitrate = bitrateV1L2[brIdx]
	case h.version == 1:
		h.bitrate = bitrateV1L3[brIdx]
	case h.layer == 1:
		h.bitrate = bitrateV2L1[brIdx]
	default:
		h.bitrate = bitrateV2L23[brIdx]
	}
	if h.bitrate == 0 {
		return h, false
	}

	switch h.version {
	case 1:
		h.sampleRate = mpeg1Rates[srIdx]
	case 2:
		h.sampleRate = mpeg2Rates[srIdx]
	default:
		h.sampleRate = mpeg25Rates[srIdx]
	}

	h.channels = 2
	if b[3]>>6 == 3 {
		h.channels = 1
	}
	return h, true
}

func (h mp3Header) samplesPerFrame() int {
	switch {
	case h.layer == 1:
		return 384
	case h.layer == 2:
		return 1152
	case h.version == 1:
		return 1152
	default:
		return 576
	}
}

func (h mp3Header) frameLen() int {
	switch {
	case h.layer == 1:
		return (12*h.bitrate*1000/h.sampleRate + h.padding) * 4
	case h.layer == 3 && h.version != 1:
		return 72*h.bitrate*1000/h.sampleRate + h.padding
	default:
		return 144*h.bitrate*1000/h.sampleRate + h.padding
	}
}

func (h mp3Header) sideInfoLen() int {
	if h.layer != 3 {
		return 0
	}
	if h.version == 1 {
		if h.channels == 1 {
			return 17
		}
		return 32
	}
	if h.channels == 1 {
		return 9
	}
	return 17
}

func probeMP3(f *os.File) (model.AudioProps, error) {
	fi, err := f.Stat()
	if err != nil {
		return model.AudioProps{}, err
	}
	size := fi.Size()

	start := int64(0)
	if head := readAt(f, 0, 10); len(head) == 10 && string(head[0:3]) == "ID3" {
		start = id3v2Size(head)
	}

	limit := start + int64(mp3ScanWindow)
	if limit > size {
		limit = size
	}
	off, hdr, ok := findMP3Frame(f, start, limit)
	if !ok {
		return model.AudioProps{}, errors.New("audio: 未找到 MP3 帧同步")
	}

	// ID3v1 的 128 字节尾标记会污染码率估算，必须扣掉。
	audioEnd := size
	if tail := readAt(f, size-128, 3); len(tail) == 3 && string(tail) == "TAG" {
		audioEnd = size - 128
	}

	props := model.AudioProps{
		SampleRate: hdr.sampleRate,
		Channels:   hdr.channels,
		Bitrate:    hdr.bitrate,
	}

	frames, xingBytes, isVBR, hasXing := readXing(f, off, hdr)
	switch {
	case hasXing && frames > 0:
		props.Duration = round(float64(frames) * float64(hdr.samplesPerFrame()) / float64(hdr.sampleRate))
		if isVBR {
			props.VBR = true
			if xingBytes > 0 {
				props.Bitrate = kbps(int64(xingBytes), props.Duration)
			}
		}
	case audioEnd > off:
		// 没有 Xing 头时只能按 CBR 假设反推，标记 Approx 提示这是估算值。
		audioBytes := audioEnd - off
		props.Duration = round(float64(audioBytes) * 8 / float64(hdr.bitrate*1000))
		props.Approx = true
	}

	if props.Duration <= 0 {
		return model.AudioProps{}, errors.New("audio: MP3 时长解析失败")
	}
	return props, nil
}

// findMP3Frame 在 [from, to) 内寻找可信的帧同步。
// 校验方式是"当前帧头有效 + 下一帧位置也是有效帧头且参数一致"，
// 单看 4 字节会在一堆 0xFF 里误判。
func findMP3Frame(f *os.File, from, to int64) (int64, mp3Header, bool) {
	const chunk = 64 * 1024
	for base := from; base < to; base += chunk {
		n := chunk
		if base+int64(n) > to {
			n = int(to - base)
		}
		buf := readAt(f, base, n+4)
		for i := 0; i+4 <= len(buf); i++ {
			if buf[i] != 0xFF {
				continue
			}
			h, ok := parseMP3Header(buf[i:])
			if !ok {
				continue
			}
			abs := base + int64(i)
			if abs+int64(h.frameLen()) >= to-4 {
				return abs, h, true
			}
			next := readAt(f, abs+int64(h.frameLen()), 4)
			h2, ok2 := parseMP3Header(next)
			if ok2 && h2.sampleRate == h.sampleRate && h2.layer == h.layer && h2.version == h.version {
				return abs, h, true
			}
		}
	}
	return 0, mp3Header{}, false
}

// readXing 解析 Xing/Info 头。Info 表示 CBR，Xing 表示 VBR。
func readXing(f *os.File, frameOff int64, h mp3Header) (frames int, streamBytes int64, vbr bool, found bool) {
	off := frameOff + 4 + int64(h.sideInfoLen())
	buf := readAt(f, off, 16)
	if len(buf) < 8 {
		return 0, 0, false, false
	}
	tag := string(buf[0:4])
	if tag != "Xing" && tag != "Info" {
		return 0, 0, false, false
	}
	flags := be32(buf[4:8])
	pos := 8
	if flags&0x01 != 0 {
		if len(buf) < pos+4 {
			return 0, 0, tag == "Xing", true
		}
		frames = int(be32(buf[pos : pos+4]))
		pos += 4
	}
	if flags&0x02 != 0 {
		if len(buf) >= pos+4 {
			streamBytes = int64(be32(buf[pos : pos+4]))
		}
	}
	return frames, streamBytes, tag == "Xing", true
}
