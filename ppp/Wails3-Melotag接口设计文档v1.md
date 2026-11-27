# Wails3-Melotag 接口设计文档 v1

| 项目 | 内容 |
| --- | --- |
| 文档名称 | Wails3-Melotag 前后端接口设计 |
| 文档版本 | v1.0 |
| 编制日期 | 2026-11-27 |
| 文档状态 | 初稿，待评审 |
| 上游依据 | 《Wails3-Melotag 需求分析文档 v1》《Wails3-Melotag 项目开发计划文档 v1》 |
| 覆盖范围 | 前端（Vue 3 / JavaScript）与后端（Go）之间的全部调用与事件 |

---

## 1. 设计原则

| 编号 | 原则 | 说明 |
| --- | --- | --- |
| P-1 | 绑定即契约 | 后端服务方法经工具生成 JS 绑定，前端不手写请求；契约以本文档为准 |
| P-2 | 长任务异步化 | 扫描、保存、批量匹配、重命名、导出、恢复一律"立即返回 taskID + 事件推进度"，禁止同步等待 |
| P-3 | 列表分页 | 曲库列表分批返回，单批 500–1000 条；不做全量序列化 |
| P-4 | 只传 DTO | 方法签名只出现 `model` 包类型；`core` 内部结构不得越界 |
| P-5 | 内存与磁盘分离 | 所有编辑动作只改内存并标记 dirty，写盘只有一条路径：`SaveTracks` |
| P-6 | 统一错误 | 每个方法返回结构化 `AppError`，前端按 `code` 决策，不解析字符串 |
| P-7 | 幂等与可重入 | 同一 taskID 重复取消、重复保存同一批文件不得产生重复副作用 |
| P-8 | 平台差异不外溢 | 平台不支持的能力返回固定错误码 `E_UNSUPPORTED`，不在业务层做平台判断 |

### 1.1 命名与返回约定

| 项 | 约定 |
| --- | --- |
| 方法命名 | 动词开头：`List` / `Get` / `Set` / `Apply` / `Start` / `Cancel` / `Preview` / `Validate` |
| 返回值 | 单一结果对象或 `taskID`；失败时 `error` 非空，结果对象为零值 |
| 布尔返回 | 不使用裸 bool 表示成功，统一用 error 表达失败原因 |
| 时间 | 字符串，RFC3339，本地时区；文档内部存储统一 UTC |
| 数值单位 | 时长 ms、码率 kbps、文件大小 bytes、采样率 Hz、歌词偏移 ms |
| 空集 | 返回空数组而非 `null`，避免前端判空分支 |

### 1.2 调用与事件

| 项 | 约定 |
| --- | --- |
| 调用方式 | `import { LibraryService } from "../bindings/<module>/backend/service"`，所有方法返回 Promise |
| 事件订阅 | `Events.On("save:progress", cb)`；组件卸载时 `Events.Off`，禁止重复订阅 |
| 事件命名 | `域:动作:阶段`，如 `scan:progress`、`save:done` |
| 事件载荷 | 必含 `taskID`（全局事件除外），便于前端按任务归属过滤 |

---

## 2. 通用数据结构

### 2.1 AppError

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | string | 错误码，见 2.2 |
| object | string | 出错对象，通常是文件路径或 trackId |
| reason | string | 面向用户的原因描述，已本地化 |
| hint | string | 可执行建议，可为空 |
| detail | string | 原始错误，仅日志用，前端不展示 |

### 2.2 错误码

| 错误码 | 含义 | 前端处理 |
| --- | --- | --- |
| `E_NOT_FOUND` | 文件或曲目不存在 | 标记该行失效，提示重新导入 |
| `E_PERMISSION` | 权限不足 | 提示检查权限，跳过该项 |
| `E_LOCKED` | 文件被占用 | 提示关闭占用程序后可重试 |
| `E_READONLY` | 文件只读 | 提示解除只读 |
| `E_UNSUPPORTED_FORMAT` | 格式不支持该操作 | 禁用对应操作入口 |
| `E_UNSUPPORTED` | 平台不支持 | 隐藏入口 |
| `E_CORRUPTED` | 文件损坏或标签残缺 | 标记失败，建议重新获取文件 |
| `E_ENCODING` | 编码无法判定或转换失败 | 提示手动选择编码 |
| `E_NETWORK` | 网络失败 | 提示重试，展示源名 |
| `E_RATE_LIMITED` | 数据源限流 | 提示稍后重试 |
| `E_PROVIDER_CHANGED` | 数据源返回结构变化 | 提示切换源 |
| `E_CONFLICT` | 目标文件已存在 | 提示改用序号消歧 |
| `E_INVALID_INPUT` | 参数非法 | 就地标红，不弹窗 |
| `E_CANCELLED` | 任务被取消 | 静默处理 |
| `E_INTERNAL` | 未预期错误 | 提示查看日志 |

