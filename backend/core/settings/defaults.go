// Package settings 负责应用设置的读写、合并与校验。
//
// 存储格式是 JSONC（带注释与尾逗号的 JSON）：用户可以直接打开
// settings.jsonc 修改，注释在程序保存后依然保留。为此写入路径不是
// "重新序列化整个结构"，而是用 hujson 在语法树上就地改被修改的节点。
package settings

import (
	"runtime"
	"strings"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// CurrentVersion 用于将来的配置迁移。
const CurrentVersion = 4

// 平台默认容量：桌面按 100GB，Android 按 2GB。
// 手机存储有限，把桌面的默认值搬过去会直接把设备写满。
const (
	desktopHistoryLimit = int64(100) << 30
	androidHistoryLimit = int64(2) << 30
)

// ProviderIDs 是内置在线源的稳定标识，顺序即默认优先级。
var ProviderIDs = []string{
	"musicbrainz",
	"coverart",
	"itunes",
	"lrclib",
	"lastfm",
	"netease",
	"qq",
	"kugou",
	"kuwo",
}

// DomesticProviders 标记国内 Web 接口，供后续合规提示使用。
var DomesticProviders = map[string]bool{
	"netease": true,
	"qq":      true,
	"kugou":   true,
	"kuwo":    true,
}

// Defaults 返回一份完整的默认设置。
func Defaults() model.Settings {
	// 默认只开两个国内 Web 接口：QQ 音乐与网易云音乐。
	// 其余源按需开启，避免首次联网就同时打九个接口。
	enabled := defaultEnabled()

	limit := desktopHistoryLimit
	if runtime.GOOS == "android" {
		limit = androidHistoryLimit
	}

	return model.Settings{
		Version: CurrentVersion,
		Search: model.SearchSettings{
			DefaultFields:   []string{"title", "artist", "album"},
			CaseSensitive:   false,
			IncludeFileName: true,
		},
		Providers: model.ProvidersSettings{
			Order:          append([]string(nil), ProviderIDs...),
			Enabled:        enabled,
			AllowNetwork:   true,
			TimeoutSeconds: 8,
			Concurrency:    3,
			SearchLimit:    10,
			Capabilities:   DefaultCapabilities(),
			LastFMAPIKey:   "",
			APIKeys:        map[string]string{"lastfm": ""},
		},
		Lyrics: model.LyricsSettings{
			DefaultEncoding: "utf-8",
			PreferSynced:    true,
			CleanOps:        []string{"reorder", "dropEmpty"},
		},
		Match: model.MatchSettings{
			Fields:           DefaultMatchFields(),
			SkipInstrumental: true,
		},
		Cover: model.CoverSettings{
			Resize: model.ResizeSettings{
				Enabled:   true,
				MaxBytes:  1 << 20,
				MaxWidth:  1200,
				MaxHeight: 1200,
				Formats:   []string{"jpeg", "png"},
			},
			KeepOriginal: false,
		},
		Write: model.WriteSettings{
			ID3Version: "",
			KeepMtime:  true,
			Backup:     false,
			RetryCount: 2,
		},
		UI: model.UISettings{
			Locale:          "",
			Theme:           "system",
			CompactRows:     false,
			DefaultSort:     model.SortSetting{Field: "fileName", Desc: false},
			ColumnOrder:     append([]string(nil), model.ColumnKeys...),
			VisibleColumns:  []string{"fileName", "title", "artist", "album", "format", "duration", "bitrate", "status"},
			ColumnWidths:    DefaultColumnWidths(),
			ColumnWidthMode: "auto",
			EditorSide:      "right",
			// 默认带文字：纯图标工具栏不悬停就不知道每个按钮做什么。
			ToolbarMode: "iconText",
		},
		History: model.HistorySettings{
			LimitBytes:       limit,
			StoreCover:       true,
			StoreLyrics:      true,
			MaxSnapshotBytes: 500 << 20,
		},
	}
}

// DefaultCapabilities 返回每个源默认激活的能力。
// 与 provider/default.go 的 Info().Capabilities 保持一致；
// 这里是设置层的默认值，真正有哪些能力仍由 provider 自己声明。
func DefaultCapabilities() map[string]map[string]bool {
	caps := map[string]map[string]bool{
		"musicbrainz": {"tags": true, "cover": true, "lyrics": false},
		"coverart":    {"tags": false, "cover": true, "lyrics": false},
		"itunes":      {"tags": true, "cover": true, "lyrics": false},
		"lrclib":      {"tags": false, "cover": false, "lyrics": true},
		"lastfm":      {"tags": true, "cover": false, "lyrics": false},
		"netease":     {"tags": true, "cover": true, "lyrics": true},
		"qq":          {"tags": true, "cover": false, "lyrics": true},
		"kugou":       {"tags": true, "cover": true, "lyrics": true},
		"kuwo":        {"tags": true, "cover": true, "lyrics": false},
	}
	return caps
}

// DefaultMatchFields 返回匹配策略的默认规则：只启用「封面」与「歌词」，
// 其余文本字段默认不勾选。
//
// 为什么不默认全开：自动匹配一次就会把十几个文本字段一起盖掉，
// 而用户点「在线匹配」大多只是想换张封面或补份歌词；文本字段要不要
// 采纳应当由用户显式勾选。逐字段的「＋ 加入」不受这里限制。
func DefaultMatchFields() map[string]model.MatchFieldRule {
	keys := []string{
		"cover", "lyrics",
		"title", "artist", "album", "albumArtist", "composer", "lyricist",
		"genre", "year", "trackNumber", "trackTotal", "discNumber", "discTotal", "comment",
	}
	out := make(map[string]model.MatchFieldRule, len(keys))
	for _, k := range keys {
		on := k == "cover" || k == "lyrics"
		out[k] = model.MatchFieldRule{Enabled: on, Overwrite: on}
	}
	return out
}

// DefaultColumnWidths 返回每列的默认像素宽度。
func DefaultColumnWidths() map[string]int {
	w := map[string]int{
		"fileName": 240, "dir": 200, "format": 72, "title": 180, "artist": 140,
		"album": 160, "albumArtist": 140, "year": 72, "trackNumber": 80,
		"genre": 120, "composer": 140, "lyricist": 140, "comment": 200,
		"cover": 72, "lyrics": 72, "bitDepth": 72, "channels": 72,
		"sampleRate": 96, "bitrate": 88, "duration": 88, "modTime": 150, "status": 88,
	}
	return w
}

// defaultEnabled 返回当前版本的默认启用集合，供迁移与设置重置共用。
func defaultEnabled() map[string]bool {
	out := make(map[string]bool, len(ProviderIDs))
	for _, id := range ProviderIDs {
		out[id] = id == "qq" || id == "netease"
	}
	return out
}

// migrate 把旧版本的配置收敛到当前版本的默认值。
//
// v3 改变了"默认启用哪些源"这一语义：v1/v2 的启用集合可能是稀疏的
// （JSONC 里只写了 true 的项，false 靠 Normalize 补默认值）。
// 靠"集合恰好等于旧默认"判断已不可靠，所以旧版本一律重置为新默认，
// 并在 Open 里把版本和启用集合一起写回磁盘，避免每次启动又重置一次。
//
// 只按版本分段，不无条件重置：v3 用户可能已经调过启用集合，
// 升到 v4 时不该被连带改回去。
func migrate(s *model.Settings) {
	if s.Version >= CurrentVersion {
		return
	}
	if s.Version < 3 {
		s.Providers.Enabled = defaultEnabled()
	}
	s.Version = CurrentVersion
}

// Normalize 把缺失或越界的值收敛到合法范围。
//
// 为什么不直接信任文件内容：settings.jsonc 允许用户手改，
// 手改出错时不能因为一个 0 值的超时时间就让所有请求立刻失败。
func Normalize(s model.Settings) model.Settings {
	d := Defaults()
	oldVersion := s.Version
	migrate(&s)

	if s.Version <= 0 {
		s.Version = CurrentVersion
	}

	if len(s.Search.DefaultFields) == 0 {
		s.Search.DefaultFields = d.Search.DefaultFields
	}

	if len(s.Providers.Order) == 0 {
		s.Providers.Order = d.Providers.Order
	}
	// 顺序表里只保留已知源，并补上被漏掉的源，避免升级后新源永远不生效。
	s.Providers.Order = completeOrder(s.Providers.Order)
	if s.Providers.Enabled == nil {
		s.Providers.Enabled = d.Providers.Enabled
	} else {
		for _, id := range ProviderIDs {
			if _, ok := s.Providers.Enabled[id]; !ok {
				s.Providers.Enabled[id] = d.Providers.Enabled[id]
			}
		}
	}
	if s.Providers.TimeoutSeconds < 1 || s.Providers.TimeoutSeconds > 60 {
		s.Providers.TimeoutSeconds = d.Providers.TimeoutSeconds
	}
	if s.Providers.Concurrency < 1 || s.Providers.Concurrency > 8 {
		s.Providers.Concurrency = d.Providers.Concurrency
	}
	if s.Providers.SearchLimit < 1 || s.Providers.SearchLimit > 50 {
		s.Providers.SearchLimit = d.Providers.SearchLimit
	}
	if s.Providers.Capabilities == nil {
		s.Providers.Capabilities = d.Providers.Capabilities
	} else {
		for id, caps := range d.Providers.Capabilities {
			existing, ok := s.Providers.Capabilities[id]
			if !ok {
				s.Providers.Capabilities[id] = caps
				continue
			}
			for cap, on := range caps {
				if _, has := existing[cap]; !has {
					existing[cap] = on
				}
			}
		}
	}
	// 旧配置只有 lastfmApiKey；新配置统一从 apiKeys 读，但要保留旧值继续生效。
	if s.Providers.APIKeys == nil {
		s.Providers.APIKeys = d.Providers.APIKeys
	}
	if v := strings.TrimSpace(s.Providers.LastFMAPIKey); v != "" && strings.TrimSpace(s.Providers.APIKeys["lastfm"]) == "" {
		s.Providers.APIKeys["lastfm"] = v
	}
	if v := s.Providers.APIKeys["lastfm"]; v != "" {
		s.Providers.LastFMAPIKey = v
	}

	// 旧配置没有 match 段：整段取默认值（包括"跳过伴奏歌词"这一项）。
	// 已有段只补新增字段，用户关掉过的字段不能被下次启动又打开。
	//
	// v3 及更早写出的配置例外：那会儿 15 个字段默认全是勾选状态，
	// 而 v4 把默认收敛成「封面 + 歌词」。只换 Fields 而保留
	// skipInstrumental，避免把用户自己关掉的开关翻回默认值。
	if s.Match.Fields == nil {
		s.Match = d.Match
	} else {
		if oldVersion < 4 {
			s.Match.Fields = d.Match.Fields
		}
		for k, v := range d.Match.Fields {
			if _, has := s.Match.Fields[k]; !has {
				s.Match.Fields[k] = v
			}
		}
	}

	if s.Lyrics.DefaultEncoding == "" {
		s.Lyrics.DefaultEncoding = d.Lyrics.DefaultEncoding
	}
	if len(s.Lyrics.CleanOps) == 0 {
		s.Lyrics.CleanOps = d.Lyrics.CleanOps
	}

	if s.Cover.Resize.MaxBytes <= 0 {
		s.Cover.Resize.MaxBytes = d.Cover.Resize.MaxBytes
	}
	if s.Cover.Resize.MaxWidth <= 0 || s.Cover.Resize.MaxHeight <= 0 {
		s.Cover.Resize.MaxWidth = d.Cover.Resize.MaxWidth
		s.Cover.Resize.MaxHeight = d.Cover.Resize.MaxHeight
	}
	if len(s.Cover.Resize.Formats) == 0 {
		s.Cover.Resize.Formats = d.Cover.Resize.Formats
	}

	if s.Write.RetryCount < 0 || s.Write.RetryCount > 5 {
		s.Write.RetryCount = d.Write.RetryCount
	}

	if !validLocale(s.UI.Locale) {
		s.UI.Locale = d.UI.Locale
	}
	if !validTheme(s.UI.Theme) {
		s.UI.Theme = d.UI.Theme
	}
	if s.UI.DefaultSort.Field == "" {
		s.UI.DefaultSort = d.UI.DefaultSort
	}
	// 列顺序只保留已知列并补齐新增列；用户自定义过的顺序不会被打乱。
	s.UI.ColumnOrder = completeColumns(s.UI.ColumnOrder)
	if len(s.UI.VisibleColumns) == 0 || sameVisible(s.UI.VisibleColumns, legacyVisibleColumns) {
		// 旧默认列里没有 fileName，升级时补上；用户自己隐藏的列不能被强行加回。
		s.UI.VisibleColumns = append([]string(nil), d.UI.VisibleColumns...)
	} else {
		visible := s.UI.VisibleColumns[:0]
		for _, key := range s.UI.VisibleColumns {
			if ValidColumn(key) {
				visible = append(visible, key)
			}
		}
		if len(visible) == 0 {
			visible = append([]string(nil), d.UI.VisibleColumns...)
		}
		s.UI.VisibleColumns = visible
	}
	if !validColumnWidthMode(s.UI.ColumnWidthMode) {
		s.UI.ColumnWidthMode = d.UI.ColumnWidthMode
	}
	// 编辑卡片停靠侧只有左右两种，手改出错时回落默认，
	// 不值得为一个纯外观字段让整份设置报错。
	if s.UI.EditorSide != "left" && s.UI.EditorSide != "right" {
		s.UI.EditorSide = d.UI.EditorSide
	}
	// 同理：手改配置写错时回落到默认，不为一个外观字段让整份设置读取失败。
	if !validToolbarMode(s.UI.ToolbarMode) {
		s.UI.ToolbarMode = d.UI.ToolbarMode
	}
	if s.UI.ColumnWidths == nil {
		s.UI.ColumnWidths = d.UI.ColumnWidths
	} else {
		for key, width := range d.UI.ColumnWidths {
			if w, ok := s.UI.ColumnWidths[key]; !ok || w < 40 || w > 800 {
				s.UI.ColumnWidths[key] = width
			}
		}
	}

	// 历史容量的下限是 64MB：再小就连一批快照都存不下，
	// 会让用户以为"撤销坏了"。
	if s.History.LimitBytes < 64<<20 {
		s.History.LimitBytes = d.History.LimitBytes
	}
	if s.History.MaxSnapshotBytes <= 0 {
		s.History.MaxSnapshotBytes = d.History.MaxSnapshotBytes
	}

	return s
}

// Validate 在写入前做一次显式校验，把"能保存但不会生效"的值挡在外面。
func Validate(s model.Settings) error {
	if !validLocale(s.UI.Locale) {
		return model.NewError(model.CodeInvalidInput, "ui.locale", "不支持的语言："+s.UI.Locale)
	}
	if !validTheme(s.UI.Theme) {
		return model.NewError(model.CodeInvalidInput, "ui.theme", "不支持的主题："+s.UI.Theme)
	}
	switch s.Write.ID3Version {
	case "", "2.3", "2.4":
	default:
		return model.NewError(model.CodeInvalidInput, "write.id3Version", "不支持的 ID3 版本："+s.Write.ID3Version)
	}
	if s.Providers.TimeoutSeconds < 1 || s.Providers.TimeoutSeconds > 60 {
		return model.NewError(model.CodeInvalidInput, "providers.timeoutSeconds", "超时时间需在 1–60 秒之间")
	}
	if s.Providers.Concurrency < 1 || s.Providers.Concurrency > 8 {
		return model.NewError(model.CodeInvalidInput, "providers.concurrency", "并发数需在 1–8 之间")
	}
	if s.Providers.SearchLimit < 1 || s.Providers.SearchLimit > 50 {
		return model.NewError(model.CodeInvalidInput, "providers.searchLimit", "搜索条数需在 1–50 之间")
	}
	if !validColumnWidthMode(s.UI.ColumnWidthMode) {
		return model.NewError(model.CodeInvalidInput, "ui.columnWidthMode", "列宽模式只能是 auto 或 fixed")
	}
	// 空串表示旧配置还没这一项，交给 Normalize 补默认值。
	if s.UI.EditorSide != "" && s.UI.EditorSide != "left" && s.UI.EditorSide != "right" {
		return model.NewError(model.CodeInvalidInput, "ui.editorSide", "编辑卡片只能停靠在 left 或 right")
	}
	if s.UI.ToolbarMode != "" && !validToolbarMode(s.UI.ToolbarMode) {
		return model.NewError(model.CodeInvalidInput, "ui.toolbarMode", "工具栏模式只能是 icon、iconText 或 text")
	}
	return nil
}

func validLocale(v string) bool {
	switch v {
	// 空串表示"跟随系统"，是合法值。
	case "", "zh-CN", "en-US", "ja-JP":
		return true
	}
	return false
}

func validTheme(v string) bool {
	switch v {
	case "light", "dark", "system":
		return true
	}
	return false
}

func validColumnWidthMode(v string) bool {
	return v == "auto" || v == "fixed"
}

// validToolbarMode 覆盖三种按钮密度。空串在这里为 false，
// Normalize 会把它当成"旧配置缺字段"补成默认值。
func validToolbarMode(v string) bool {
	switch v {
	case "icon", "iconText", "text":
		return true
	}
	return false
}

// legacyVisibleColumns 是加 fileName 之前的默认可见列。
// 只在配置恰好等于这一组时迁移，避免把用户主动隐藏的文件名列又加回来。
var legacyVisibleColumns = []string{"title", "artist", "album", "format", "duration", "bitrate", "status"}

func sameVisible(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func completeOrder(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(ProviderIDs))
	for _, id := range in {
		if !knownProvider(id) || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	// 新增源追加到末尾：已有顺序不被破坏，新源也能被用户看到。
	for _, id := range ProviderIDs {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out
}

// ValidColumn 是 model.ValidColumn 的包内别名，省略前缀让调用处更短。
func ValidColumn(key string) bool { return model.ValidColumn(key) }

func completeColumns(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(model.ColumnKeys))
	for _, key := range in {
		if !ValidColumn(key) || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	for _, key := range model.ColumnKeys {
		if !seen[key] {
			out = append(out, key)
		}
	}
	return out
}

func knownProvider(id string) bool {
	for _, known := range ProviderIDs {
		if known == id {
			return true
		}
	}
	return false
}
