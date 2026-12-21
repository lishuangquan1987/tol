package convertx

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/escape"
)

func parseQueryTreeForTest(t *testing.T, q string) *queryNode {
	t.Helper()
	_, pairs := escape.ParseQueryParams(q)
	root := &queryNode{}
	for _, p := range pairs {
		if p.Key == "" {
			continue
		}
		if err := root.set(splitQueryKeyTokens(p.Key), p.Value, ""); err != nil {
			t.Fatalf("build tree for %q: %v", q, err)
		}
	}
	return root
}

func TestQueryToJSONOutputEstimateMatchesMarshalIndent(t *testing.T) {
	cases := []string{
		"a[0]=x&a[1]=y",
		"a[2]=x", // 稀疏 nil 槽位
		"a=1&a=2&a=3",
		"user[name]=dev&user[role]=admin",
		"a[0][b]=x&a[0][c]=y&m[n][0]=z",
		"a[0][1]=x&a[0][3]=y",
		"x[0][100000]=y",
		"a[100000]=x",
	}
	// 含引号 / 反斜杠 / HTML 字符 / 控制字符 / 中文 / emoji 的 key 与 value。
	cases = append(cases, escape.BuildQuery("", []escape.QueryPair{
		{Key: `k"<>&` + "\n" + `\😀中文`, Value: `v"<>&` + "\t\n" + `\😀`},
		{Key: "arr[0]", Value: "x"},
	}))
	// \b / \f（2 字节短转义）、其余控制字符（6 字节）、U+2028/U+2029 与非法 UTF-8。
	cases = append(cases, escape.BuildQuery("", []escape.QueryPair{
		{Key: "ctrl", Value: "a\b\f\n\r\t\x01\x1f\u2028\u2029z"},
	}))
	cases = append(cases, "a=%FF", "a=%C3(", "a=%C3%28", "a=%08%08%0C%0D", "a=%ED%A0%80")
	for _, q := range cases {
		out, err := QueryToJSON(q)
		if err != nil {
			t.Errorf("QueryToJSON(%q): %v", q, err)
			continue
		}
		root := parseQueryTreeForTest(t, q)
		est, ok := root.queryOutputEstimate(1 << 30)
		if !ok {
			t.Errorf("estimate should fit huge limit for %q", q)
			continue
		}
		if est != int64(len(out)) {
			t.Errorf("output estimate mismatch for %q: estimate=%d actual=%d\n%s", q, est, len(out), out)
		}
	}
}

func TestJSONPrettyStringBytesMatchesEncodingJSON(t *testing.T) {
	cases := []string{
		"",
		"plain",
		"a\b\f\n\r\t",
		"\x01\x02\x1f\x7f",
		`"\<>&`,
		"\u2028\u2029",
		"中文😀",
		string([]byte{0xff}),
		string([]byte{0xc3, 0x28}),
		string([]byte{0xed, 0xa0, 0x80}),
		"pre\xff" + "\b\f" + string([]byte{0xc3}) + "post<&>😀",
	}
	for _, s := range cases {
		encoded, err := json.Marshal(s)
		if err != nil {
			t.Fatalf("json.Marshal(%q): %v", s, err)
		}
		if got, want := jsonPrettyStringBytes(s), int64(len(encoded)); got != want {
			t.Errorf("jsonPrettyStringBytes(%q) = %d, actual json.Marshal = %d (%q)", s, got, want, encoded)
		}
	}
	// 1.5M 个 \b：旧实现按 6 字节/个高估为 9MB 而误拒；实际每个 2 字节。
	const n = 1_500_000
	if got, want := jsonPrettyStringBytes(strings.Repeat("\b", n)), int64(2*n+2); got != want {
		t.Fatalf("1.5M backspaces estimate = %d, want %d", got, want)
	}
	// 非法 UTF-8 每个字节替换为 U+FFFD（3 字节），不是 6 字节。
	if got, want := jsonPrettyStringBytes(string([]byte{0xff, 0xfe, 0xc3, 0x28})), int64(2+3+3+3+1); got != want {
		t.Fatalf("invalid UTF-8 estimate = %d, want %d", got, want)
	}
}

func TestQueryToJSONLargeBackspaceValueNotFalseRejected(t *testing.T) {
	// 4.5MB 输入（1.5M 个 %08）→ 解码为 1.5M 个 \b → JSON 输出 3,000,013B < 8MiB，
	// 必须成功（旧估算按 6 字节/个会算出 >9MB 并误报 query_too_large）。
	q := "a=" + strings.Repeat("%08", 1_500_000)
	start := time.Now()
	out, err := QueryToJSON(q)
	if err != nil {
		t.Fatalf("1.5M backspaces (%d-byte query) should fit output budget: %v", len(q), err)
	}
	if len(out) != 3_000_013 {
		t.Fatalf("1.5M backspaces output = %d bytes, want 3,000,013", len(out))
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("1.5M backspaces query too slow: %v", elapsed)
	}
}