### 2.3 Page

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| total | int | 满足条件的总数 |
| offset | int | 本次起点 |
| items | array | 当前批次 |

### 2.4 TaskState

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| taskID | string | 任务标识 |
| kind | string | `scan` / `save` / `match` / `rename` / `restore` / `export` |
| status | string | `pending` / `running` / `cancelling` / `done` / `failed` / `cancelled` |
| done | int | 已完成项数 |
| total | int | 总项数，未知时为 -1 |
| current | string | 当前处理对象的可读名称 |
| failed | int | 失败计数 |
| startedAt | string | 开始时间 |

### 2.5 Track 与 TrackDetail

| 字段 | 类型 | 出现位置 | 说明 |
| --- | --- | --- | --- |
| id | string | Track | 会话内唯一 ID，由后端生成，重命名后不变 |
| path | string | Track | 当前绝对路径 |
| fileName | string | Track | 当前文件名 |
| ext | string | Track | 小写扩展名，不含点 |
| format | string | Track | 容器名，如 `MP3`、`FLAC` |
| writable | bool | Track | 当前格式是否支持写入 |
| status | string | Track | 见 2.6 |
| dirty | bool | Track | 是否有未保存修改 |
| errorCode | string | Track | 失败时的错误码 |
| tags | TagFields | TrackDetail | 标签字段（含 lyricist 作词家） |
| pictures | CoverInfo[] | TrackDetail | 封面摘要，缩略图另行拉取 |
| props | AudioProps | TrackDetail | 音频属性 |
| match | MatchSummary | TrackDetail | 最近匹配来源与状态 |

`Track` 上还有一组标签冗余投影（`albumArtist`/`composer`/`lyricist`/`genre`/`year`/
`trackNumber`/`comment`）与两个存在标记（`hasCover`/`hasLyrics`）。
它们在标签读取前为空，供"按任意列排序"与可配置列展示使用；
排序遇到未读行时统一排到末尾，服务层会先发起一次全量标签读取再排序。

> 实现期修正：`TrackDetail` 以 `track` 字段**嵌套** `Track`，不把 Track 字段平铺到顶层。
> 前端统一按 `detail.track.id`、`detail.track.fileName`、`detail.track.dirty` 读取；
> `tags`、`pictures`、`capabilities`、`warnings` 仍在 `TrackDetail` 顶层。
> 若把 `Track` 写成匿名嵌入，Go 侧字段提升能编译，但序列化后会平铺，
> 导致前端 `detail.track` 恒为空、右侧编辑面板一直显示占位。

### 2.6 状态枚举

| 枚举 | 取值 | 迁移规则 |
| --- | --- | --- |
| TrackStatus | `unread` / `read` / `modified` / `saved` / `failed` / `skipped` | `unread→read`（读取成功）；`read→modified`（任一字段改动）；`modified→saved`（写盘成功）；`modified→failed`（写盘失败）；`failed→read`（重试成功）；`skipped` 为只读或被占用，可人工重试 |
| MatchStrategy | `overwrite` / `fillEmpty` / `fieldsOnly` | 默认 `overwrite` |
| ConvertDirection | `s2t` / `t2s` / `s2tw` / `tw2s` | 默认 `s2t` |
| ProviderCap | `tag` / `cover` / `lyric` | 能力位，前端据此禁用入口 |
| RenameMode | `template` / `regex` | — |

### 2.7 其余 DTO 字段摘要

| DTO | 主要字段 |
| --- | --- |
| TagFields | title, artist[], album, albumArtist, year, trackNo, trackTotal, discNo, discTotal, genre[], comment, composer[], lyrics |
| AudioProps | durationMs, bitrateKbps, sampleRateHz, channels, sizeBytes, createdAt, modifiedAt, vbr |
| CoverInfo | present, mime, width, height, sizeBytes |
| LyricInfo | present, hasTimeline, lines, encoding |
| MatchCandidate | candidateId, provider, title, artist, album, year, trackNo, hasCover, hasLyric, score, durationMs |
| MatchSummary | provider, matchedAt, applied |
| RenamePreview | id, oldName, newName, conflict, skipReason |
| ParsePreview | id, parsed{artist,title,album,trackNo,year}, confidence |
| ConvertPreview | id, field, before, after |
| SnapshotSummary | id, createdAt, opType, fileCount, bytes |
| Settings | search, providers[], lyric, cover, write, ui（六个分组，字段见 6.7） |
| ProviderInfo | id, name, enabled, order, caps[], latencyMs |
| AppInfo | version, platform, locale, paths{data,log,cache} |

