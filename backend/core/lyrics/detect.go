// Package lyrics 负责歌词文本的编码识别与 LRC 结构化处理。
//
// 这一层完全不碰文件：输入字节、输出文本。好处是编码探测这种
// "靠统计猜"的逻辑可以用表驱动测试覆盖，而不需要准备几十个真实文件。
package lyrics

import (
	"bytes"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	xunicode "golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// Encoding 是探测出的源编码。
type Encoding string

const (
	EncUTF8    Encoding = "utf-8"
	EncUTF8BOM Encoding = "utf-8-bom"
	EncUTF16LE Encoding = "utf-16le"
	EncUTF16BE Encoding = "utf-16be"
	EncGB18030 Encoding = "gb18030"
	EncBig5    Encoding = "big5"
	EncLatin1  Encoding = "latin1"
)

// Detect 识别歌词编码并返回解码后的文本。
//
// 顺序不能颠倒：BOM 最可靠，其次严格 UTF-8 校验，
// 最后才是 GB18030 与 Big5 的统计比较。这两种编码都是双字节，
// 任意字节串几乎都能"解码成功"，只能靠常用字命中率分辨。
func Detect(data []byte) (string, Encoding, error) {
	if len(data) == 0 {
		return "", EncUTF8, nil
	}

	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		return string(data[3:]), EncUTF8BOM, nil
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		s, err := decodeWith(data, xunicode.UTF16(xunicode.LittleEndian, xunicode.UseBOM).NewDecoder())
		return s, EncUTF16LE, err
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		s, err := decodeWith(data, xunicode.UTF16(xunicode.BigEndian, xunicode.IgnoreBOM).NewDecoder())
		return s, EncUTF16BE, err
	}

	// 严格 UTF-8：只要字节序列合法，就一定是 UTF-8。
	// 纯 ASCII 也走这条，不需要再判断。
	if utf8.Valid(data) {
		return string(data), EncUTF8, nil
	}

	gb, gbBad := decodeScore(data, simplifiedchinese.GB18030.NewDecoder())
	big5, big5Bad := decodeScore(data, traditionalchinese.Big5.NewDecoder())

	// 替换符数量差得明显时直接选少的那个；接近时比较常用字密度。
	if gbBad != big5Bad {
		if gbBad < big5Bad {
			return gb, EncGB18030, nil
		}
		return big5, EncBig5, nil
	}
	if commonness(big5) > commonness(gb) {
		return big5, EncBig5, nil
	}
	if commonness(gb) > commonness(big5) {
		return gb, EncGB18030, nil
	}

	// 两种都说得通时按区域习惯选 GB18030：中文曲库绝大多数是简体。
	return gb, EncGB18030, nil
}

func decodeWith(data []byte, t transform.Transformer) (string, error) {
	out, _, err := transform.Bytes(t, data)
	if err != nil {
		return string(out), model.WrapError(model.CodeEncoding, "", "文本解码失败", err)
	}
	return string(out), nil
}

// decodeScore 用替换符计数衡量解码质量。
// x/text 的解码器遇到非法字节会产出 U+FFFD 而不报错，
// 因此"能解码"不等于"解对了"。
func decodeScore(data []byte, t transform.Transformer) (string, int) {
	out, _, _ := transform.Bytes(t, data)
	s := string(out)
	return s, bytes.Count([]byte(s), []byte("\uFFFD"))
}

// commonness 计算常用汉字占比，用于区分简繁两种双字节编码。
//
// 判错的典型表现是：GB 字节被当 Big5 解，会得到一堆
// "堃、燚、犇"这类罕用字；反之亦然。所以只看常用区间的比例。
func commonness(s string) float64 {
	if s == "" {
		return 0
	}
	var han, common int
	for _, r := range s {
		if !unicode.Is(unicode.Han, r) {
			continue
		}
		han++
		// 0x4E00–0x9FA5 是基本汉字区，日常用字几乎都在这里。
		if r >= 0x4E00 && r <= 0x9FA5 {
			common++
		}
	}
	if han == 0 {
		return 0
	}
	return float64(common) / float64(han)
}

// Encode 把文本按目标编码编码，用于导出 LRC。
// 只支持 UTF-8 与带 BOM 的 UTF-8：GB18030 导出的需求可以后置，
// 现在已经能读五种编码，导出先保证"不产生新乱码"。
func Encode(text string, enc Encoding) ([]byte, error) {
	switch enc {
	case "", EncUTF8:
		return []byte(text), nil
	case EncUTF8BOM:
		return append([]byte{0xEF, 0xBB, 0xBF}, []byte(text)...), nil
	case EncUTF16LE:
		return encodeWith(text, xunicode.UTF16(xunicode.LittleEndian, xunicode.UseBOM).NewEncoder())
	case EncUTF16BE:
		return encodeWith(text, xunicode.UTF16(xunicode.BigEndian, xunicode.UseBOM).NewEncoder())
	default:
		return nil, model.NewError(model.CodeUnsupported, string(enc), "暂不支持导出为该编码")
	}
}

func encodeWith(text string, t transform.Transformer) ([]byte, error) {
	out, _, err := transform.Bytes(t, []byte(text))
	if err != nil {
		return nil, model.WrapError(model.CodeEncoding, "", "文本编码失败", err)
	}
	return out, nil
}
