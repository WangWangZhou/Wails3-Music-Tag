package model

// 版本号在发布构建中由 -ldflags 覆盖，源码中的值仅用于本地开发。
var (
	Version = "1.0.0"
)

// AppInfo 描述应用与运行环境的基础信息，供前端首屏与关于页展示。
type AppInfo struct {
	Version  string       `json:"version"`
	Product  string       `json:"product"`
	Platform string       `json:"platform"`
	Arch     string       `json:"arch"`
	Paths    RuntimePaths `json:"paths"`
}

// RuntimePaths 是应用在磁盘上的三类目录，用于诊断与设置页展示。
type RuntimePaths struct {
	Data  string `json:"data"`
	Log   string `json:"log"`
	Cache string `json:"cache"`
}