---

## 3. LibraryService

职责：曲库列表的导入、扫描、分页、过滤、排序、状态查询。不负责标签读写。

| 方法 | 入参 | 出参 | 主要错误码 |
| --- | --- | --- | --- |
| `ImportPaths` | `{paths[], recursive}` | `taskID` | `E_INVALID_INPUT`、`E_PERMISSION` |
| `ImportFromShare` | — | `{paths[]}` | `E_UNSUPPORTED`、`E_NOT_FOUND` |
| `ListTracks` | `{offset, limit, sort{field,asc}, filter{keyword, status[], onlyDirty, onlyFailed}}` | `Page<Track>` | `E_INVALID_INPUT` |
| `GetTrack` | `{id}` | `TrackDetail` | `E_NOT_FOUND` |
| `RemoveTracks` | `{ids[]}` | `{removed}` | `E_NOT_FOUND` |
| `ClearLibrary` | — | `{}` | — |
| `ReloadTracks` | `{ids[]}` | `taskID` | `E_NOT_FOUND` |
| `ExportTrackList` | `{ids[], format, fields[]}` | `{text}` | `E_UNSUPPORTED_FORMAT` |
| `GetLibrarySummary` | — | `{total, dirty, failed, skipped}` | — |

补充约定：

1. `ImportPaths` 必须在扫描开始前把路径登记为 `unread`，使前端可立即显示占位行；不得等扫描完成才回填。
2. `ListTracks` 的 `sort.field` 必须支持 `fileName`、`title`、`artist`、`album`、`year`、`trackNo`、`durationMs`、`sizeBytes`、`modifiedAt`、`status`。
3. `RemoveTracks` 只移出列表，不触碰磁盘；前端二次确认文案必须说明这一点。
4. `ImportFromShare` 仅在 Android 有意义，其它平台返回 `E_UNSUPPORTED`。

---

## 4. TagService

职责：标签字段的内存编辑、批量编辑、写入磁盘、字段级简繁转换。

| 方法 | 入参 | 出参 | 主要错误码 |
| --- | --- | --- | --- |
| `SetFields` | `{ids[], patch, mode}` | `{dirtyCount}` | `E_NOT_FOUND`、`E_INVALID_INPUT`、`E_UNSUPPORTED_FORMAT` |
| `ClearFields` | `{ids[], fields[]}` | `{dirtyCount}` | 同上 |
| `ValidateFields` | `{patch}` | `{ok, issues[{field,code,msg}]}` | `E_INVALID_INPUT` |
| `PreviewSave` | `{ids[]}` | `SavePreview` | `E_LOCKED`、`E_PERMISSION` |
| `SaveTracks` | `{ids[], options}` | `taskID` | `E_LOCKED`、`E_PERMISSION`、`E_READONLY`、`E_CORRUPTED` |
| `ConvertTags` | `{ids[], direction, previewOnly}` | `{items[]}` 或 `taskID` | `E_INVALID_INPUT` |

### 4.1 入参细节

`SetFields.mode` 取值：

| 值 | 语义 |
| --- | --- |
| `overwrite` | 写入 patch 中出现的全部字段，空字符串视为清空 |
| `fillEmpty` | 仅当原字段为空时写入 |
| `untouched` | patch 中未出现的字段保持不变（默认） |

规则：patch 中**未出现**的字段一律不改动；要清空必须显式给空字符串并配合 `overwrite`。这条规则是批量编辑不误伤的基础。

`SavePreview`：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| willWrite | int | 实际会写入的条数 |
| skipped | array | `[{id, code, reason}]` |
| totalBytes | int | 预估写入增量 |

`SaveTracks.options`：

| 字段 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| id3Version | string | `2.3` | 仅 MP3 有效，可 `2.4` |
| keepMtime | bool | false | 保留原修改时间 |
| backup | bool | false | 写入前备份 |
| stopOnError | bool | false | 为 true 时首个失败即中止 |

