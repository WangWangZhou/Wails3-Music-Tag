// Package cover 负责封面图片的尺寸与体积处理。
//
// 只做一件事：把任意尺寸的图片压到"能塞进标签、又不糊"的程度。
// 三级约束的顺序是固定的——先看体积是否达标，再限最大宽高，
// 最后才降质量。反过来做（先降质量）会让本来只需要缩放的图
// 白白损失画质。
package cover

import (
	"bytes"
	"image"
	"image/jpeg"

	// 注册解码器。封面常见格式就这三种，其余一律拒绝。
	_ "image/gif"
	_ "image/png"

	"golang.org/x/image/draw"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// Options 是压缩参数。零值会被替换为默认值。
type Options struct {
	// MaxBytes 是目标体积上限，默认 1MB。
	// 超过这个量级，一首歌的标签区会比音频本身还占地方。
	MaxBytes int
	// MaxWidth / MaxHeight 是允许的最大边长，默认 1200。
	MaxWidth  int
	MaxHeight int
}

func (o Options) normalized() Options {
	if o.MaxBytes <= 0 {
		o.MaxBytes = 1 << 20
	}
	if o.MaxWidth <= 0 {
		o.MaxWidth = 1200
	}
	if o.MaxHeight <= 0 {
		o.MaxHeight = 1200
	}
	return o
}

// Result 是压缩结果。
type Result struct {
	Data     []byte
	MIME     string
	Width    int
	Height   int
	Original int
	// Resized 表示是否发生了重编码。为 false 时 Data 就是原图字节。
	Resized bool
	Quality int
}

// maxPixels 是解码前的像素上限。
// 防的是"解压炸弹"：一张 30000×30000 的 PNG 只有几 MB，
// 解码后却要占 3.6GB 内存，足以让进程被系统杀掉。
const maxPixels = 40_000_000

// 质量阶梯。85 是视觉上肉眼难辨差异的下限，再往下就要靠分辨率补偿。
var qualitySteps = []int{85, 75, 65, 55, 45}

// Compress 把图片压到约束之内。输入支持 JPEG / PNG / GIF。
func Compress(src []byte, opt Options) (*Result, error) {
	opt = opt.normalized()

	cfg, format, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return nil, model.WrapError(model.CodeInvalidInput, "", "无法识别的图片格式，请使用 JPG 或 PNG", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, model.NewError(model.CodeInvalidInput, "", "图片尺寸无效")
	}
	if cfg.Width*cfg.Height > maxPixels {
		return nil, model.NewError(model.CodeInvalidInput, "",
			"图片像素过多，解码可能耗尽内存，请先缩小后再试").
			WithHint("建议长边不超过 4000 像素")
	}

	mime := mimeOf(format)

	// 已经足够小、且尺寸合规时直接原样返回：
	// 重编码只会损失画质，不会带来任何收益。
	if len(src) <= opt.MaxBytes && cfg.Width <= opt.MaxWidth && cfg.Height <= opt.MaxHeight {
		return &Result{
			Data: src, MIME: mime, Width: cfg.Width, Height: cfg.Height,
			Original: len(src), Resized: false,
		}, nil
	}

	img, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, model.WrapError(model.CodeInvalidInput, "", "图片解码失败，文件可能已损坏", err)
	}

	width, height := fit(cfg.Width, cfg.Height, opt.MaxWidth, opt.MaxHeight)
	for round := 0; round < 4; round++ {
		canvas := resize(img, width, height)
		for _, q := range qualitySteps {
			var buf bytes.Buffer
			buf.Grow(len(src) / 2)
			if err := jpeg.Encode(&buf, canvas, &jpeg.Options{Quality: q}); err != nil {
				return nil, model.WrapError(model.CodeInternal, "", "封面编码失败", err)
			}
			if buf.Len() <= opt.MaxBytes {
				return &Result{
					Data: buf.Bytes(), MIME: "image/jpeg",
					Width: width, Height: height, Original: len(src),
					Resized: true, Quality: q,
				}, nil
			}
		}
		// 最低质量仍超标，说明信息量太大，只能降分辨率。
		width = max(1, width*3/4)
		height = max(1, height*3/4)
	}

	return nil, model.NewError(model.CodeInvalidInput, "", "无法把封面压到目标体积之内").
		WithHint("请换一张长边不超过 1200 像素的图片")
}

// fit 等比缩放到限制框内，不放大小图。
func fit(w, h, maxW, maxH int) (int, int) {
	if w <= maxW && h <= maxH {
		return w, h
	}
	scale := float64(maxW) / float64(w)
	if s := float64(maxH) / float64(h); s < scale {
		scale = s
	}
	nw := int(float64(w) * scale)
	nh := int(float64(h) * scale)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	return nw, nh
}

func resize(src image.Image, w, h int) image.Image {
	b := src.Bounds()
	if b.Dx() == w && b.Dy() == h {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	// CatmullRom 比双线性锐利，又不像 Lanczos 那样在文字边缘产生振铃。
	// 封面常有专辑文字，振铃会让人误以为图糊了。
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

func mimeOf(format string) string {
	switch format {
	case "jpeg":
		return "image/jpeg"
	case "png":
		return "image/png"
	case "gif":
		return "image/gif"
	}
	return "application/octet-stream"
}

// SizeOf 只读图片头拿像素尺寸，不解码整张图。
//
// 失败时返回 0,0：这个值只用于界面显示"640×640"，
// 拿不到不该让"改封面类型"这种操作整体失败。
func SizeOf(src []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}
