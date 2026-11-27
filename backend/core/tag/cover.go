package tag

import "encoding/binary"

// imageSize 从图片字节里取宽高。只认 JPEG / PNG / GIF / BMP 四种封面常见格式，
// 认不出就返回 0，由前端显示"—"而不是猜测。
func imageSize(b []byte) (int, int) {
	if len(b) < 24 {
		return 0, 0
	}
	switch {
	case b[0] == 0xFF && b[1] == 0xD8:
		return jpegSize(b)
	case string(b[0:8]) == "\x89PNG\r\n\x1a\n":
		return int(binary.BigEndian.Uint32(b[16:20])), int(binary.BigEndian.Uint32(b[20:24]))
	case string(b[0:3]) == "GIF":
		return int(binary.LittleEndian.Uint16(b[6:8])), int(binary.LittleEndian.Uint16(b[8:10]))
	case string(b[0:2]) == "BM" && len(b) >= 26:
		return int(int32(binary.LittleEndian.Uint32(b[18:22]))), int(int32(binary.LittleEndian.Uint32(b[22:26])))
	}
	return 0, 0
}

// jpegSize 扫描段标记直到遇到 SOF0..SOF15（排除 DHT/DAC 等非 SOF 段）。
func jpegSize(b []byte) (int, int) {
	i := 2
	for i+9 < len(b) {
		if b[i] != 0xFF {
			i++
			continue
		}
		marker := b[i+1]
		// 填充字节与无长度的独立标记
		if marker == 0xFF {
			i++
			continue
		}
		if marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			i += 2
			continue
		}
		segLen := int(binary.BigEndian.Uint16(b[i+2 : i+4]))
		if segLen < 2 {
			return 0, 0
		}
		if marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC {
			if i+9 >= len(b) {
				return 0, 0
			}
			h := int(binary.BigEndian.Uint16(b[i+5 : i+7]))
			w := int(binary.BigEndian.Uint16(b[i+7 : i+9]))
			return w, h
		}
		i += 2 + segLen
	}
	return 0, 0
}