写入规则：

1. 只有 `dirty=true` 的条目会被处理，未修改项计入 skipped 而非失败。
2. 单条失败不影响其余，失败原因累计到 `save:done` 的 `failed[]`。
3. 写入成功后将状态置为 `saved` 并清除 dirty；失败置 `failed`，保留 dirty 以便重试。

---

## 5. MediaService

职责：封面与歌词的读取、替换、导出、清洗。

### 5.1 封面

| 方法 | 入参 | 出参 | 主要错误码 |
| --- | --- | --- | --- |
| `GetCoverThumb` | `{id, size}` | `{dataURL, width, height}` | `E_NOT_FOUND` |
| `GetCover` | `{id}` | `{dataURL, mime, width, height, sizeBytes}` | `E_NOT_FOUND` |
| `SetCoverFromFile` | `{id, path, resize}` | `{preview}` | `E_UNSUPPORTED_FORMAT`、`E_CORRUPTED` |
| `SetCoverFromBytes` | `{id, base64, mime, resize}` | `{preview}` | `E_INVALID_INPUT` |
| `RemoveCover` | `{ids[]}` | `{affected}` | — |
| `ExportCover` | `{id, targetPath}` | `{}` | `E_PERMISSION` |
| `ExtractAllCovers` | `{ids[], dir, naming}` | `taskID` | `E_PERMISSION` |

规则：

1. `size` 取值限定 64 / 128 / 256，后端按 LRU 缓存缩略图，避免列表反复解码。
2. `dataURL` 仅用于 ≤256px 缩略图与 ≤2MB 的封面预览；超过 2MB 改用临时文件路径返回，防止事件载荷膨胀。
3. `resize` 结构为 `{enabled, maxBytes, maxWidth, maxHeight, formats[]}`，三级约束顺序固定为体积 → 尺寸 → 质量。
4. `RemoveCover` 只改内存，随 `SaveTracks` 落盘。

### 5.2 歌词

| 方法 | 入参 | 出参 | 主要错误码 |
| --- | --- | --- | --- |
| `GetLyrics` | `{id}` | `LyricInfo + {text}` | `E_NOT_FOUND` |
| `SetLyrics` | `{id, text}` | `{hasTimeline, lines}` | `E_INVALID_INPUT` |
| `ImportLRC` | `{id, path, forcedEncoding?}` | `{text, encoding, hasTimeline}` | `E_ENCODING` |
| `ExportLRC` | `{id, targetPath, encoding}` | `{}` | `E_PERMISSION`、`E_ENCODING` |
| `CleanLyrics` | `{id, ops[]}` | `{text, removedLines}` | `E_INVALID_INPUT` |
| `OffsetLyrics` | `{id, offsetMs}` | `{text}` | `E_INVALID_INPUT` |

规则：

1. `ops` 支持 `dedupeTimestamp`、`stripTimestamp`、`dropEmptyLines`、`dropHeaderTags`，顺序按调用方顺序执行。
2. `forcedEncoding` 用于自动探测失败时的人工干预；不传则按 BOM → UTF-8 → GB18030/Big5 统计判定。
3. 纯文本歌词写入标签时不得伪造时间轴。

---

## 6. MatchService

职责：在线数据源管理、单文件候选搜索、候选应用、批量匹配。

| 方法 | 入参 | 出参 | 主要错误码 |
| --- | --- | --- | --- |
| `ListProviders` | — | `ProviderInfo[]` | — |
| `UpdateProviders` | `enabled[], order[]` | `ProviderInfo[]` | `E_INVALID_INPUT` |
| `ResetProviders` | — | `ProviderInfo[]` | — |
| `SearchCandidates` | `trackId, providerIds[]` | `CandidateSearchResult` | `E_NETWORK`、`E_RATE_LIMITED` |
| `GetCandidates` | `trackId` | `CandidateSearchResult` | `E_NOT_FOUND` |
| `PreviewCandidate` | `trackId, candidateId` | `CandidateDetail{tags, cover?, lyrics?}` | `E_NOT_FOUND`、`E_NETWORK` |
| `ApplyCandidate` | `trackId, candidateId, strategy, fields[]` | `ApplyResult{applied[], track, dirty}` | `E_INVALID_INPUT` |
| `StartBatchMatch` | `ids[], providerIds[], limit` | `MatchReport`（含 `taskId`） | `E_NETWORK`、`E_CONFLICT` |
| `GetMatchReport` | `taskId` | `MatchReport` | `E_NOT_FOUND` |
| `SearchLyrics` | `trackId, providerIds[]` | `MediaCandidate[]` | `E_NETWORK` |
| `SearchCover` | `trackId, providerIds[]` | `MediaCandidate[]` | `E_NETWORK` |
| `ApplyMedia` | `trackId, candidateId, kind` | `ApplyResult` | `E_NOT_FOUND` |

