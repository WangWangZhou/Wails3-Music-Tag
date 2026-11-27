# Melotag

跨平台音乐标签编辑器。本地优先，不上传音频、不依赖服务器、不需要账号。

支持 Windows、Linux 与 Android，同一套界面与操作逻辑；标签读写、封面处理、歌词编辑与批量重命名全部在设备本地完成。

## 当前阶段

**M0 工程基线已完成**。当前版本只包含工程骨架与链路验证，尚未接入任何音频处理能力：

- 根目录仅保留 `main.go`（资产嵌入与装配），其余 Go 代码位于 `backend/`
- 前端为纯 JavaScript（Vue 3 + Vite），不使用 TypeScript
- 前后端绑定、事件通道、日志与平台目录已打通
- 首屏提供"工程自检"面板，用于确认绑定调用与事件通道是否正常

功能开发按里程碑推进，详见 `ppp/Wails3-Melotag项目开发计划文档v1.md`。

## 技术栈

| 层 | 选型 |
| --- | --- |
| 桌面与移动外壳 | Wails v3.0.0 |
| 后端 | Go 1.26+ |
| 前端 | Vue 3 + JavaScript + Vite 8 + Pinia + vue-i18n |

约束：全链路不使用 cgo 依赖的第三方原生库，不调用外部可执行程序，保证三端构建一致。

## 目录结构

```
main.go                 仅做 embed 与装配
backend/
  model/                跨层 DTO 与错误结构
  service/              绑定层，暴露给前端
  core/                 纯业务（后续阶段填充）
  platform/             平台目录、日志等基础能力
frontend/
  src/                  页面、store、语言包、样式
  bindings/             由工具生成，不手工修改
ppp/                    需求、开发计划、接口设计文档
```

## 开发

```bash
# 安装前端依赖
cd frontend && pnpm install

# 开发模式（热重载）
wails3 dev

# 生产构建
wails3 build

# 重新生成前后端绑定
wails3 generate bindings -clean=true -i
```

构建产物位于 `bin/`。

## 文档

| 文档 | 说明 |
| --- | --- |
| `ppp/Wails3-Melotag需求分析文档v1.md` | 功能与非功能需求基线 |
| `ppp/Wails3-Melotag项目开发计划文档v1.md` | 技术选型、模块拆分、里程碑 |
| `ppp/Wails3-Melotag接口设计文档v1.md` | 前后端接口与事件契约 |

## 许可证

待定。
