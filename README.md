# Melotag

跨平台音乐标签编辑器。本地优先：不上传音频、不依赖自建服务器、不需要账号。

标签读写、封面与歌词处理、批量重命名、在线元数据补全全部在设备本地完成；联网只发送标题、艺术家、专辑、时长这类文本信息，绝不上传文件内容或路径。

当前版本 **0.1.0**，Windows 桌面端已完成 M0–M6 阶段；Linux 与 Android 端尚未适配与验证。

## 功能

**曲库**

- 导入文件夹或文件，也可把文件 / 文件夹拖到拖入卡片；导入只做快速探测，秒级出列表
- 虚拟滚动，万行列表不卡顿；按任意列排序，按时长排序时自动补全属性并缓存
- 22 个可选列，自由控制显示、顺序与宽度；列宽支持「铺满窗口」与「固定像素」两种模式，布局随设置持久化
- 关键词搜索，可匹配标题、艺术家、专辑与文件名；后端分页快照，翻页时结果不会因新导入而跳动

**标签编辑**

- 编辑先暂存，点保存才一次性写盘，避免每改一个字段就动文件
- 批量编辑与批量清空字段；保存前可预览将要写入的内容
- 写盘采用同目录临时文件 + 重命名，失败可重试；可选备份与保留修改时间
- 可探测 MP3、FLAC、M4A/MP4、WAV、AIFF、OGG/Opus、APE、WMA、AAC；可写入标签与封面的格式为 **MP3 / FLAC / M4A**，其余格式可查看不可修改，界面会直接隐藏写入入口并说明原因

**封面与歌词**

- 封面：本地导入、网络检索、压缩到指定尺寸与体积、导出、移除
- 歌词：本地 LRC 导入、网络检索、清理空行与头部标签、去除或重排时间轴、整体时间偏移、按指定编码导出
- 标签页内提供快捷入口，可只替换封面或只替换歌词

**批量处理**

- 模板重命名（9 类字段占位符）与正则捕获组两种模式，应用前逐条预览；重名自动加序号，可连带重命名同名 `.lrc` 与图片文件
- 从文件名反向解析标签，可把命名捕获组映射到字段；解析不到的字段不会写入，避免误清空
- 简繁转换四个方向，按假名切段以保护日文歌词

**在线匹配**

- 单个文件搜索候选，逐条预览后再应用；可选择只应用标签、只应用封面或只应用歌词
- 批量匹配只收集候选，不直接改文件，进入复核队列逐个确认
- 每个源可单独开关「标签 / 封面 / 歌词」三类能力；只有源已勾选、配置就绪、能力已激活时才真正联网
- 全局搜索条数上限 1–50，达到上限后不再请求后续源

**历史与设置**

- 每次保存前生成快照，可整批还原；封面按内容寻址去重存储
- 历史上限可配置（默认 100 GB），按批次保留最新记录
- 设置以带注释的 JSONC 保存，手改不会丢注释；支持中文 / English / 日本語，亮色 / 暗色 / 跟随系统

## 在线数据源

| 源 | 标签 | 封面 | 歌词 | 说明 |
| --- | :-: | :-: | :-: | --- |
| MusicBrainz | 是 | 是 | - | 开放元数据库，限速 1 次/秒 |
| Cover Art Archive | - | 是 | - | 依赖 MusicBrainz 发行版 |
| iTunes Search | 是 | 是 | - | Apple 公开搜索接口，无需 Key |
| Last.fm | 是 | - | - | 需要自行申请 API Key |
| LRCLIB | - | - | 是 | 开放歌词库 |
| 网易云音乐 | 是 | 是 | 是 | 公开 Web 接口，默认启用 |
| QQ 音乐 | 是 | - | 是 | 公开 Web 接口，默认启用 |
| 酷狗音乐 | 是 | 是 | 是 | 公开 Web 接口 |
| 酷我音乐 | 是 | 是 | - | 歌词接口已停用 |

默认只启用 QQ 音乐与网易云音乐，其余按需在设置页开启。接口均为公开 Web 接口，字段可能随对方调整而变化；遇到结构变化会在候选列表中标记失败原因，不会中断其他源。

## 技术栈