> 与 v1 初稿的差异（实现阶段调整，理由见 6.2）：
> ① `SearchCandidates` / `StartBatchMatch` 改为**同步返回结果**而不是只给 `taskID`；
> ② `StartBatchMatch` 去掉 `fields[]` 与 `strategy`，批量阶段只收集候选；
> ③ 新增 `ApplyMedia`，供"只换封面/只换歌词"直接应用；
> ④ `GetCandidates` 与 `SearchCandidates` 统一返回 `CandidateSearchResult`（候选 + 逐源失败原因）。

### 6.1 关键规则

1. **候选不落库**：仅存内存，`trackId` 失效或应用重启即丢弃；`GetCandidates` 在无缓存时返回空数组而非错误。
2. **应用只改内存**：`ApplyCandidate` 不写盘，用户确认后统一走 `SaveTracks`。
3. **封面开关优先**：设置中"保留原始封面"为真时，即便 `strategy=overwrite` 也不覆盖已有封面。
4. **降级链**：按 `order` 顺序请求，单源失败记录原因并继续下一源；全部失败时 `GetCandidates` 返回空并携带 `errors[]`。
5. **并发上限**：同一批匹配内对同一源并发不超过设置值（默认 3），超时默认 8 秒。

`MatchReport`：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| total | int | 参与匹配的曲目数 |
| matched | int | 至少有一个候选的曲目数 |
| noCandidate | int | 一个候选都没有的曲目数 |
| noResult | string[] | 上述曲目的 `trackId`，供复核队列显示 |
| failed | array | `[{providerId, providerName, code, reason, count}]`，`count` 是整批失败次数 |
| cancelled | bool | 用户中途取消；已收集的候选仍然有效 |
| taskId | string | 关联任务 ID，可用于 `TaskService.Cancel` 与 `GetMatchReport` |

### 6.2 实现期决策

1. **同步返回而非派发任务**：九个源是**并发**请求的，单曲搜索的最坏耗时等于单个源超时（默认 8 秒），批量匹配则复用扫描任务同一套"同步调用 + `task:progress` 事件"模式。派发任务只会让前端多订阅一次结果事件，且要额外处理"结果事件先于订阅到达"的时序问题。
2. **批量只收集候选**：`StartBatchMatch` 不带策略。应用发生在 `MatchQueueView` 的逐条复核里。中断时已收集的候选仍然可用（`cancelled=true`），不会出现半改半未改的曲库。
3. **失败原因与候选一同返回**：只有候选列表时，用户无法区分"这首歌网上没有"和"九个源全部超时"，前者该放弃、后者该重试。
4. **候选 ID 携带取图线索**：形如 `源:发布ID\x1f封面URL`，第三方地址不出后端，前端只拿候选 ID。

---

## 7. RenameService

职责：模板与正则重命名、反向解析、文件名简繁转换。预览与执行必须共用同一套参数结构。

| 方法 | 入参 | 出参 | 主要错误码 |
| --- | --- | --- | --- |
| `ValidateTemplate` | `{template}` | `{ok, unknown[], sample}` | `E_INVALID_INPUT` |
| `PreviewRename` | `RenameRequest` | `RenamePreview[]` | `E_INVALID_INPUT`、`E_CONFLICT` |
| `ApplyRename` | `RenameRequest` | `taskID` | `E_CONFLICT`、`E_LOCKED`、`E_PERMISSION` |
| `PreviewParseName` | `{ids[], pattern}` | `ParsePreview[]` | `E_INVALID_INPUT` |
| `ApplyParseName` | `{ids[], pattern, mappings}` | `{dirtyCount}` | `E_INVALID_INPUT` |
| `ConvertFilenames` | `{ids[], direction, followFiles, previewOnly}` | `{items[]}` 或 `taskID` | `E_CONFLICT` |