func assertQueryTooLarge(t *testing.T, q string) {
	t.Helper()
	var out string
	var err error
	start := time.Now()
	allocated := queryAllocDelta(func() {
		out, err = QueryToJSON(q)
	})
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("QueryToJSON should reject oversized query, got %d bytes output", len(out))
	}
	if out != "" {
		t.Fatalf("oversized query should return empty output, got %d bytes", len(out))
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.convert.query_too_large" {
		t.Fatalf("want localized err.convert.query_too_large, got %T %v", err, err)
	}
	// 并行全量测试（多个包同时编译/运行）下调度会让极短的拒绝路径也偶发 >200ms；
	// 用 2s 上限防止机器负载造成的假阴性，真正的护栏是输出为空、错误类型与分配 <4MiB。
	if elapsed > 2*time.Second {
		t.Fatalf("oversized query rejection too slow: %v", elapsed)
	}
	if allocated > 4<<20 {
		t.Fatalf("oversized query allocated %d bytes; rejection must happen before value()/MarshalIndent", allocated)
	}
	zh := err.Error()
	en := i18n.FormatError(i18n.En, err)
	for _, text := range []string{zh, en} {
		if strings.Contains(text, "%!") || strings.Contains(text, "%v") {
			t.Fatalf("placeholder misuse in query_too_large error: %q", text)
		}
	}
	if !strings.Contains(zh, "64") || !strings.Contains(zh, "8.0") || !strings.Contains(zh, "MB") || !strings.Contains(zh, "过大") {
		t.Fatalf("zh query_too_large error malformed: %q", zh)
	}
	if !strings.Contains(en, "64") || !strings.Contains(en, "8.0") || !strings.Contains(en, "MB") || !strings.Contains(en, "too large") {
		t.Fatalf("en query_too_large error malformed: %q", en)
	}
}

func TestQueryToJSONDeepSparseProbesRejectedBeforeAllocation(t *testing.T) {
	// 100 层：a + 100×[0] + [99999]=x（约 310B）；旧实现输出 21MB / 分配 164.7MiB。
	deep100 := "a" + strings.Repeat("[0]", 100) + "[99999]=x"
	// 500 层（约 1510B）；旧实现输出 101.5MB / 分配 783.3MiB。
	deep500 := "a" + strings.Repeat("[0]", 500) + "[99999]=x"
	assertQueryTooLarge(t, deep100)
	assertQueryTooLarge(t, deep500)

	// 深度边界：64 个方括号段（不含 base 键）允许且结果小；65 段被深度上限拒绝。
	q64 := "a" + strings.Repeat("[0]", 64) + "=x"
	out, err := QueryToJSON(q64)
	if err != nil {
		t.Fatalf("depth 64 should be allowed: %v", err)
	}
	var v any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("depth 64 output invalid JSON: %v", err)
	}
	rootMap, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("depth 64 root not object: %T", v)
	}
	cur := rootMap["a"]
	for i := 0; i < 64; i++ {
		arr, ok := cur.([]any)
		if !ok || len(arr) != 1 {
			t.Fatalf("depth 64 nesting broken at level %d: %T", i, cur)
		}
		cur = arr[0]
	}
	if cur != "x" {
		t.Fatalf("depth 64 leaf = %#v, want x", cur)
	}
	if len(out) > 16<<10 {
		t.Fatalf("depth 64 small query output unexpectedly large: %d bytes", len(out))
	}
	assertQueryTooLarge(t, "a"+strings.Repeat("[0]", 65)+"=x")

	// 深度合法（61 段 ≤64）但格式化输出超 8MiB：a + 60×[0] + [99999]=x。
	// 槽位 100060 ≤200000 也合法，因此必须由 pretty-print 输出预算拦截（不能只靠槽位）。
	deepOutput := "a" + strings.Repeat("[0]", 60) + "[99999]=x"
	root := parseQueryTreeForTest(t, deepOutput)
	if _, ok := root.queryArraySlots(maxQueryArraySlots); !ok {
		t.Fatalf("probe should pass slot budget; output budget must be the guard")
	}
	est, ok := root.queryOutputEstimate(maxQueryOutputBytes)
	if ok {
		t.Fatalf("probe should exceed output budget, estimate=%d limit=%d", est, maxQueryOutputBytes)
	}
	assertQueryTooLarge(t, deepOutput)

	// 单大数组 a[100000]（约 0.6MB 输出）仍必须正常，不误杀合法结果。
	out, err = QueryToJSON("a[100000]=x")
	if err != nil {
		t.Fatalf("single a[100000] must remain allowed: %v", err)
	}
	if len(out) > maxQueryOutputBytes || len(out) < 500_000 {
		t.Fatalf("single a[100000] output size unexpected: %d", len(out))
	}
	// 常规浅层嵌套数组仍正常。
	if _, err := QueryToJSON("a[0][b]=x&a[1][b]=y&m[n][0]=z"); err != nil {
		t.Fatalf("ordinary nested query regressed: %v", err)
	}
}

func TestQueryToJSONSlotBudgetUnchanged(t *testing.T) {
	// 20 组稀疏二维大下标仍由槽位预算快速拒绝（错误 key 保持 query_slots）。
	var b strings.Builder
	for i := 0; i < 20; i++ {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString("a[")
		b.WriteByte(byte('0' + i/10))
		b.WriteByte(byte('0' + i%10))
		b.WriteString("][100000]=x")
	}
	var err error
	allocated := queryAllocDelta(func() {
		_, err = QueryToJSON(b.String())
	})
	if err == nil {
		t.Fatal("20 sparse arrays should still be rejected by slot budget")
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.convert.query_slots" {
		t.Fatalf("want err.convert.query_slots (unchanged), got %T %v", err, err)
	}
	if allocated > 4<<20 {
		t.Fatalf("slot-budget rejection allocated %d bytes", allocated)
	}
}
