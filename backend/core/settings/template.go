package settings

import (
	"fmt"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// defaultTemplate 是首次运行写出的配置文件。
//
// 为什么要写一份带注释的模板，而不是把默认值序列化出去：
// 用户打开文件时就能看到每一项是干什么的、哪些源默认关闭，
// 不需要再去翻文档。模板的内容必须与 Defaults 保持一致，
// 有 TestDefaultTemplateMatchesDefaults 守着，改默认值忘了改这里会立刻报错。
const defaultTemplate = `// Melotag 设置文件（JSONC：允许注释与尾逗号）
// 直接编辑后保存即可生效；程序保存设置时会保留这里的注释。
{
  // 配置版本，用于将来迁移，请勿手改。
  "version": %d,

  // 搜索默认值
  "search": {
    "defaultFields": ["title", "artist", "album"],
    "caseSensitive": false,
    "includeFileName": true
  },

  // 在线源：order 即优先级，enabled 是总开关。
  // 默认只开 QQ 音乐与网易云音乐两个国内 Web 接口，其余按需打开。
  "providers": {
    "order": ["musicbrainz", "coverart", "itunes", "lrclib", "lastfm", "netease", "qq", "kugou", "kuwo"],
    "enabled": {
      "musicbrainz": false,
      "coverart": false,
      "itunes": false,
      "lrclib": false,
      // Last.fm 需要自己的 API Key，填写后把这里改成 true
      "lastfm": false,
      "netease": true,
      "qq": true,
      "kugou": false,
      "kuwo": false
    },
    "allowNetwork": true,
    "timeoutSeconds": 8,
    "concurrency": 3,
    // 每个源单次搜索最多返回多少条候选（1–50）
    "searchLimit": 10,
    // 每个源可用的能力开关：只有源已勾选且这里为 true 才会真正生效
    "capabilities": {
      "musicbrainz": { "tags": true, "cover": true, "lyrics": false },
      "coverart":    { "tags": false, "cover": true, "lyrics": false },
      "itunes":      { "tags": true, "cover": true, "lyrics": false },
      "lrclib":      { "tags": false, "cover": false, "lyrics": true },
      "lastfm":      { "tags": true, "cover": false, "lyrics": false },
      "netease":     { "tags": true, "cover": true, "lyrics": true },
      "qq":          { "tags": true, "cover": false, "lyrics": true },
      "kugou":       { "tags": true, "cover": true, "lyrics": true },
      "kuwo":        { "tags": true, "cover": true, "lyrics": false }
    },
    // 需要 Key 的源统一在这里填；lastfmApiKey 是旧配置兼容键
    "apiKeys": { "lastfm": "" },
    "lastfmApiKey": ""
  },

  // 在线匹配策略：fields 决定「应用到内存」与自动匹配会写哪些字段。
  // enabled 表示是否采纳该字段，overwrite 表示是否覆盖已有的非空值。
  // 默认只开封面与歌词；文本字段要不要采纳，请在匹配策略面板里显式勾选。
  // 逐个字段的「＋ 加入」不受这里限制。
  "match": {
    "fields": {
      "cover":        { "enabled": true,  "overwrite": true },
      "lyrics":       { "enabled": true,  "overwrite": true },
      "title":        { "enabled": false, "overwrite": false },
      "artist":       { "enabled": false, "overwrite": false },
      "album":        { "enabled": false, "overwrite": false },
      "albumArtist":  { "enabled": false, "overwrite": false },
      "composer":     { "enabled": false, "overwrite": false },
      "lyricist":     { "enabled": false, "overwrite": false },
      "genre":        { "enabled": false, "overwrite": false },
      "year":         { "enabled": false, "overwrite": false },
      "trackNumber":  { "enabled": false, "overwrite": false },
      "trackTotal":   { "enabled": false, "overwrite": false },
      "discNumber":   { "enabled": false, "overwrite": false },
      "discTotal":    { "enabled": false, "overwrite": false },
      "comment":      { "enabled": false, "overwrite": false }
    },
    // 标题里带 instrumental / 伴奏 / 纯音乐 等标记时，不去下载歌词
    "skipInstrumental": true
  },

  // 歌词
  "lyrics": {
    "defaultEncoding": "utf-8",
    "preferSynced": true,
    "cleanOps": ["reorder", "dropEmpty"]
  },

  // 封面压缩：先看体积，再限尺寸，最后才降质量
  "cover": {
    "resize": {
      "enabled": true,
      "maxBytes": 1048576,
      "maxWidth": 1200,
      "maxHeight": 1200,
      "formats": ["jpeg", "png"]
    },
    // 为真时，匹配结果不会覆盖已有封面
    "keepOriginal": false
  },

  // 写盘策略
  "write": {
    "id3Version": "",
    "keepMtime": true,
    "backup": false,
    "retryCount": 2
  },

  // 界面：columnOrder 是全部列的顺序，visibleColumns 是其中可见的子集。
  // columnWidths 省略时由程序按默认宽度补齐，拖拽表头即可修改。
  "ui": {
    // 空串表示跟随系统语言
    "locale": "",
    "theme": "system",
    "compactRows": false,
    "defaultSort": { "field": "fileName", "desc": false },
    "columnOrder": ["fileName", "dir", "format", "title", "artist", "album", "albumArtist", "year", "trackNumber", "genre", "composer", "lyricist", "comment", "cover", "lyrics", "bitDepth", "channels", "sampleRate", "bitrate", "duration", "modTime", "status"],
    "visibleColumns": ["fileName", "title", "artist", "album", "format", "duration", "bitrate", "status"],
    // auto 按窗口铺满；fixed 保持下方 columnWidths 的像素宽度，列多时横向滚动
    "columnWidthMode": "auto",
    // 标签编辑卡片停靠的一侧：right（默认）或 left，也可以直接把卡片拖过去
    "editorSide": "right",
    // 工具栏按钮的呈现：icon（仅图标）、iconText（图标+文字，默认）、text（仅文字）
    "toolbarMode": "iconText"
  },

  // 历史快照：容量按"数据库 + 封面文件"合计计算
  "history": {
    "limitBytes": %d,
    "storeCover": true,
    "storeLyrics": true,
    "maxSnapshotBytes": 524288000
  }
}
`

// defaultFile 生成首次运行时写入的配置文本。
// limitBytes 由平台决定（桌面 100GB、Android 2GB），所以不能写死在模板里。
func defaultFile(s model.Settings) []byte {
	return []byte(fmt.Sprintf(defaultTemplate, s.Version, s.History.LimitBytes))
}
