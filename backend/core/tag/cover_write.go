package tag

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/alexballas/tunetag/flac"
	"github.com/alexballas/tunetag/id3v2"
	"github.com/alexballas/tunetag/mp4"
)

// CoverAction 描述一次封面写入。
//
// 用结构体而不是"data 为空就删除"，是因为"不动封面"和"删除封面"
// 在批量操作里是两件完全不同的事：前者是保留原封面开关生效，
// 后者是用户明确要抹掉。用同一个零值表达两者，必然误删。
type CoverAction struct {
	// Remove 为真时删除封面。
	Remove bool
	// Data 是图片字节，仅在 Remove 为假时使用。
	Data []byte
	// MIME 取 image/jpeg、image/png 等。
	MIME string
	// Type 是封面类型，3 表示前封面（ID3 APIC 与 FLAC Picture 同义）。
	// 为 0 时表示"全部类型"，删除时清空所有封面。
	Type int
	// From 是"移动"语义：写入前先删掉这个类型的旧图。
	// 把前封面改成后封面时若只写新类型，文件里会同时留下 3 和 4 两张；
	// From 让"改类型"真的只是改类型。0 表示不额外删除。
	From int
}

// DefaultCoverType 是前封面的类型号，绝大多数播放器只显示这一张。
const DefaultCoverType = 3

// MaxCoverType 是 ID3 / FLAC 图片类型的上界（0–20，共 21 种）。
// 超出范围的值写进去只会变成"未知类型"，还不如直接拒绝。
const MaxCoverType = 20

func applyCoverMP3(t *id3v2.Tag, c CoverAction) {
	// 先把要保留的封面取出来，再统一清空、回填。
	// 直接改 Frames 切片会绕过库内部的索引维护。
	var kept []*id3v2.PictureFrame
	for _, f := range t.Frames {
		if pf, ok := f.(*id3v2.PictureFrame); ok {
			pt := int(pf.PictureType)
			if c.Type == 0 || pt == c.Type || (c.From != 0 && pt == c.From) {
				continue
			}
			kept = append(kept, pf)
		}
	}
	t.RemoveFrames("APIC")

	if !c.Remove && len(c.Data) > 0 {
		t.AddFrame(&id3v2.PictureFrame{
			// 描述为空串。v2.3 不支持 UTF-8 编码位，用 ISO-8859-1 最安全；
			// 空串在该编码下与 UTF-16 的字节序列都只是终止符，不产生差异。
			Encoding:    id3v2.EncISO88591,
			MIME:        c.MIME,
			PictureType: uint8(c.Type),
			Description: "",
			Data:        c.Data,
		})
	}
	for _, pf := range kept {
		t.AddFrame(pf)
	}
}

func applyCoverFLAC(fl *flac.File, c CoverAction) {
	blocks := make([]flac.Block, 0, len(fl.Blocks)+1)
	for _, b := range fl.Blocks {
		if p, ok := b.(*flac.Picture); ok {
			pt := int(p.PictureType)
			if c.Type == 0 || pt == c.Type || (c.From != 0 && pt == c.From) {
				continue
			}
		}
		blocks = append(blocks, b)
	}
	fl.Blocks = blocks

	if c.Remove || len(c.Data) == 0 {
		return
	}
	w, h := decodeSize(c.Data)
	fl.Blocks = append(fl.Blocks, &flac.Picture{
		PictureType: uint32(c.Type),
		MIME:        c.MIME,
		Description: "",
		Width:       uint32(w),
		Height:      uint32(h),
		// 位深字段播放器基本不校验，24 是 JPEG 的常见取值。
		Depth: 24,
		Data:  c.Data,
	})
}

func applyCoverMP4(m *mp4.File, c CoverAction) {
	if m.Tag == nil {
		m.Tag = &mp4.Ilst{}
	}
	// MP4 的 covr 没有类型区分，只能整体替换。
	m.Tag.Remove(mp4.KeyCover)
	if c.Remove || len(c.Data) == 0 {
		return
	}
	m.Tag.AddCover(c.Data)
}

// decodeSize 用标准库解码器取宽高。
// 封面压缩阶段已经解码过一次，这里是为 FLAC 的 Picture 块补元数据；
// 解不出来时返回 0，播放器会自己解，不会因此拒绝文件。
func decodeSize(data []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}