| 层 | 选型 |
| --- | --- |
| 桌面外壳 | Wails v3.0.0 |
| 后端 | Go 1.26 |
| 前端 | Vue 3.5 + JavaScript + Vite 8 + Pinia 3 + vue-i18n 11 + vue-router 4 |
| 标签读写 | tunetag |
| 简繁转换 | opencc |
| 设置解析 | hujson（JSONC） |
| 历史存储 | modernc.org/sqlite（纯 Go） |

约束：不依赖 cgo 原生库，不调用外部可执行程序，保证各端构建产物一致。

## 目录结构

```
main.go                  资产嵌入与应用装配（唯一放在根目录的 Go 文件）
backend/
  model/                 跨层 DTO、错误码与列定义
  service/               暴露给前端的绑定层
  core/
    audio/               容器嗅探与音频属性解析
    library/             曲库、扫描、查询排序、写盘编排
    tag/                 标签与歌词读写
    cover/               封面处理
    lyrics/              歌词清理与偏移
    rename/              模板重命名与反向解析
    textconv/            简繁转换
    task/                后台任务与进度事件
    match/               匹配引擎与批量匹配
    provider/            九个在线源的适配器与注册表
    history/             快照、还原与容量控制
    settings/            JSONC 设置读写、默认值与迁移
  platform/              路径、日志、磁盘余量
frontend/
  src/                   页面、组件、store、语言包、样式
  bindings/              由工具生成的绑定，不手工修改
ppp/                     需求、开发计划、接口设计文档
build/                   各平台打包配置与图标
testdata/                测试音频生成脚本与清单
```

## 环境要求

- Go 1.26+
- Node.js 20+ 与 pnpm
- Wails v3 CLI（`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`）
- Task（`go install github.com/go-task/task/v3/cmd/task@latest`），用于 `task dev` / `task build`
- Windows 需要 WebView2 运行时（Win10/11 通常已内置）

## 开发

构建入口在 `Taskfile.yml`，需要安装 Task（`task`）命令行：

```bash
# 安装前端依赖（本项目使用 pnpm，不要用 npm install）
pnpm --dir frontend install

# 开发模式，前端热重载
task dev

# 生产构建，产物在 bin/melotag.exe
task build
```

也可以直接用 Wails CLI 转调：`wails3 task dev`、`wails3 task build`。

只改后端时，可先构建前端产物再编译可执行文件：

```bash
pnpm --dir frontend build
go build .
go build ./backend/...
```

注意：不要使用 `go build ./...`，绑定包与生成代码不在同一构建图内，会报错。

修改了 Go 服务的导出方法或 DTO 之后，需要重新生成前端绑定：

```bash
wails3 generate bindings -clean=true -i
```

## 测试

```bash
go vet ./...
go test ./backend/...
```

标签读写往返测试需要真实音频样本，样本因版权与体积原因不入库，可按 `testdata/audio` 下的说明自行生成或放置。

## 数据与配置位置

| 内容 | Windows | Linux |
| --- | --- | --- |
| 设置 | `%AppData%\melotag\settings.jsonc` | `~/.config/melotag/settings.jsonc` |
| 历史库 | `%AppData%\melotag\history\` | `~/.config/melotag/history/` |
| 属性缓存 | `%AppData%\melotag\probe-cache.json` | `~/.config/melotag/probe-cache.json` |
| 日志 | `%AppData%\melotag\logs\melotag.log` | `~/.config/melotag/logs/melotag.log` |
| 临时缓存 | `%LocalAppData%\melotag\` | `~/.cache/melotag/` |

设置文件损坏时会自动留档并回退默认值，不会阻断启动；历史库打不开时只禁用历史功能，其余编辑不受影响。

## 文档

| 文档 | 说明 |
| --- | --- |
| `ppp/Wails3-Melotag需求分析文档v1.md` | 功能与非功能需求基线 |
| `ppp/Wails3-Melotag项目开发计划文档v1.md` | 技术选型、模块拆分、里程碑 |
| `ppp/Wails3-Melotag接口设计文档v1.md` | 前后端接口、事件与 DTO 契约 |

## 隐私

- 音频文件始终留在本地，任何在线源都不会上传文件内容
- 联网请求只包含标题、艺术家、专辑、时长等检索所需文本
- 不使用统计 SDK，不采集使用行为
- 在线源均为第三方公开接口，可用性与字段随对方调整，请遵守各站服务条款

## 许可证

未定。
