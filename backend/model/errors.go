package model

import "fmt"

// 错误码清单。前端按 Code 决策，不解析 Reason 的文案。
const (
	CodeNotFound          = "E_NOT_FOUND"
	CodePermission        = "E_PERMISSION"
	CodeLocked            = "E_LOCKED"
	CodeReadOnly          = "E_READONLY"
	CodeUnsupportedFormat = "E_UNSUPPORTED_FORMAT"
	CodeUnsupported       = "E_UNSUPPORTED"
	CodeCorrupted         = "E_CORRUPTED"
	CodeEncoding          = "E_ENCODING"
	CodeNetwork           = "E_NETWORK"
	CodeRateLimited       = "E_RATE_LIMITED"
	CodeProviderChanged   = "E_PROVIDER_CHANGED"
	CodeConflict          = "E_CONFLICT"
	CodeInvalidInput      = "E_INVALID_INPUT"
	CodeCancelled         = "E_CANCELLED"
	CodeInternal          = "E_INTERNAL"
)

// AppError 是暴露给前端的统一错误结构。
// Object 指出出错对象（文件路径或曲目 ID），Hint 给出可执行建议，Detail 仅用于日志。
type AppError struct {
	Code   string `json:"code"`
	Object string `json:"object,omitempty"`
	Reason string `json:"reason"`
	Hint   string `json:"hint,omitempty"`
	Detail string `json:"detail,omitempty"`
}

func (e *AppError) Error() string {
	if e.Object != "" {
		return fmt.Sprintf("%s: %s (%s)", e.Code, e.Reason, e.Object)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Reason)
}

// NewError 构造一个不带底层错误细节的 AppError。
func NewError(code, object, reason string) *AppError {
	return &AppError{Code: code, Object: object, Reason: reason}
}

// WrapError 在 AppError 中保留底层错误，便于写入日志。
func WrapError(code, object, reason string, err error) *AppError {
	e := &AppError{Code: code, Object: object, Reason: reason}
	if err != nil {
		e.Detail = err.Error()
	}
	return e
}

// WithHint 追加面向用户的操作建议。
func (e *AppError) WithHint(hint string) *AppError {
	e.Hint = hint
	return e
}
