// Package provider 定义在线数据源的统一适配层。
//
// 设计约束（对应需求 FR-06 与 NFR-M-2）：
//   - 新增一个源只需实现 Provider 接口并注册，匹配流程不用改；
//   - 每个源独立超时、独立并发上限、独立限流，单源失效不影响整体；
//   - 失败必须分类（超时/限流/鉴权/格式异常），降级链才知道该换源还是该退避。
package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// Info 是源的静态描述。
type Info struct {
	ID           string
	Name         string
	Capabilities []string
	// NeedsKey 为真的源需要用户自己的 API Key。
	NeedsKey bool
	// Note 展示在设置页，说明合规边界或使用限制。
	Note string
	// RateInterval 是同一源两次请求的最小间隔。
	// MusicBrainz 要求 1 req/s，不遵守会被封 UA。
	RateInterval time.Duration
}

// Has 判断源是否具备某项能力。
func (i Info) Has(capability string) bool {
	for _, c := range i.Capabilities {
		if c == capability {
			return true
		}
	}
	return false
}

// Query 是传给源的最小查询条件。
// 这里只有文本与数字，没有路径也没有文件内容——隐私底线由类型保证。
type Query struct {
	Title       string
	Artist      string
	Album       string
	Duration    time.Duration
	TrackNumber int
}

// Candidate 是源返回的一条候选。
//
// CoverURL 等"二次请求线索"只在本包内流转，不进 model：
// 前端拿到 URL 也没有用，反而会把第三方地址固化进界面逻辑。
type Candidate struct {
	ProviderID  string
	ReleaseID   string
	Title       string
	Artist      string
	Album       string
	Year        int
	TrackNumber int
	Duration    time.Duration
	HasCover    bool
	HasLyrics   bool
	// CoverURL 是取封面的地址（部分源搜索阶段就给了）。
	CoverURL string
	// Extra 存放源特有参数，供 Detail 阶段使用（如酷狗的 hash、QQ 的 mid）。
	Extra map[string]string
}

// Detail 是候选的完整内容。
type Detail struct {
	Tags      model.TagFields
	Cover     []byte
	CoverMIME string
	Lyrics    string
}

// Provider 是在线源适配器。
type Provider interface {
	Info() Info
	Search(ctx context.Context, q Query, limit int) ([]Candidate, error)
	Detail(ctx context.Context, c Candidate) (*Detail, error)
}

// Kind 是错误分类。降级链据此决定"换下一个源"还是"整批退避"。
type Kind string

const (
	KindNetwork     Kind = "network"
	KindTimeout     Kind = "timeout"
	KindRateLimited Kind = "rate_limited"
	KindNotFound    Kind = "not_found"
	KindAuth        Kind = "auth"
	KindBadResponse Kind = "bad_response"
	KindUnsupported Kind = "unsupported"
)

// Error 是带分类的源错误。
type Error struct {
	Kind     Kind
	Provider string
	Message  string
	Err      error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Provider, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Provider, e.Message)
}

func (e *Error) Unwrap() error { return e.Err }

// Fail 构造一个分类错误。
func Fail(kind Kind, providerID, message string, err error) *Error {
	return &Error{Kind: kind, Provider: providerID, Message: message, Err: err}
}

// CodeOf 把源错误翻译成前端错误码。
func CodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		switch e.Kind {
		case KindTimeout, KindNetwork:
			return model.CodeNetwork
		case KindRateLimited:
			return model.CodeRateLimited
		case KindNotFound:
			return model.CodeNotFound
		case KindAuth:
			return model.CodePermission
		case KindUnsupported:
			return model.CodeUnsupported
		}
	}
	return model.CodeNetwork
}

// ReasonOf 取一段可直接展示给用户的原因。
func ReasonOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Message
	}
	return err.Error()
}

// joinParts 用分隔符拼接非空片段。
// 多个歌手在不同源里的写法差异很大（"A / B"、"A、B"、"A & B"），
// 统一成 "A / B" 后，评分时的字符串比较才有意义。
func joinParts(parts []string, sep string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, sep)
}