`RenameRequest`：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| ids | array | 目标曲目 |
| mode | string | `template` / `regex` |
| template | string | 模板模式使用，占位符 `@1`–`@8` |
| regex | string | 正则模式使用，支持命名捕获组 |
| mappings | object | 捕获组 → 字段 |
| conflictPolicy | string | `appendIndex`（默认）/ `skip` |
| followFiles | bool | 是否连带 `.lrc` 与封面文件 |
| sanitize | bool | 是否替换非法字符，默认 true |

规则：

1. 预览结果必须与执行结果逐条一致，冲突判定逻辑共用同一实现。
2. 模板渲染为空、仅剩非法字符、超长截断后重名，均归入 `skipReason`，不进入执行。
3. `ApplyRename` 按文件逐个提交，任一条失败不影响已成功项；失败项保留原名与 dirty 状态。
4. 重命名成功后必须更新 `Track.fileName` 与 `path`，`id` 不变。

---

## 8. HistoryService

| 方法 | 入参 | 出参 | 主要错误码 |
| --- | --- | --- | --- |
| `ListSnapshots` | `{offset, limit, opTypes[]}` | `Page<SnapshotSummary>` | — |
| `GetSnapshot` | `{id}` | `SnapshotDetail` | `E_NOT_FOUND` |
| `RestoreSnapshot` | `{id, fileIds[]?}` | `taskID` | `E_NOT_FOUND`、`E_LOCKED` |
| `DeleteSnapshot` | `{id}` | `{}` | `E_NOT_FOUND` |
| `ClearHistory` | — | `{}` | — |
| `GetHistoryStats` | — | `{count, bytes, limit, oldestAt}` | — |

`SnapshotDetail`：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| id | string | 快照标识 |
| createdAt | string | 创建时间 |
| opType | string | `save` / `rename` / `restore` / `convert` |
| files | array | `[{path, fileName, tags}]` |
| missing | array | 恢复时已不存在的路径 |

规则：

1. 恢复以文件为粒度，缺失文件跳过并计入 `missing`。
2. 恢复本身生成一条 `opType=restore` 的快照，保证可再撤销。
3. `fileIds` 为空表示恢复整批。
4. 历史容量上限由设置控制，超限按时间从旧到新清理，不清理 `restore` 类型的最近一条。

---

## 9. SettingsService

| 方法 | 入参 | 出参 | 主要错误码 |
| --- | --- | --- | --- |
| `GetSettings` | — | `Settings` | — |
| `UpdateSettings` | `{patch}` | `Settings` | `E_INVALID_INPUT` |
| `ResetSettings` | `{group?}` | `Settings` | — |
| `GetAppInfo` | — | `AppInfo` | — |

设置分组字段：

| 分组 | 字段 |
| --- | --- |
| search | defaultFields[], caseSensitive, includeFileName |
| lyric | defaultEncoding, preferSynced, cleanOps[] |
| cover | resize{enabled,maxBytes,maxWidth,maxHeight,formats[]}, keepOriginal |
| write | id3Version, keepMtime, backup, retryCount |
| ui | locale, theme, compactRows, defaultSort{field,desc}, columnOrder[], visibleColumns[], columnWidths{} |
| providers | order[], enabled{}, allowNetwork, timeoutSeconds, concurrency, searchLimit, capabilities{source:{tags,cover,lyrics}}, lastfmApiKey |
| history | limitBytes, storeCover, storeLyrics, maxSnapshotBytes |

- `columnOrder` 是全部列的顺序，`visibleColumns` 是其中可见的子集，`columnWidths` 是像素宽度；
  三者都在 `settings.jsonc` 中持久化，隐藏再显示不会改变列的位置。
- `providers.searchLimit`（1–50，默认 10）是**每个源**单次搜索的候选上限，
  单曲、媒体与批量搜索统一读取它，不再各自硬编码。
- `providers.capabilities` 是能力开关。真正生效条件 =
  `enabled[源] && source 声明该能力 && capabilities[源][能力]`；
  预览层与应用层都会检查，前端按钮只是这个状态的视图。
- 默认只启用 `musicbrainz` 与 `coverart`；旧配置若仍是 v1 的原始默认值，
  升级时自动收敛到新默认，用户改过的选择一律保留。

约定：

1. `UpdateSettings` 返回生效后的**全量**设置，前端以返回值为准覆盖本地状态，避免增量合并出错。
2. `locale` 变更必须即时生效，不要求重启。
3. 设置持久化失败要回滚内存值并返回错误，不允许"界面显示已改、实际未存"。

---

## 10. SystemService

