// Package tag 是标签读写的唯一入口。
//
// 设计约束：
//   - 业务代码不直接 import 第三方标签库，换库只改本包；
//   - 写盘只有一条路径：Write -> 校验 -> 原子替换；
//   - 本包不得 import wails，否则 Android 构建与纯 Go 单测都会失效。
package tag

import (
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// Picture 是封面摘要。列表与详情只给尺寸，真正取图走单独接口，
// 避免一屏二十行就把几MB封面全塞进绑定调用。
type Picture struct {
	MIME   string
	Type   int
	Size   int
	Width  int
	Height int
}

// Document 是一次读取的完整结果。
type Document struct {
	Format       model.AudioFormat
	Fields       model.TagFields
	Pictures     []Picture
	Capabilities model.Capabilities
	Warnings     []string
}

// Options 控制写入行为。
type Options struct {
	// ID3Version 只对 MP3 生效，取值 "2.3" / "2.4"；空串表示沿用文件原有版本。
	// 中文用户在旧设备上播放时通常需要 2.3，因此保留切换能力。
	ID3Version string
	// KeepMtime 为真时写入后恢复原修改时间，避免"改个标签把曲库排序全打乱"。
	KeepMtime bool
}

// CapabilitiesOf 返回格式的写入能力。只读格式必须显式说明原因，
// 前端据此隐藏入口，而不是让用户点了才看到错误。
//
// 封面能力单独列出：M4 之后 MP3/FLAC/M4A 都能写封面，但未来若接入
// 只能读标签的容器，界面需要能分别禁用"改标签"和"换封面"两个入口。
func CapabilitiesOf(format model.AudioFormat) model.Capabilities {
	switch format {
	case model.FormatMP3:
		return model.Capabilities{Writable: true, CoverWritable: true, ID3Version: "2.4"}
	case model.FormatFLAC:
		return model.Capabilities{Writable: true, CoverWritable: true}
	case model.FormatM4A:
		return model.Capabilities{Writable: true, CoverWritable: true}
	default:
		return model.Capabilities{
			Writable: false,
			Reason:   "当前版本仅支持 MP3 / FLAC / M4A 写入，该格式可查看不可修改",
		}
	}
}

// CapabilitiesFor 补齐"能写标签但不能写封面"这一档的说明文字，
// 让界面不必自己拼提示。
func CapabilitiesFor(format model.AudioFormat) model.Capabilities {
	cap := CapabilitiesOf(format)
	if cap.Writable && !cap.CoverWritable {
		cap.Reason = "该格式支持修改标签，但暂不支持写入封面"
	}
	return cap
}
