// Package i18n 是 TOL 的多语言文案层：所有用户可见文案集中在这里，
// UI 与工具层只引用 key，由调用方按当前语言渲染。纯 Go，不依赖任何 UI 包。
package i18n

import (
	"errors"
	"fmt"
	"strings"
)

// Lang 是应用支持的语言标记（BCP 47）。
type Lang string

const (
	// ZhHans 简体中文（源语言、默认回退）。
	ZhHans Lang = "zh-Hans"
	// En English。
	En Lang = "en"
)

// Langs 返回全部支持的语言，第一个为默认语言。
func Langs() []Lang { return []Lang{ZhHans, En} }

// Parse 把 BCP 47 标记映射到支持的语言；不支持的语言回退简体中文。
func Parse(tag string) Lang {
	t := strings.ToLower(strings.TrimSpace(tag))
	switch {
	case strings.HasPrefix(t, "en"):
		return En
	case strings.HasPrefix(t, "zh"):
		return ZhHans
	}
	return ZhHans
}

// Autonym 返回语言自身的名称（语言名称始终用该语言书写）。
func Autonym(l Lang) string {
	switch l {
	case En:
		return "English"
	default:
		return "简体中文"
	}
}

var catalogs = map[Lang]map[string]string{
	ZhHans: zhHans,
	En:     english,
}

// T 按语言渲染文案。key 缺失时依次回退默认语言、返回 key 本身；
// 带参数时按 fmt.Sprintf 风格的占位符格式化。
func T(l Lang, key string, args ...any) string {
	text, ok := catalogs[l][key]
	if !ok {
		if text, ok = catalogs[ZhHans][key]; !ok {
			text = key
		}
	}
	if len(args) > 0 {
		return fmt.Sprintf(text, args...)
	}
	return text
}

// HasKey 报告某个语言是否有该 key 的译文。
func HasKey(l Lang, key string) bool {
	_, ok := catalogs[l][key]
	return ok
}

// Keys 返回源语言（简体中文）的全部 key，测试与工具用。
func Keys() []string {
	keys := make([]string, 0, len(zhHans))
	for k := range zhHans {
		keys = append(keys, k)
	}
	return keys
}

// Error 是带文案 key 的结构化错误：工具包返回它，UI 按当前语言渲染。
type Error struct {
	Key  string
	Args []any
}

// E 构造一个带文案 key 的错误。
func E(key string, args ...any) error { return &Error{Key: key, Args: args} }

// Error 默认用简体中文渲染（测试、CLI 与日志的稳定输出）。
func (e *Error) Error() string { return T(ZhHans, e.Key, e.Args...) }

// Localize 按指定语言渲染错误文案。
func (e *Error) Localize(l Lang) string { return T(l, e.Key, e.Args...) }

// FormatError 把错误渲染为指定语言的文本：带 key 的结构化错误按当前语言翻译，
// 其它错误（标准库细节等）原样返回。
func FormatError(l Lang, err error) string {
	if err == nil {
		return ""
	}
	var ie *Error
	if errors.As(err, &ie) {
		return ie.Localize(l)
	}
	var le interface{ Localize(Lang) string }
	if errors.As(err, &le) {
		return le.Localize(l)
	}
	return err.Error()
}
