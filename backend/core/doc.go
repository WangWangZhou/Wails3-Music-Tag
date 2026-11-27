// Package core 存放与框架无关的业务逻辑。
//
// 约束：本包及其子包不得 import Wails 框架包，也不得依赖平台 API。
// 这样 core 才能在无界面环境下被 go test 覆盖，并能同时用于桌面端、
// Android 绑定生成（GOOS=android, CGO_ENABLED=0）与后续可能出现的 CLI。
//
// 各能力按子包拆分：audio、tag、lyrics、cover、rename、provider、history、task。
// 当前为 M0 阶段，子包尚未创建。
package core
