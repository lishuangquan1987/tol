// Package recipe 实现流水线：把多个编解码 / 文本 / JSON 操作按顺序串起来，
// 上一步输出作为下一步输入，任一步失败即停并保留已完成的中间结果。
package recipe

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/escape"
	"github.com/lishuangquan1987/tol/internal/tools/jsonx"
)

// Step 是流水线中的一步：Op 为操作 ID，Arg 为可选参数（如 jq 表达式）。
type Step struct {
	Op  string `json:"op"`
	Arg string `json:"arg,omitempty"`
}

// Result 是一步的执行结果；Err 非空表示该步失败、后续步骤未执行。
type Result struct {
	Op     string
	Arg    string
	Output string
	Err    error
}

// Ops 是支持的操作 ID 列表（顺序即界面下拉选项顺序）。
var Ops = []string{
	"json_format",
	"json_minify",
	"json_jq",
	"base64_decode",
	"base64_encode",
	"gzip_decompress",
	"gzip_compress",
	"url_decode",
	"url_encode",
	"html_unescape",
	"html_escape",
	"hex_decode",
	"hex_encode",
	"text_trim",
	"text_lower",
	"text_upper",
	"text_sort",
	"text_unique",
}

// IsBinary 报告输出是否像二进制数据（无效 UTF-8 或含控制字符），供界面换一种展示。
func IsBinary(s string) bool {
	if !utf8.ValidString(s) {
		return true
	}
	for _, r := range s {
		if r != '\n' && r != '\r' && r != '\t' && r < 0x20 {
			return true
		}
	}
	return false
}

// NeedsArg 报告该操作是否需要填写参数。
func NeedsArg(op string) bool { return op == "json_jq" }

// LabelKey 返回该操作名称的 i18n key。
func LabelKey(op string) string {
	return "recipe.op." + op
}

// IsOp 报告 op 是否为支持的操作。
func IsOp(op string) bool {
	for _, o := range Ops {
		if o == op {
			return true
		}
	}
	return false
}

// SampleInput 返回示例输入：一段 JSON 数组经过 gzip 压缩后的 Base64 文本。
func SampleInput() string {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write([]byte("[\n  {\"id\": 1, \"name\": \"tol\", \"tags\": [\"json\", \"yaml\"]},\n  {\"id\": 2, \"name\": \"recipe\", \"tags\": [\"base64\", \"gzip\"]}\n]\n"))
	_ = zw.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// Run 依次执行步骤。遇到失败时停止，返回已执行（含失败步）的结果。
func Run(input string, steps []Step) []Result {
	results := make([]Result, 0, len(steps))
	cur := input
	for _, st := range steps {
		next, err := apply(cur, st)
		results = append(results, Result{Op: st.Op, Arg: st.Arg, Output: next, Err: err})
		if err != nil {
			return results
		}
		cur = next
	}
	return results
}

func apply(input string, st Step) (string, error) {
	switch st.Op {
	case "json_format":
		return jsonx.Format(input, jsonx.Options{Indent: "  "})
	case "json_minify":
		return jsonx.Minify(input)
	case "json_jq":
		q := strings.TrimSpace(st.Arg)
		if q == "" {
			q = "."
		}
		return jsonx.Query(input, q)
	case "base64_decode":
		return escape.Base64Decode(input)
	case "base64_encode":
		return escape.Base64Encode(input, false), nil
	case "gzip_decompress":
		return gunzip(input)
	case "gzip_compress":
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		if _, err := zw.Write([]byte(input)); err != nil {
			return "", i18n.E("err.recipe.gzip", err)
		}
		if err := zw.Close(); err != nil {
			return "", i18n.E("err.recipe.gzip", err)
		}
		return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
	case "url_decode":
		return escape.URLDecode(input)
	case "url_encode":
		return escape.URLEncode(input), nil
	case "html_unescape":
		return escape.HTMLUnescape(input), nil
	case "html_escape":
		return escape.HTMLEscape(input), nil
	case "hex_decode":
		clean := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
				return -1
			}
			return r
		}, input)
		if strings.HasPrefix(clean, "0x") || strings.HasPrefix(clean, "0X") {
			clean = clean[2:]
		}
		b, err := hex.DecodeString(clean)
		if err != nil {
			return "", i18n.E("err.recipe.hex", err)
		}
		return string(b), nil
	case "hex_encode":
		return hex.EncodeToString([]byte(input)), nil
	case "text_trim":
		return strings.TrimSpace(input), nil
	case "text_lower":
		return strings.ToLower(input), nil
	case "text_upper":
		return strings.ToUpper(input), nil
	case "text_sort":
		return transformLines(input, sortLines), nil
	case "text_unique":
		return transformLines(input, uniqueLines), nil
	default:
		return "", i18n.E("err.recipe.op", st.Op)
	}
}

func gunzip(input string) (string, error) {
	data := []byte(input)
	if len(data) < 2 || data[0] != 0x1f || data[1] != 0x8b {
		// 兼容直接粘贴 Base64 文本：先解 Base64 再试。
		if decoded, err := escape.Base64Decode(input); err == nil {
			data = []byte(decoded)
		}
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return "", i18n.E("err.recipe.gzip", err)
	}
	defer func() { _ = zr.Close() }()
	out, err := io.ReadAll(zr)
	if err != nil {
		return "", i18n.E("err.recipe.gzip", err)
	}
	return string(out), nil
}

func transformLines(input string, fn func([]string) []string) string {
	trailing := strings.HasSuffix(input, "\n")
	body := strings.TrimSuffix(input, "\n")
	lines := strings.Split(body, "\n")
	out := strings.Join(fn(lines), "\n")
	if trailing && out != "" {
		out += "\n"
	}
	return out
}

func sortLines(lines []string) []string {
	out := append([]string(nil), lines...)
	// 插入排序保证稳定且不依赖额外包；文本 diff 的行数通常不大。
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func uniqueLines(lines []string) []string {
	seen := make(map[string]bool, len(lines))
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if seen[l] {
			continue
		}
		seen[l] = true
		out = append(out, l)
	}
	return out
}

const sharePrefix = "tol-recipe:v1:"

// Encode 把步骤列表编码为可分享的字符串（不泄露也不依赖任何服务端状态）。
func Encode(steps []Step) string {
	b, err := json.Marshal(steps)
	if err != nil {
		return ""
	}
	return sharePrefix + base64.RawURLEncoding.EncodeToString(b)
}

// Decode 解析分享串，校验每个操作 ID。
func Decode(s string) ([]Step, error) {
	t := strings.TrimSpace(s)
	t = strings.TrimPrefix(t, sharePrefix)
	if t == "" {
		return nil, i18n.E("err.recipe.share")
	}
	var raw []byte
	var decErr error = i18n.E("err.recipe.share")
	for _, enc := range []*base64.Encoding{
		base64.RawURLEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.StdEncoding,
	} {
		if b, e := enc.DecodeString(t); e == nil {
			raw, decErr = b, nil
			break
		}
	}
	if decErr != nil {
		return nil, i18n.E("err.recipe.share")
	}
	var steps []Step
	if err := json.Unmarshal(raw, &steps); err != nil || len(steps) == 0 {
		return nil, i18n.E("err.recipe.share")
	}
	for _, st := range steps {
		if !IsOp(st.Op) {
			return nil, i18n.E("err.recipe.op", st.Op)
		}
	}
	return steps, nil
}
