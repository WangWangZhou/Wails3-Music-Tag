// Package settings 负责应用设置的读写、合并与校验。
//
// 存储格式是 JSONC（带注释与尾逗号的 JSON）：用户可以直接打开
// settings.jsonc 修改，注释在程序保存后依然保留。为此写入路径不是
// "重新序列化整个结构"，而是用 hujson 在语法树上就地改被修改的节点。
package settings

import (
	"runtime"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// CurrentVersion 用于将来的配置迁移。
const CurrentVersion = 1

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

// DomesticProviders 是在合规上需要"默认关闭"的源。
var DomesticProviders = map[string]bool{
	"netease": true,
	"qq":      true,
	"kugou":   true,
	"kuwo":    true,
}

// Defaults 返回一份完整的默认设置。
func Defaults() model.Settings {
	enabled := make(map[string]bool, len(ProviderIDs))
	for _, id := range ProviderIDs {
		// 国际源默认开启；国内源默认关闭，由用户显式打开。
		enabled[id] = !DomesticProviders[id]
	}
	// Last.fm 需要用户自己的 API Key，没有 key 时开着也只会多一次失败请求。
	enabled["lastfm"] = false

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
			LastFMAPIKey:   "",
		},
		Lyrics: model.LyricsSettings{
			DefaultEncoding: "utf-8",
			PreferSynced:    true,
			CleanOps:        []string{"reorder", "dropEmpty"},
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
			Locale:      "",
			Theme:       "system",
			CompactRows: false,
			DefaultSort: model.SortSetting{Field: "fileName", Desc: false},
			VisibleColumns: []string{
				"title", "artist", "album", "format", "duration", "bitrate", "size", "status",
			},
		},
		History: model.HistorySettings{
			LimitBytes:       limit,
			StoreCover:       true,
			StoreLyrics:      true,
			MaxSnapshotBytes: 500 << 20,
		},
	}
}

// Normalize 把缺失或越界的值收敛到合法范围。
//
// 为什么不直接信任文件内容：settings.jsonc 允许用户手改，
// 手改出错时不能因为一个 0 值的超时时间就让所有请求立刻失败。
func Normalize(s model.Settings) model.Settings {
	d := Defaults()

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
	if len(s.UI.VisibleColumns) == 0 {
		s.UI.VisibleColumns = d.UI.VisibleColumns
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

func knownProvider(id string) bool {
	for _, known := range ProviderIDs {
		if known == id {
			return true
		}
	}
	return false
}