| 方法 | 入参 | 出参 | 主要错误码 |
| --- | --- | --- | --- |
| `OpenFilesDialog` | `{filters[], multi}` | `{paths[]}` | `E_UNSUPPORTED`、`E_CANCELLED` |
| `OpenDirectoryDialog` | — | `{path}` | `E_UNSUPPORTED`（Android） |
| `SaveFileDialog` | `{defaultName, filters[]}` | `{path}` | `E_UNSUPPORTED`（Android） |
| `ExportFiles` | `{paths[], destDir?}` | `taskID` | `E_PERMISSION`、`E_UNSUPPORTED` |
| `ShareFiles` | `{paths[]}` | `{}` | `E_UNSUPPORTED` |
| `RevealInFileManager` | `{path}` | `{}` | `E_UNSUPPORTED` |
| `OpenExternal` | `{url, allowlistKey}` | `{}` | `E_INVALID_INPUT` |
| `CheckForUpdate` | `{silent}` | `{hasUpdate, version, notes, url}` | `E_NETWORK` |

约定：

1. `OpenExternal` 必须白名单校验，禁止前端传入任意 URL。
2. Android 上 `ExportFiles` 目标为应用沙箱目录，成功后由前端引导 `ShareFiles`。
3. `SaveFileDialog` 在 Android 返回 `E_UNSUPPORTED`，前端需隐藏该入口而非捕获错误后弹窗。

---

## 11. TaskService

| 方法 | 入参 | 出参 | 主要错误码 |
| --- | --- | --- | --- |
| `Cancel` | `{taskID}` | `{}` | `E_NOT_FOUND` |
| `CancelAll` | — | `{cancelled}` | — |
| `GetTask` | `{taskID}` | `TaskState` | `E_NOT_FOUND` |
| `ListActiveTasks` | — | `TaskState[]` | — |

规则：

1. `Cancel` 返回时任务可能仍在收尾，前端以 `task:cancelled` 事件为结束信号。
2. 任务状态在内存中保留 5 分钟供查询，超时清理。
3. 同一时刻同类任务只允许一个：扫描、保存、批量匹配互斥，重复发起返回已有 `taskID`。

---

## 12. 事件清单

### 12.1 任务类事件

| 事件 | 载荷 | 触发时机 |
| --- | --- | --- |
| `scan:progress` | `{taskID, done, total, current, added, skipped}` | 每 200ms 或每 50 项合并推送，避免刷屏 |
| `scan:done` | `{taskID, added, skipped, failed[]}` | 扫描结束 |
| `save:progress` | `{taskID, done, total, current, failed}` | 同上节流 |
| `save:done` | `{taskID, ok, skipped, failed[{id,code,reason}]}` | 保存结束 |
| `match:progress` | `{taskID, done, total, current, matched}` | 批量匹配 |
| `match:done` | `MatchReport` | 批量匹配结束 |
| `rename:progress` / `rename:done` | 同构 | 重命名 |
| `restore:progress` / `restore:done` | `{taskID, done, total}` / `{taskID, restored, missing[]}` | 快照恢复 |
| `cover:extract:progress` / `done` | `{taskID, done, total}` / `{taskID, ok, failed[]}` | 批量提取封面 |
| `export:progress` / `done` | 同上 | 导出文件 |
| `task:cancelled` | `{taskID, kind}` | 任一任务被取消后确认终止 |

### 12.2 业务类事件

| 事件 | 载荷 | 说明 |
| --- | --- | --- |
| `match:candidates` | `{trackId, candidates[]}` | 单文件搜索的异步结果 |
| `library:changed` | `{total, dirty, failed, skipped}` | 顶栏角标与统计刷新 |
| `settings:changed` | `Settings` | 设置变更；历史容量上限据此即时重配 |
| `files:dropped` | `{paths[], dropTarget}` | 操作系统拖放文件到标记了 `data-file-drop-target` 的区域 |
| `app:update:available` | `{version, notes, url}` | 静默检查结果 |

拖放只是把路径交给 `LibraryService.ImportPaths`，不绕开格式嗅探与快速探测。

### 12.3 前端到后端

前端不通过事件下发指令，一律走服务方法。仅一个例外：Android 的返回键与分享入口由平台层转成方法调用，不走事件。

---

## 13. 关键时序

### 13.1 导入并读取

```mermaid
sequenceDiagram
  participant UI
  participant L as LibraryService
  participant T as TaskRunner
  UI->>L: ImportPaths(paths, recursive)
  L-->>UI: taskID
  L-->>UI: scan:progress（占位行逐批出现）
  T-->>UI: library:changed
  L-->>UI: scan:done(added, skipped, failed)
  UI->>L: ListTracks(offset 0, limit 500)
  L-->>UI: Page<Track>
```

