package match

import (
	"encoding/base64"
	"strings"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/cover"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/tag"
)

// 这一组小工具只服务于 engine.go。
//
// 单独放一个文件不是因为它"小"，而是为了让 engine.go 只表达策略：
// 编码、时间标签识别这类细节一旦混进策略函数，读代码的人就得在
// "业务判断"和"格式转换"之间来回切换。

// encodeBase64 把字节编码成前端可直接放进 <img src> 的字符串。
func encodeBase64(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

// decodeBase64 解析前端回来的 Base64。
//
// 前缀兼容是必要的：浏览器一侧常把 data URL 整串传回来
// （"data:image/jpeg;base64,xxx"），后端只接受裸 Base64 的话，
// 用户看到的是"封面换不了"这种无从下手的现象。
func decodeBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ","); i >= 0 && strings.Contains(s[:i], "base64") {
		s = s[i+1:]
	}
	s = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		}
		return r
	}, s)
	return base64.StdEncoding.DecodeString(s)
}

// looksTimed 判断歌词是否带 LRC 时间标签。
// 直接复用 tag 包的实现，避免出现两套判定标准。
func looksTimed(text string) bool { return tag.LooksTimed(text) }

// currentLyrics 取曲目当前的歌词文本（含暂存值）。
//
// "仅填补空字段"策略需要用它判断"已有歌词"：只看磁盘会漏掉
// 用户本轮刚暂存的内容，导致两首曲目互相覆盖。
func currentLyrics(store *library.Store, trackID string) string {
	l, err := store.Lyrics(trackID)
	if err != nil || l == nil {
		return ""
	}
	return l.Text
}

// defaultCoverOptions 是未从设置注入时的兜底参数，与 cover.Options 的默认值一致。
func defaultCoverOptions() cover.Options {
	return cover.Options{
		MaxBytes:  1 << 20,
		MaxWidth:  1200,
		MaxHeight: 1200,
	}
}

// durationOf 把秒换算成 time.Duration。
//
// 不直接乘 time.Second：浮点数 240.0 在二进制里未必精确，乘出来会得到
// 239.999999999 这类值，源侧按毫秒一比就"差 1ms"，评分被无故扣分。
// 先四舍五入到毫秒再乘，误差就锁死在半毫秒以内。
func durationOf(sec float64) time.Duration {
	if sec <= 0 {
		return 0
	}
	return time.Duration(sec*1000+0.5) * time.Millisecond
}
