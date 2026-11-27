package model

// 任务状态。cancelled 与 failed 区分开：用户主动取消不应该显示为错误。
const (
	TaskStatusRunning   = "running"
	TaskStatusDone      = "done"
	TaskStatusFailed    = "failed"
	TaskStatusCancelled = "cancelled"
)

// TaskState 是任务快照。正常情况下前端靠事件推进度，
// 这个结构只在断线重连或调试时通过 TaskService 主动查询。
type TaskState struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	Total     int    `json:"total"`
	Done      int    `json:"done"`
	Failed    int    `json:"failed"`
	Current   string `json:"current"`
	StartedAt int64  `json:"startedAt"`
	EndedAt   int64  `json:"endedAt"`
	Error     string `json:"error,omitempty"`
}

// TaskProgress 是 task:progress 事件的载荷。
type TaskProgress struct {
	TaskID  string `json:"taskId"`
	Kind    string `json:"kind"`
	Status  string `json:"status"`
	Total   int    `json:"total"`
	Done    int    `json:"done"`
	Failed  int    `json:"failed"`
	Current string `json:"current"`
}

// TaskDone 是 task:done 事件的载荷，附带业务侧汇总。
type TaskDone struct {
	TaskID string `json:"taskId"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
	Total  int    `json:"total"`
	Done   int    `json:"done"`
	Failed int    `json:"failed"`
	Error  string `json:"error,omitempty"`
}

// SaveItemError 是批量保存中单条失败的原因。
type SaveItemError struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}
