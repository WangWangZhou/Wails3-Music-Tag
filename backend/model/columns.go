package model

// ColumnKeys 是表格支持的全部列，顺序即首次运行的默认列顺序。
//
// 前端与后端必须共用这一份定义：列 key 同时是 SortField、设置里的
// columnOrder/visibleColumns 以及 Track 上的取值键。两处各写一份
// 迟早会出现"界面有这一列但后端不认识"的问题。
var ColumnKeys = []string{
	"fileName",
	"dir",
	"format",
	"title",
	"artist",
	"album",
	"albumArtist",
	"year",
	"trackNumber",
	"genre",
	"composer",
	"lyricist",
	"comment",
	"cover",
	"lyrics",
	"bitDepth",
	"channels",
	"sampleRate",
	"bitrate",
	"duration",
	"modTime",
	"status",
}

// ValidColumn 判断一个列 key 是否受支持。
func ValidColumn(key string) bool {
	for _, k := range ColumnKeys {
		if k == key {
			return true
		}
	}
	return false
}
