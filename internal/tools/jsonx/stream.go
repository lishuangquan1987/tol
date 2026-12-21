package jsonx

import (
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// streamValue 从 dec 读一个完整 JSON 值并写入 b。使用 Token 逐个消费，
// 不把文档构建成对象树，适合几十 MB 的大 JSON 格式化 / 压缩。
// writeJSONString 按 JSON 规则写出字符串字面量（不使用 Go 的 strconv.Quote，
// 因为后者会输出 \a、\v、\xNN 等 JSON 不接受的转义）。
func writeJSONString(b *strings.Builder, s string, esc bool) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				const hex = "0123456789abcdef"
				b.WriteString(`\u00`)
				b.WriteByte(hex[byte(r)>>4])
				b.WriteByte(hex[byte(r)&0xf])
			} else if esc && r >= 0x80 {
				writeUnicodeEscape(b, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

func streamValue(dec *json.Decoder, b *strings.Builder, indent string, depth int, first *bool, esc bool) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch v := tok.(type) {
	case json.Delim:
		if v != '{' && v != '[' {
			return i18n.E("err.json.syntax", "unexpected closing delimiter")
		}
		closeCh := byte('}')
		if v == '[' {
			closeCh = ']'
		}
		b.WriteByte(byte(v))
		count := 0
		for dec.More() {
			if count > 0 {
				b.WriteByte(',')
			}
			if indent != "" {
				b.WriteByte('\n')
				b.WriteString(strings.Repeat(indent, depth+1))
			}
			if v == '{' {
				kt, err := dec.Token()
				if err != nil {
					return err
				}
				key, ok := kt.(string)
				if !ok {
					return i18n.E("err.json.syntax", "object key must be a string")
				}
				writeJSONString(b, key, esc)
				if indent != "" {
					b.WriteString(": ")
				} else {
					b.WriteByte(':')
				}
			}
			innerFirst := true
			if err := streamValue(dec, b, indent, depth+1, &innerFirst, esc); err != nil {
				return err
			}
			count++
		}
		endTok, err := dec.Token()
		if err != nil {
			return err
		}
		if d, ok := endTok.(json.Delim); !ok || byte(d) != closeCh {
			return i18n.E("err.json.syntax", "mismatched closing delimiter")
		}
		if indent != "" && count > 0 {
			b.WriteByte('\n')
			b.WriteString(strings.Repeat(indent, depth))
		}
		b.WriteByte(closeCh)
	case string:
		writeJSONString(b, v, esc)
	case json.Number:
		b.WriteString(v.String())
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case nil:
		b.WriteString("null")
	default:
		return i18n.E("err.json.syntax", "unexpected token")
	}
	return nil
}

func streamJSON(src string, opt Options) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", &SyntaxError{Key: "err.json.empty"}
	}
	dec := json.NewDecoder(strings.NewReader(src))
	dec.UseNumber()
	var b strings.Builder
	if opt.Indent == "" {
		b.Grow(len(src))
	} else {
		b.Grow(len(src) * 2)
	}
	first := true
	if err := streamValue(dec, &b, opt.Indent, 0, &first, opt.EscapeNonASCII); err != nil {
		return "", streamErr(src, dec, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			line, col := Position(src, dec.InputOffset())
			return "", &SyntaxError{Line: line, Col: col, Key: "err.json.trailing"}
		}
		return "", streamErr(src, dec, err)
	}
	return b.String(), nil
}

func streamErr(src string, dec *json.Decoder, err error) error {
	if se, ok := err.(*json.SyntaxError); ok {
		if strings.Contains(se.Error(), "unexpected end of JSON input") || strings.Contains(se.Error(), "unexpected EOF") {
			line, col := Position(src, int64(len(src)))
			return &SyntaxError{Line: line, Col: col, Key: "err.json.unexpected_eof"}
		}
		line, col := Position(src, se.Offset-1)
		return &SyntaxError{Line: line, Col: col, Detail: se.Error()}
	}
	if ie, ok := err.(*i18n.Error); ok {
		line, col := Position(src, dec.InputOffset())
		return &SyntaxError{Line: line, Col: col, Key: ie.Key, Args: ie.Args}
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		line, col := Position(src, int64(len(src)))
		return &SyntaxError{Line: line, Col: col, Key: "err.json.unexpected_eof"}
	}
	return err
}

// FormatStream 以流式 token 方式格式化 JSON：不构建整棵树，保留键顺序（不支持
// 键排序），适合大输入。Indent 为空时压缩。
func FormatStream(src string, opt Options) (string, error) {
	return streamJSON(src, opt)
}

// MinifyStream 以流式 token 方式压缩 JSON。
func MinifyStream(src string) (string, error) {
	return streamJSON(src, Options{})
}

// ValidateStream 以流式 token 方式校验严格 JSON（不支持 JSONC）。
func ValidateStream(src string) error {
	if strings.TrimSpace(src) == "" {
		return &SyntaxError{Key: "err.json.empty"}
	}
	dec := json.NewDecoder(strings.NewReader(src))
	dec.UseNumber()
	var b strings.Builder
	first := true
	if err := streamValue(dec, &b, "", 0, &first, false); err != nil {
		return streamErr(src, dec, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			line, col := Position(src, dec.InputOffset())
			return &SyntaxError{Line: line, Col: col, Key: "err.json.trailing"}
		}
		return streamErr(src, dec, err)
	}
	return nil
}

// FormatNDJSON 逐行处理 NDJSON（每行一个 JSON 值）：空行跳过，每行按 opt 格式化，
// 结果以换行分隔。遇到坏行时返回带行号位置的错误。
func FormatNDJSON(src string, opt Options) (string, error) {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var out strings.Builder
	firstOut := true
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		formatted, err := streamJSON(trimmed, opt)
		if err != nil {
			if se, ok := err.(*SyntaxError); ok {
				// streamJSON 只看到 trim 后的单行；补回该行前导空白对应的列偏移，
				// 让 ^ 指向原始 NDJSON 行中真正出错的位置。
				if idx := strings.Index(line, trimmed); idx > 0 && se.Line == 1 {
					se.Col += len([]rune(line[:idx]))
				}
				se.Line += i
				return "", se
			}
			return "", &SyntaxError{Line: i + 1, Col: 1, Detail: err.Error()}
		}
		if !firstOut {
			out.WriteByte('\n')
		}
		firstOut = false
		out.WriteString(formatted)
	}
	if firstOut {
		return "", &SyntaxError{Key: "err.json.empty"}
	}
	return out.String(), nil
}
