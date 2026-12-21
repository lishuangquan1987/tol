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
	"sort"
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

// 资源边界：防止恶意 / 异常分享串或大输入造成内存与渲染失控。
const (
	// MaxSteps 是单条流水线允许的最大步骤数。
	MaxSteps = 32
	// MaxStepArgBytes 是单步参数（如 jq 表达式）的最大字节数。
	MaxStepArgBytes = 4096
	// MaxDecompressBytes 是 gzip 解压输出的最大字节数（32 MiB），防范压缩炸弹。
	MaxDecompressBytes = 32 << 20
	// MaxLines 是行级操作（text_sort / text_unique）允许的最大行数；在拆行前按换行符
	// 计数校验，避免超大行数导致 strings.Split / map / sort 的内存放大。
	MaxLines = 100_000
	// MaxLineWorkBytes 是一次流水线中所有行级操作累计处理的输入字节上限（16 MiB），
	// 防止多个行级步骤反复复制同一份大输入放大内存与耗时。
	MaxLineWorkBytes = 16 << 20
	// MaxTotalOutputBytes 是一次流水线中所有步骤累计输出的字节上限（64 MiB），
	// 防止 gzip 解压 / Base64 编码等步骤逐步放大输出（如 32 MiB 解压后连续编码）
	// 让内存与耗时涨到 GB 级。
	MaxTotalOutputBytes = 64 << 20
	// MaxShareBytes 是分享串编码前后允许的最大字节数。
	MaxShareBytes = 512 << 10
)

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
// 超过 MaxSteps 的额外步骤不会执行（Decode / 界面均会先限制步骤数）。
// 库层兜底：需要 Arg 的操作（json_jq）若参数超过 MaxStepArgBytes，在 apply 前
// 直接返回该步 err.recipe.arg_too_long（Output 为空）并停止；非 NeedsArg 操作忽略 Arg。
// 所有步骤的累计输出受 MaxTotalOutputBytes 约束：某步输出算完但会使累计超出
// 预算时，该步 Output 清空、Err 为 err.recipe.output_budget 并停止后续步骤。
func Run(input string, steps []Step) []Result {
	if len(steps) > MaxSteps {
		steps = steps[:MaxSteps]
	}
	results := make([]Result, 0, len(steps))
	cur := input
	budget := &lineBudget{}
	totalOutput := 0
	for _, st := range steps {
		// 不依赖调用方先跑 Validate：直接调用 Run 时也在 apply 前拦截超长 jq 参数。
		if NeedsArg(st.Op) && len(st.Arg) > MaxStepArgBytes {
			results = append(results, Result{
				Op:     st.Op,
				Arg:    st.Arg,
				Output: "",
				Err:    i18n.E("err.recipe.arg_too_long", MaxStepArgBytes),
			})
			return results
		}
		next, err := applyBudget(cur, st, budget)
		if err == nil && int64(totalOutput)+int64(len(next)) > MaxTotalOutputBytes {
			// 本步输出已成功计算但超出累计预算：不保留该输出，明确报错并停止。
			results = append(results, Result{
				Op:     st.Op,
				Arg:    st.Arg,
				Output: "",
				Err:    i18n.E("err.recipe.output_budget", MaxTotalOutputBytes>>20),
			})
			return results
		}
		results = append(results, Result{Op: st.Op, Arg: st.Arg, Output: next, Err: err})
		if err != nil {
			return results
		}
		totalOutput += len(next)
		cur = next
	}
	return results
}

// apply 保留原有签名（单步、独立行预算），供包内测试直接调用。
func apply(input string, st Step) (string, error) {
	return applyBudget(input, st, &lineBudget{})
}

func applyBudget(input string, st Step, budget *lineBudget) (string, error) {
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
		return transformLinesBudget(input, budget, sortLines)
	case "text_unique":
		return transformLinesBudget(input, budget, uniqueLines)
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
	out, err := io.ReadAll(io.LimitReader(zr, MaxDecompressBytes+1))
	if err != nil {
		return "", i18n.E("err.recipe.gzip", err)
	}
	if len(out) > MaxDecompressBytes {
		return "", i18n.E("err.recipe.too_large", MaxDecompressBytes>>20)
	}
	return string(out), nil
}

// lineBudget 记录一次 Run 中行级操作累计处理的字节数。
type lineBudget struct {
	used int64
}

func countLines(input string) int {
	if input == "" {
		return 0
	}
	n := strings.Count(input, "\n")
	if !strings.HasSuffix(input, "\n") {
		n++
	}
	return n
}

// charge 在拆行之前校验行数上限与累计工作量上限。
func (b *lineBudget) charge(input string) error {
	if n := countLines(input); n > MaxLines {
		return i18n.E("err.recipe.too_many_lines", n, MaxLines)
	}
	if b != nil {
		if int64(len(input)) > MaxLineWorkBytes-b.used {
			return i18n.E("err.recipe.line_work", MaxLineWorkBytes>>20)
		}
		b.used += int64(len(input))
	}
	return nil
}

func transformLinesBudget(input string, budget *lineBudget, fn func([]string) []string) (string, error) {
	if input == "" {
		return "", nil
	}
	if err := budget.charge(input); err != nil {
		return "", err
	}
	trailing := strings.HasSuffix(input, "\n")
	body := strings.TrimSuffix(input, "\n")
	lines := strings.Split(body, "\n")
	out := strings.Join(fn(lines), "\n")
	if trailing && out != "" {
		out += "\n"
	}
	return out, nil
}

// transformLines 保留旧签名（不带跨步骤预算）；新代码走 transformLinesBudget。
func transformLines(input string, fn func([]string) []string) string {
	out, _ := transformLinesBudget(input, nil, fn)
	return out
}

func sortLines(lines []string) []string {
	out := append([]string(nil), lines...)
	sort.Strings(out)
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

// Validate 校验步骤列表是否满足操作 ID、步骤数与参数长度限制。
// Arg 长度上限只对确实使用 Arg 的操作（目前是 json_jq / NeedsArg）生效；
// 其它操作即使带有隐藏的超长 Arg 也被忽略，不因未使用字段拒绝。
func Validate(steps []Step) error {
	if len(steps) == 0 {
		return i18n.E("err.recipe.share")
	}
	if len(steps) > MaxSteps {
		return i18n.E("err.recipe.too_many_steps", MaxSteps)
	}
	for _, st := range steps {
		if !IsOp(st.Op) {
			return i18n.E("err.recipe.op", st.Op)
		}
		if NeedsArg(st.Op) && len(st.Arg) > MaxStepArgBytes {
			return i18n.E("err.recipe.arg_too_long", MaxStepArgBytes)
		}
	}
	return nil
}

// Decode 解析分享串，校验步骤数、参数长度与每个操作 ID。
func Decode(s string) ([]Step, error) {
	t := strings.TrimSpace(s)
	t = strings.TrimPrefix(t, sharePrefix)
	if t == "" {
		return nil, i18n.E("err.recipe.share")
	}
	if len(t) > MaxShareBytes {
		return nil, i18n.E("err.recipe.share_too_large", MaxShareBytes>>10)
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
	if decErr != nil || len(raw) > MaxShareBytes {
		if len(raw) > MaxShareBytes {
			return nil, i18n.E("err.recipe.share_too_large", MaxShareBytes>>10)
		}
		return nil, i18n.E("err.recipe.share")
	}
	var steps []Step
	if err := json.Unmarshal(raw, &steps); err != nil || len(steps) == 0 {
		return nil, i18n.E("err.recipe.share")
	}
	if err := Validate(steps); err != nil {
		return nil, err
	}
	return steps, nil
}