### 13.2 编辑与保存

```mermaid
sequenceDiagram
  participant UI
  participant G as TagService
  UI->>G: SetFields(ids, patch, overwrite)
  G-->>UI: dirtyCount
  UI->>G: PreviewSave(ids)
  G-->>UI: willWrite / skipped（用户确认）
  UI->>G: SaveTracks(ids, options)
  G-->>UI: taskID
  G-->>UI: save:progress ×N
  G-->>UI: save:done(ok, failed[])
```

### 13.3 单文件匹配并应用

```mermaid
sequenceDiagram
  participant UI
  participant M as MatchService
  participant G as TagService
  UI->>M: SearchCandidates(trackId, providerIds)
  M-->>UI: taskID
  M-->>UI: match:candidates
  UI->>M: PreviewCandidate(trackId, candidateId)
  M-->>UI: tags / cover / lyric
  UI->>M: ApplyCandidate(trackId, candidateId, strategy, fields)
  M-->>UI: dirtyCount
  UI->>G: SaveTracks([trackId], options)
```

### 13.4 重命名

```mermaid
sequenceDiagram
  participant UI
  participant R as RenameService
  UI->>R: ValidateTemplate(template)
  R-->>UI: ok / unknown[]
  UI->>R: PreviewRename(RenameRequest)
  R-->>UI: RenamePreview[]（用户确认）
  UI->>R: ApplyRename(RenameRequest)
  R-->>UI: taskID → rename:progress → rename:done
```

---

## 14. 接口与需求的映射

| 需求域 | 主要接口 |
| --- | --- |
| S1 导入与列表（FR-01） | LibraryService 全部 |
| S2 标签读写（FR-02） | TagService 全部 |
| S3 音频属性（FR-03） | `GetTrack`（AudioProps）、`ListTracks` 排序字段 |
| S4 在线匹配（FR-06） | MatchService 全部 |
| S5 封面（FR-04） | MediaService 封面组 |
| S6 歌词（FR-05） | MediaService 歌词组 |
| S7 重命名（FR-07） | RenameService 模板/正则 |
| S8 反向解析（FR-07） | `PreviewParseName` / `ApplyParseName` |
| S9 简繁（FR-08） | `TagService.ConvertTags`、`RenameService.ConvertFilenames` |
| S10 历史（FR-09） | HistoryService 全部 |
| S11 设置与国际化（FR-10） | SettingsService、`settings:changed` |
| S12 更新（FR-11） | `CheckForUpdate`、`app:update:available` |
| 平台约束（3.3） | SystemService 的 `E_UNSUPPORTED` 分支 |

---

## 15. 兼容与演进

| 规则 | 说明 |
| --- | --- |
| 新增字段 | DTO 只增不改；前端忽略未知字段，后端缺失字段给默认值 |
| 方法废弃 | 保留旧方法两个版本，内部转调新方法，标注 `@deprecated`；不直接删除 |
| 错误码新增 | 新增码必须在前端有兜底分支（默认提示 + 查看日志），不允许未处理码导致白屏 |
| 任务协议 | `taskID` + 三类事件（progress/done/cancelled）为稳定协议，新增任务类型沿用同一结构 |
| 文档同步 | 接口变更须同时更新本文档与绑定生成物，二者不一致视为缺陷 |

---

## 16. 待确认问题

| 编号 | 问题 | 影响 |
| --- | --- | --- |
| I-1 | 封面预览超过 2MB 时改走临时文件路径，是否需要在协议层统一"大对象走文件"的规则 | 事件载荷与前端解码压力 |
| I-2 | `ListTracks` 是否需要在后端保留过滤结果集，以便分页稳定（否则前端滚动中数据变动会错位） | 分页一致性与内存占用 |
| I-3 | 保存是否允许"仅写指定字段"（当前设计为整条记录写） | 未知帧保留与快照复杂度 |
| I-4 | 批量匹配是否允许中途查看已应用结果并逐条撤销 | 与历史快照粒度相关 |
| I-5 | `SearchCandidates` 是否需要支持"按专辑批量搜索"，一次返回整张专辑的候选 | 专辑场景效率 |
| I-6 | 任务互斥策略是否要放开（允许保存与匹配并行） | 并发安全与实现复杂度 |
