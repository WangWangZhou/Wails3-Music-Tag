package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// UserAgent 是所有请求共用的标识。
//
// MusicBrainz 明确要求 UA 里带应用名与联系方式，匿名 UA 会被直接拒绝；
// 其余源也普遍把"有标识的客户端"当作正常流量。
const UserAgent = "Melotag/1.0.0 (+https://github.com/WangWangZhou/Wails3-Music-Tag)"

// maxBody 是单个响应体的上限。在线源返回的 JSON 通常在几十 KB，
// 8MB 足以覆盖极端情况，又能挡住异常源把内存打满。
const maxBody = 8 << 20

// HTTP 是源适配器共用的 HTTP 客户端。
//
// 多个源共用一个 Transport 才能复用连接；但超时、限流、重试各不相同，
// 所以这些策略放在每次调用上，而不是客户端上。
type HTTP struct {
	client  *http.Client
	limiter *Limiter
	// attempts 是单次请求的最大尝试次数（含首次）。
	attempts int
}

// NewHTTP 创建一个带连接池的客户端。timeout 为单次请求的总超时。
func NewHTTP(timeout time.Duration, limiter *Limiter) *HTTP {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   8 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	return &HTTP{
		client:   &http.Client{Transport: transport, Timeout: timeout},
		limiter:  limiter,
		attempts: 2,
	}
}

// Get 取二进制内容（封面、歌词都是这个路径）。
func (h *HTTP) Get(ctx context.Context, providerID, rawURL string, headers map[string]string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < h.attempts; attempt++ {
		if h.limiter != nil {
			if err := h.limiter.Wait(ctx); err != nil {
				return nil, Fail(KindTimeout, providerID, "请求被取消", err)
			}
		}
		body, err := h.do(ctx, providerID, rawURL, headers)
		if err == nil {
			return body, nil
		}
		lastErr = err

		// 只对"可能瞬时恢复"的错误重试。限流与鉴权重试没有意义，
		// 反而会加重对方的封禁。
		var pe *Error
		if errors.As(err, &pe) {
			switch pe.Kind {
			case KindRateLimited, KindAuth, KindNotFound, KindUnsupported:
				return nil, err
			}
		}
		if ctx.Err() != nil {
			return nil, Fail(KindTimeout, providerID, "请求已取消", ctx.Err())
		}
	}
	return nil, lastErr
}

// GetJSON 取 JSON 并解码。
func (h *HTTP) GetJSON(ctx context.Context, providerID, rawURL string, headers map[string]string, out any) error {
	body, err := h.Get(ctx, providerID, rawURL, headers)
	if err != nil {
		return err
	}
	// 有些源会在 JSON 前后带空白或 BOM，UseNumber 只是为了不让大整数变成浮点。
	decoder := json.NewDecoder(strings.NewReader(strings.TrimSpace(string(body))))
	if err := decoder.Decode(out); err != nil {
		return Fail(KindBadResponse, providerID, "返回内容不是预期的 JSON", err)
	}
	return nil
}

func (h *HTTP) do(ctx context.Context, providerID, rawURL string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, Fail(KindNetwork, providerID, "请求地址不合法", err)
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "*/*")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, classify(providerID, err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, Fail(KindRateLimited, providerID, retryAfterMessage(resp), nil)
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, Fail(KindAuth, providerID, "源拒绝了请求（可能需要配置 API Key 或请求过于频繁）", nil)
	case resp.StatusCode == http.StatusNotFound:
		return nil, Fail(KindNotFound, providerID, "该条记录在源里不存在", nil)
	case resp.StatusCode >= 400:
		return nil, Fail(KindBadResponse, providerID, fmt.Sprintf("源返回 HTTP %d", resp.StatusCode), nil)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, classify(providerID, err)
	}
	return body, nil
}

func retryAfterMessage(resp *http.Response) string {
	if v := resp.Header.Get("Retry-After"); v != "" {
		if sec, err := strconv.Atoi(v); err == nil && sec > 0 {
			return fmt.Sprintf("请求过于频繁，请 %d 秒后重试", sec)
		}
	}
	return "请求过于频繁，请稍后重试"
}

func classify(providerID string, err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return Fail(KindTimeout, providerID, "请求超时", err)
	case errors.Is(err, context.Canceled):
		return Fail(KindTimeout, providerID, "请求已取消", err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return Fail(KindTimeout, providerID, "网络超时", err)
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return Fail(KindNetwork, providerID, "无法解析源地址，请检查网络", err)
	}
	return Fail(KindNetwork, providerID, "网络请求失败", err)
}

// SetAttempts 允许个别源调整重试次数（测试里也会用到）。
func (h *HTTP) SetAttempts(n int) {
	if n > 0 {
		h.attempts = n
	}
}

// SetTimeout 调整单次请求的总超时。
// 设置里的超时改了之后由 Registry 统一下发，不需要重建客户端，
// 这样连接池不会因为一次设置变更就全部作废。
func (h *HTTP) SetTimeout(d time.Duration) {
	if d <= 0 {
		return
	}
	h.client.Timeout = d
}

// AsModelError 把源错误转成可返回给前端的结构，便于日志与统一处理。
func AsModelError(err error) *model.AppError {
	if err == nil {
		return nil
	}
	return model.WrapError(CodeOf(err), "", ReasonOf(err), err)
}

// fetchImage 下载封面并识别 MIME。
//
// MIME 不能信响应头：部分 CDN 一律返回 application/octet-stream，
// 而写标签时需要准确的 image/jpeg 才能被播放器识别。
func fetchImage(ctx context.Context, h *HTTP, providerID, rawURL string) ([]byte, string, error) {
	if strings.TrimSpace(rawURL) == "" {
		return nil, "", Fail(KindNotFound, providerID, "该候选没有封面地址", nil)
	}
	data, err := h.Get(ctx, providerID, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	mime := sniffImageMIME(data)
	if mime == "" {
		return nil, "", Fail(KindBadResponse, providerID, "下载到的内容不是图片", nil)
	}
	return data, mime, nil
}

func sniffImageMIME(data []byte) string {
	switch {
	case len(data) > 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "image/jpeg"
	case len(data) > 8 && data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G':
		return "image/png"
	case len(data) > 6 && data[0] == 'G' && data[1] == 'I' && data[2] == 'F':
		return "image/gif"
	case len(data) > 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}
