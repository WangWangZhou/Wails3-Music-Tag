package model

// ConvertPreview 是一条"转换前后"的对照，界面按它逐行展示。
//
// 只列真正会变的字段：把未变化的行也塞进来，用户要在几十行
// 相同内容里找那三条真正被改的。
type ConvertPreview struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// ConvertReport 是简繁转换的结果。
//
// 预览与执行共用同一个结构：previewOnly 时只填 Items，
// 执行时填 AppliedCount/DirtyCount。共用一个类型让前端两条路径
// 可以复用同一段渲染逻辑。
type ConvertReport struct {
	Items        []ConvertPreview `json:"items"`
	AppliedCount int              `json:"appliedCount"`
	DirtyCount   int              `json:"dirtyCount"`
	Skipped      []SkipItem       `json:"skipped"`
	// PreviewOnly 回显本次调用是预览还是已应用，避免前端猜。
	PreviewOnly bool `json:"previewOnly"`
}
