package audio

import (
	"errors"
	"os"
	"strings"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// moovBodyLimit 限制 moov 读取上限。正常的 moov 只有几百 KB，
// 超大 moov 往往意味着文件异常或者是碎片化 MP4，没必要继续读。
const moovBodyLimit = 64 << 20

// probeMP4 先定位 moov，再在其中找音频轨的 mdhd 取时长。
// moov 可能在文件尾，所以必须先做顶层 atom 遍历，不能假设它在前 64KB。
func probeMP4(f *os.File) (model.AudioProps, error) {
	fi, err := f.Stat()
	if err != nil {
		return model.AudioProps{}, err
	}
	moov, err := findTopAtom(f, fi.Size(), "moov")
	if err != nil {
		return model.AudioProps{}, err
	}

	var props model.AudioProps
	var movieScale, movieDur uint64
	var audioFound bool

	for _, atom := range atoms(moov) {
		switch atom.typ {
		case "mvhd":
			movieScale, movieDur = readMvhd(atom.body)
		case "trak":
			scale, dur, ok := readAudioTrack(atom.body, &props)
			if ok && !audioFound {
				audioFound = true
				if scale > 0 && dur > 0 {
					props.Duration = round(float64(dur) / float64(scale))
				}
			}
		}
	}

	if props.Duration <= 0 && movieScale > 0 && movieDur > 0 {
		props.Duration = round(float64(movieDur) / float64(movieScale))
		props.Approx = true
	}
	if props.Duration <= 0 {
		return model.AudioProps{}, errors.New("audio: MP4 时长解析失败")
	}
	if props.SampleRate == 0 {
		props.SampleRate = 44100
		props.Approx = true
	}
	props.Bitrate = kbps(fi.Size(), props.Duration)
	props.Approx = true
	return props, nil
}

type atom struct {
	typ  string
	body []byte
}

// atoms 遍历内存中的一段 atom 序列。截断的尾部直接忽略，
// 不要让一个坏字节毁掉整个文件的可读性。
func atoms(buf []byte) []atom {
	var out []atom
	pos := 0
	for pos+8 <= len(buf) {
		size := int(be32(buf[pos : pos+4]))
		typ := string(buf[pos+4 : pos+8])
		header := 8
		switch {
		case size == 1:
			if pos+16 > len(buf) {
				return out
			}
			size = int(be64(buf[pos+8 : pos+16]))
			header = 16
		case size == 0:
			size = len(buf) - pos
		}
		if size < header || pos+size > len(buf) {
			return out
		}
		out = append(out, atom{typ: typ, body: buf[pos+header : pos+size]})
		pos += size
	}
	return out
}

// findTopAtom 在文件顶层顺序查找指定 atom 的 body。
func findTopAtom(f *os.File, size int64, want string) ([]byte, error) {
	pos := int64(0)
	for pos+8 <= size {
		hdr := readAt(f, pos, 16)
		if len(hdr) < 8 {
			break
		}
		atomSize := int64(be32(hdr[0:4]))
		typ := string(hdr[4:8])
		header := int64(8)
		switch {
		case atomSize == 1:
			if len(hdr) < 16 {
				return nil, errors.New("audio: MP4 atom 头被截断")
			}
			atomSize = int64(be64(hdr[8:16]))
			header = 16
		case atomSize == 0:
			atomSize = size - pos
		}
		if atomSize < header {
			return nil, errors.New("audio: MP4 atom 长度非法")
		}
		if typ == want {
			if atomSize-header > moovBodyLimit {
				return nil, errors.New("audio: MP4 moov 过大")
			}
			body := readAt(f, pos+header, int(atomSize-header))
			if int64(len(body)) != atomSize-header {
				return nil, errors.New("audio: MP4 moov 被截断")
			}
			return body, nil
		}
		pos += atomSize
	}
	return nil, errors.New("audio: MP4 缺少 moov")
}

func readMvhd(body []byte) (timescale, duration uint64) {
	if len(body) < 20 {
		return 0, 0
	}
	if body[0] == 1 {
		if len(body) < 32 {
			return 0, 0
		}
		// version 1：creation(8) + modification(8) 之后才是 timescale(4)。
		return uint64(be32(body[20:24])), be64(body[24:32])
	}
	return uint64(be32(body[12:16])), uint64(be32(body[16:20]))
}

// readAudioTrack 在 trak 里找 "soun" 处理器，返回 mdhd 的时基与时长，
// 同时填充采样率、声道、位深。
func readAudioTrack(trak []byte, props *model.AudioProps) (scale, dur uint64, ok bool) {
	for _, a := range atoms(trak) {
		if a.typ != "mdia" {
			continue
		}
		isAudio := false
		var mdhd []byte
		var stsd []byte
		for _, m := range atoms(a.body) {
			switch m.typ {
			case "hdlr":
				if len(m.body) >= 12 && string(m.body[8:12]) == "soun" {
					isAudio = true
				}
			case "mdhd":
				mdhd = m.body
			case "minf":
				for _, n := range atoms(m.body) {
					if n.typ != "stbl" {
						continue
					}
					for _, s := range atoms(n.body) {
						if s.typ == "stsd" {
							stsd = s.body
						}
					}
				}
			}
		}
		if !isAudio {
			continue
		}
		if len(mdhd) >= 20 {
			if mdhd[0] == 1 && len(mdhd) >= 32 {
				scale = uint64(be32(mdhd[20:24]))
				dur = be64(mdhd[24:32])
			} else {
				scale = uint64(be32(mdhd[12:16]))
				dur = uint64(be32(mdhd[16:20]))
			}
		}
		readStsd(stsd, props)
		return scale, dur, true
	}
	return 0, 0, false
}

// readStsd 从 AudioSampleEntry 里取采样率、声道数与位深。
// samplerate 是 16.16 定点数，整数部分在高 16 位。
func readStsd(stsd []byte, props *model.AudioProps) {
	if len(stsd) < 16 {
		return
	}
	// 跳过 FullBox 版本标志(4) 与 entry_count(4)。
	for _, e := range atoms(stsd[8:]) {
		name := strings.ToLower(e.typ)
		if !strings.HasPrefix(name, "mp4a") && !strings.HasPrefix(name, "alac") && !strings.HasPrefix(name, "ac-3") {
			continue
		}
		if len(e.body) < 28 {
			return
		}
		props.Channels = be16(e.body[16:18])
		props.BitDepth = be16(e.body[18:20])
		props.SampleRate = int(be32(e.body[24:28]) >> 16)
		if props.SampleRate == 0 {
			// 高采样率（如 96kHz）在 16.16 里可能溢出，退回 32 位整数解释。
			props.SampleRate = int(be32(e.body[24:28]))
		}
		return
	}
}
