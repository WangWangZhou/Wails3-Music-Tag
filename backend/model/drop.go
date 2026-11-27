package model

// DroppedFiles 是从操作系统拖进窗口的文件路径列表。
// 不在这里带文件内容：拖放只负责把路径交给导入流程，
// 后面的格式嗅探与标签读取仍走原有链路。
type DroppedFiles struct {
	Paths      []string `json:"paths"`
	DropTarget string   `json:"dropTarget"`
}
