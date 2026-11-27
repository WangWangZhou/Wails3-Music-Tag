// Package audio 负责容器格式嗅探与音频属性解析。
//
// 只读文件头，不把整个文件读进内存：一首 500MB 的 WAV 也不能因为"看一眼属性"
// 就把内存吃掉。所有解析都基于 io.ReadSeeker + 有界读取。
package audio

import (
	"errors"
	"io"
	"os"
	"strings"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

var (
	ErrEmptyFile  = errors.New("audio: 文件为空")
	ErrUnknownFmt = errors.New("audio: 无法识别的容器格式")
	ErrNoProps    = errors.New("audio: 该格式暂不支持属性解析")
)

// Extensions 是扫描的扩展名白名单。
// 用扩展名做初筛只是为了少开文件，最终格式一律以魔数为准。
var Extensions = map[string]model.AudioFormat{
	".mp3":  model.FormatMP3,
	".flac": model.FormatFLAC,
	".m4a":  model.FormatM4A,
	".mp4":  model.FormatM4A,
	".wav":  model.FormatWAV,
	".aiff": model.FormatAIFF,
	".aif":  model.FormatAIFF,
	".ogg":  model.FormatOGG,
	".opus": model.FormatOGG,
	".ape":  model.FormatAPE,
	".wma":  model.FormatWMA,
	".aac":  model.FormatAAC,
}

// IsSupportedExt 判断扩展名是否在白名单内，大小写不敏感。
func IsSupportedExt(name string) bool {
	_, ok := Extensions[strings.ToLower(ext(name))]
	return ok
}

func ext(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return name[i:]
	}
	return ""
}

// Sniff 打开文件并判定容器格式。只读文件头，开销在几百微秒量级。
func Sniff(path string) (model.AudioFormat, error) {
	f, err := os.Open(path)
	if err != nil {
		return model.FormatUnknown, err
	}
	defer func() { _ = f.Close() }()
	return SniffReader(f)
}

// SniffReader 依次检查各类魔数。
// 注意 ID3v2 前缀不能直接断定是 MP3：AAC、AIFF、WAV 都可能带 ID3 头，
// 必须跳过标签区再按帧同步字区分。
func SniffReader(rs io.ReadSeeker) (model.AudioFormat, error) {
	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return model.FormatUnknown, err
	}
	var head [16]byte
	n, err := io.ReadFull(rs, head[:])
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return model.FormatUnknown, err
	}
	if n == 0 {
		return model.FormatUnknown, ErrEmptyFile
	}
	b := head[:n]

	if n >= 4 && string(b[0:4]) == "fLaC" {
		return model.FormatFLAC, nil
	}
	if n >= 12 && string(b[4:8]) == "ftyp" {
		return model.FormatM4A, nil
	}
	if n >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WAVE" {
		return model.FormatWAV, nil
	}
	if n >= 12 && string(b[0:4]) == "FORM" && (string(b[8:12]) == "AIFF" || string(b[8:12]) == "AIFC") {
		return model.FormatAIFF, nil
	}
	if n >= 4 && string(b[0:4]) == "OggS" {
		return model.FormatOGG, nil
	}
	if n >= 16 && isASFGUID(b) {
		return model.FormatWMA, nil
	}
	if n >= 3 && string(b[0:3]) == "ID3" {
		return sniffAfterID3(rs)
	}
	// 没有 ID3 前缀时，直接按首字节判断 MP3 帧同步或 ADTS。
	if n >= 2 {
		if b[0] == 0xFF && b[1]&0xE0 == 0xE0 {
			if b[1]&0x06 == 0 && b[1]&0x10 != 0 {
				// ADTS: sync(12) + ID(1) + layer(2=00)
				return model.FormatAAC, nil
			}
			return model.FormatMP3, nil
		}
	}
	// APEv2 只有尾标记，前台嗅探不留常驻成本，这里读一次文件尾。
	if f, ok := rs.(*os.File); ok {
		if ok, _ := hasAPEFooter(f); ok {
			return model.FormatAPE, nil
		}
	}
	return model.FormatUnknown, ErrUnknownFmt
}

// isASFGUID 判断 ASF 头对象的 16 字节 GUID。
func isASFGUID(b []byte) bool {
	if len(b) < 16 {
		return false
	}
	guid := [16]byte{0x30, 0x26, 0xB2, 0x75, 0x8E, 0x66, 0xCF, 0x11, 0xA6, 0xD9, 0x00, 0xAA, 0x00, 0x62, 0xCE, 0x6C}
	for i := 0; i < 16; i++ {
		if b[i] != guid[i] {
			return false
		}
	}
	return true
}

func hasAPEFooter(f *os.File) (bool, error) {
	fi, err := f.Stat()
	if err != nil {
		return false, err
	}
	size := fi.Size()
	if size < 32 {
		return false, nil
	}
	if _, err := f.Seek(size-32, io.SeekStart); err != nil {
		return false, err
	}
	var sig [8]byte
	if _, err := io.ReadFull(f, sig[:]); err != nil {
		return false, err
	}
	return string(sig[:]) == "APETAGEX", nil
}

// id3v2Size 返回 ID3v2 标签的总字节数（含 10 字节头与可选 footer）。
// size 字段是 syncsafe 整数：每字节只用低 7 位。
func id3v2Size(head []byte) int64 {
	if len(head) < 10 {
		return 0
	}
	flags := head[5]
	size := int64(head[6]&0x7F)<<21 | int64(head[7]&0x7F)<<14 | int64(head[8]&0x7F)<<7 | int64(head[9]&0x7F)
	total := 10 + size
	if flags&0x10 != 0 {
		total += 10 // footer
	}
	return total
}

func sniffAfterID3(rs io.ReadSeeker) (model.AudioFormat, error) {
	var head [10]byte
	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return model.FormatUnknown, err
	}
	if _, err := io.ReadFull(rs, head[:]); err != nil {
		return model.FormatUnknown, ErrUnknownFmt
	}
	off := id3v2Size(head[:])
	if _, err := rs.Seek(off, io.SeekStart); err != nil {
		return model.FormatUnknown, err
	}
	buf := make([]byte, 4096)
	n, _ := io.ReadFull(rs, buf)
	buf = buf[:n]
	for i := 0; i+1 < len(buf); i++ {
		if buf[i] != 0xFF {
			continue
		}
		if buf[i+1]&0x06 == 0 && buf[i+1]&0x10 != 0 {
			return model.FormatAAC, nil
		}
		if buf[i+1]&0xE0 == 0xE0 {
			return model.FormatMP3, nil
		}
	}
	// 有 ID3 但后面找不到帧同步，仍按 MP3 处理：绝大多数情况是标签区
	// 比探测窗口还大，或音频被截断。属性解析会给出更具体的错误。
	return model.FormatMP3, nil
}
