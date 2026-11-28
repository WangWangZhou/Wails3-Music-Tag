package model

// RenameMode 决定文件名怎么产生，以及反解时怎么读取。
//
// 模板模式面向"标签已经很准，只想让文件名跟上"的场景；
// 正则模式面向"文件名里有信息，但格式固定"的场景。
// 两者共用一套请求结构，是为了让预览与执行拿到的参数完全一致——
// 参数若分两个结构体，迟早会出现"预览按 A 算、执行按 B 算"。
type RenameMode string

const (
	RenameByTemplate RenameMode = "template"
	RenameByRegex    RenameMode = "regex"
	// RenameDirect 是"用户直接给出名字"的模式，供表格行内重命名使用。
	// 与模板模式的关键差别：撞名时报错而不是自动加序号——用户打出来的
	// 名字是明确的意图，悄悄变成 "歌名 (2)" 会让他以为改错了。
	RenameDirect RenameMode = "direct"
)

// RenameRequest 是重命名与反向解析共用的入参。
type RenameRequest struct {
	IDs []string `json:"ids"`
	// Mode 为空时按模板处理。
	Mode RenameMode `json:"mode"`
	// Template 支持 {title} {artist} {album} {albumartist} {composer}
	// {genre} {year} {track} {disc} 九类占位符，其余字符原样保留。
	Template string `json:"template"`
	// Pattern 是正则模式下的匹配串，支持命名捕获组。
	Pattern string `json:"pattern"`
	// Mappings 只用于反向解析：键是捕获组名（匿名组用 "1" "2"），
	// 值是字段名。没有映射的捕获组一律忽略。
	Mappings map[string]string `json:"mappings"`
	// FollowFiles 为真时连带同名的 .lrc 与图片文件一起改名。
	FollowFiles bool `json:"followFiles"`
	// Names 只在 RenameDirect 模式下使用：键是曲目 id，值是新的主干名。
	// 只收主干名是刻意的——扩展名跟着原文件走，避免"打错一个字母改了容器格式"。
	Names map[string]string `json:"names"`
}

// RenamePreview 是单条改名的预演结果。
// 预览展示的 NewName 就是执行时使用的名字，含冲突消解后的序号，
// 否则用户确认的和实际发生的会不一致。
type RenamePreview struct {
	ID       string `json:"id"`
	OldName  string `json:"oldName"`
	NewName  string `json:"newName"`
	OldPath  string `json:"oldPath"`
	NewPath  string `json:"newPath"`
	Changed  bool   `json:"changed"`
	Conflict bool   `json:"conflict"`
	// Unchanged 表示新旧同名，属正常情况而非失败，界面不应标红。
	Unchanged bool `json:"unchanged"`
	// Skipped 非空表示这条不会执行，值为原因。
	Skipped string `json:"skipped,omitempty"`
	// Follow 列出连带改名的关联文件，便于用户在执行前核对。
	Follow []FollowFile `json:"follow,omitempty"`
}

// FollowFile 是需要跟着一起改名的关联文件。
type FollowFile struct {
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
	Exists  bool   `json:"exists"`
}

// RenameReport 是批量改名的结果。
type RenameReport struct {
	Renamed int             `json:"renamed"`
	Skipped []SkipItem      `json:"skipped"`
	Errors  []SaveItemError `json:"errors"`
	// Items 只回传发生变化的那几行，前端据此局部刷新。
	Items []Track `json:"items"`
}

// ParsePreview 是从文件名反解出标签的预演结果。
// Patch 只包含成功解析到的字段：解析不到的字段绝不能进补丁，
// 否则一次"格式猜错"就会把整批标签清空。
type ParsePreview struct {
	ID       string     `json:"id"`
	FileName string     `json:"fileName"`
	Fields   TagFields  `json:"fields"`
	Patch    FieldPatch `json:"patch"`
	// Missing 列出模板里出现、但文件名中没匹配到的字段。
	Missing []string `json:"missing"`
	Reason  string   `json:"reason,omitempty"`
}

// Placeholder 是模板占位符的说明项，由后端下发，避免前后端各维护一份清单。
type Placeholder struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// TemplateCheck 是模板合法性检查结果，供用户在输入时即时校验。
type TemplateCheck struct {
	OK      bool     `json:"ok"`
	Unknown []string `json:"unknown"`
	Message string   `json:"message,omitempty"`
	Sample  string   `json:"sample"`
}
