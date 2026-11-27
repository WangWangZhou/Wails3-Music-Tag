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
  // 国内源默认关闭，需要时再打开。
  "providers": {
    "order": ["musicbrainz", "coverart", "itunes", "lrclib", "lastfm", "netease", "qq", "kugou", "kuwo"],
    "enabled": {
      "musicbrainz": true,
      "coverart": true,
      "itunes": true,
      "lrclib": true,
      // Last.fm 需要自己的 API Key，填写后把这里改成 true
      "lastfm": false,
      "netease": false,
      "qq": false,
      "kugou": false,
      "kuwo": false
    },
    "allowNetwork": true,
    "timeoutSeconds": 8,
    "concurrency": 3,
    "lastfmApiKey": ""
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

  // 界面
  "ui": {
    // 空串表示跟随系统语言
    "locale": "",
    "theme": "system",
    "compactRows": false,
    "defaultSort": { "field": "fileName", "desc": false },
    "visibleColumns": ["title", "artist", "album", "format", "duration", "bitrate", "size", "status"]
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
