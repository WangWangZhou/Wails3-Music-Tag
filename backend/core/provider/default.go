package provider

import (
	"time"
)

// builtin 描述一个内置源：标识、节流间隔、构造函数。
type builtin struct {
	id       string
	interval time.Duration
	new      func(*HTTP) Provider
}

// builtins 是全部内置源，顺序与设置里的默认优先级一致。
//
// interval 与各源 Info().RateInterval 必须相同，由 default_test.go 校验：
// 节流间隔决定"请求打多快"，一旦这里漏写，MusicBrainz 会被迅速封 IP，
// 而现象只是"这个源突然没有结果"。
var builtins = []builtin{
	{"musicbrainz", time.Second, func(c *HTTP) Provider { return NewMusicBrainz(c) }},
	// Cover Art Archive 与 MusicBrainz 不同域，官方 1 次/秒的限制只针对
	// ws/2 接口；封面是一张图一次请求，跟着卡 1 秒会让"换个封面"等到超时。
	{"coverart", 0, func(c *HTTP) Provider { return NewCoverArt(c) }},
	{"itunes", 0, func(c *HTTP) Provider { return NewITunes(c) }},
	{"lrclib", 0, func(c *HTTP) Provider { return NewLRCLIB(c) }},
	{"lastfm", 0, func(c *HTTP) Provider { return NewLastFM(c) }},
	{"netease", 0, func(c *HTTP) Provider { return NewNetease(c) }},
	{"qq", 0, func(c *HTTP) Provider { return NewQQMusic(c) }},
	{"kugou", 0, func(c *HTTP) Provider { return NewKugou(c) }},
	{"kuwo", 0, func(c *HTTP) Provider { return NewKuwo(c) }},
}

// DefaultRegistry 注册全部内置源并返回注册表。
//
// 每个源拿到独立的 HTTP 实例，而不是共用一个：节流间隔按源而定
// （MusicBrainz 1 次/秒，其余不限），共用一个带限流器的客户端会让
// 一次 MusicBrainz 请求把后面八个源全部堵住。连接池分开的代价很小，
// 因为九个源本来就连的是九个不同的域名。
func DefaultRegistry() *Registry {
	r := NewRegistry()
	for _, b := range builtins {
		client := NewHTTP(8*time.Second, NewLimiter(b.interval))
		r.Register(b.new(client))
	}
	return r
}

// BuiltinIDs 返回全部内置源的标识，供设置页与自检使用。
func BuiltinIDs() []string {
	out := make([]string, 0, len(builtins))
	for _, b := range builtins {
		out = append(out, b.id)
	}
	return out
}
