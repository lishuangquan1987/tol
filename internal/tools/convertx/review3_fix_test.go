package convertx

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func queryAllocDelta(fn func()) uint64 {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// sparse20Query 复现 309 字节 / 20 组稀疏二维大下标：旧实现输出 24MB、分配 208MB。
func sparse20Query() string {
	var b strings.Builder
	for i := 0; i < 20; i++ {
		if i > 0 {
			b.WriteByte('&')
		}
		fmt.Fprintf(&b, "a[%d][100000]=x", i)
	}
	return b.String()
}

func TestQueryToJSONSparseSlotsBudgetRejectedBeforeAllocation(t *testing.T) {
	q := sparse20Query()
	if len(q) > 400 {
		t.Fatalf("probe query unexpectedly large: %d bytes", len(q))
	}
	var out string
	var err error
	start := time.Now()
	allocated := queryAllocDelta(func() {
		out, err = QueryToJSON(q)
	})
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("20 sparse large arrays should hit slot budget, got %d bytes output", len(out))
	}
	if out != "" {
		t.Fatalf("slot-budget error should return empty output, got %d bytes", len(out))
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.convert.query_slots" {
		t.Fatalf("want localized err.convert.query_slots, got %T %v", err, err)
	}
	if elapsed > 200*time.Millisecond {
		t.Fatalf("slot budget rejection too slow: %v (must happen before value() allocation)", elapsed)
	}
	if allocated > 4<<20 {
		t.Fatalf("slot budget rejection allocated %d bytes; large arrays were allocated before the check", allocated)
	}
	zh := err.Error()
	en := i18n.FormatError(i18n.En, err)
	if strings.Contains(zh, "%!") || !strings.Contains(zh, "槽位") || !strings.Contains(zh, "200000") {
		t.Fatalf("zh query_slots error malformed: %q", zh)
	}
	if strings.Contains(en, "%!") || !strings.Contains(en, "slots") || !strings.Contains(en, "200000") {
		t.Fatalf("en query_slots error malformed: %q", en)
	}
	// 两个 100000 级大下标（≥200004 槽位）同样超出总预算。
	q2 := "a[0][100000]=x&a[1][100000]=y"
	start = time.Now()
	allocated = queryAllocDelta(func() {
		out, err = QueryToJSON(q2)
	})
	if err == nil || out != "" || !errors.As(err, &ie) || ie.Key != "err.convert.query_slots" {
		t.Fatalf("two large arrays should hit slot budget: out=%d err=%v", len(out), err)
	}
	if time.Since(start) > 200*time.Millisecond || allocated > 4<<20 {
		t.Fatalf("two-array rejection not bounded: elapsed=%v alloc=%d", time.Since(start), allocated)
	}
	// 20 组合法的小数组不应误伤：20 × a[i][0] 仅占 20+20=40 槽位。
	var small strings.Builder
	for i := 0; i < 20; i++ {
		if i > 0 {
			small.WriteByte('&')
		}
		fmt.Fprintf(&small, "a[%d][0]=x", i)
	}
	got, err := QueryToJSON(small.String())
	if err != nil {
		t.Fatalf("20 small nested arrays should be allowed: %v", err)
	}
	want := map[string]any{"a": make([]any, 20)}
	for i := range want["a"].([]any) {
		want["a"].([]any)[i] = []any{"x"}
	}
	if !reflect.DeepEqual(decodeConvAny(t, got), want) {
		t.Fatalf("20 small arrays parse mismatch: %s", got)
	}
}

func TestQueryToJSONSingleLargeNestedArrayStillWorks(t *testing.T) {
	// 单个嵌套 a[0][100000] 占 100002 槽位（node a: 1 + child: 100001）≤ 200000，合法。
	start := time.Now()
	out, err := QueryToJSON("a[0][100000]=x")
	if err != nil {
		t.Fatalf("single nested large array should be allowed: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("single nested large array too slow: %v", elapsed)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("output invalid JSON: %v", err)
	}
	outer, ok := parsed["a"].([]any)
	if !ok || len(outer) != 1 {
		t.Fatalf("outer array shape: %T len=%d", parsed["a"], len(outer))
	}
	inner, ok := outer[0].([]any)
	if !ok || len(inner) != 100001 || inner[100000] != "x" {
		t.Fatalf("inner array shape: ok=%v len=%d", ok, len(inner))
	}
}

func TestQueryToJSONPureDigitIndexOverflowRejected(t *testing.T) {
	huge := strings.Repeat("9", 30)
	cases := []string{
		"a[" + huge + "]=x",
		"a[3000000000]=x",
		"a[0][" + huge + "]=x",
		"a[" + strings.Repeat("0", 40) + "100001]=x", // 有效数字 100001 仍超上限
	}
	for _, q := range cases {
		start := time.Now()
		out, err := QueryToJSON(q)
		elapsed := time.Since(start)
		if err == nil {
			t.Fatalf("QueryToJSON(%q) should reject pure-digit index overflow, got %d bytes", q, len(out))
		}
		if out != "" {
			t.Fatalf("invalid index should return empty output, got %q", out)
		}
		var ie *i18n.Error
		if !errors.As(err, &ie) || ie.Key != "err.convert.query_index" {
			t.Fatalf("QueryToJSON(%q): want localized err.convert.query_index, got %T %v", q, err, err)
		}
		if elapsed > 100*time.Millisecond {
			t.Fatalf("QueryToJSON(%q) too slow: %v", q, elapsed)
		}
		zh := err.Error()
		en := i18n.FormatError(i18n.En, err)
		if strings.Contains(zh, "%!") || strings.Contains(en, "%!") {
			t.Fatalf("placeholder misuse: zh=%q en=%q", zh, en)
		}
		if !strings.Contains(zh, "100000") || !strings.Contains(en, "exceeds the limit") {
			t.Fatalf("index error malformed: zh=%q en=%q", zh, en)
		}
	}
	// 错误参数保留原始下标文本（30 个 9 与 3000000000），不因 int 溢出丢失。
	_, err := QueryToJSON("a[" + huge + "]=x")
	if err == nil || !strings.Contains(err.Error(), huge) {
		t.Fatalf("raw overflow index text missing from error: %v", err)
	}
	_, err = QueryToJSON("a[3000000000]=x")
	if err == nil || !strings.Contains(err.Error(), "3000000000") {
		t.Fatalf("3000000000 missing from error: %v", err)
	}

	// 纯数字带前导零仍按原下标语义解析：a[0001]=x → index 1。
	j, err := QueryToJSON("a[0001]=x")
	if err != nil {
		t.Fatalf("leading-zero index should parse: %v", err)
	}
	if want := decodeConvAny(t, `{"a":[null,"x"]}`); !reflect.DeepEqual(decodeConvAny(t, j), want) {
		t.Fatalf("leading-zero index output: %s", j)
	}
	// 超长前导零后仍是合法下标（有效数字 1）：a[000...0001]=x → index 1。
	z := "a[" + strings.Repeat("0", 80) + "1]=x"
	if j, err = QueryToJSON(z); err != nil {
		t.Fatalf("many leading zeros should still denote index 1: %v", err)
	}
	if want := decodeConvAny(t, `{"a":[null,"x"]}`); !reflect.DeepEqual(decodeConvAny(t, j), want) {
		t.Fatalf("many-leading-zero index output: %s", j)
	}
}

func TestQueryToJSONNonDigitBracketsStayObjectKeys(t *testing.T) {
	cases := []struct{ q, want string }{
		{"a[abc]=x", `{"a":{"abc":"x"}}`},
		{"a[-1]=x", `{"a":{"-1":"x"}}`},
		{"a[1a]=x", `{"a":{"1a":"x"}}`},
		{"a[%2B1]=x", `{"a":{"+1":"x"}}`},
		{"a[ 1]=x", `{"a":{" 1":"x"}}`},
		{"a[١٢٣]=x", `{"a":{"١٢٣":"x"}}`},
		{"a[]=x", `{"a":{"":"x"}}`},
	}
	for _, c := range cases {
		got, err := QueryToJSON(c.q)
		if err != nil {
			t.Errorf("QueryToJSON(%q) should treat bracket as object key: %v", c.q, err)
			continue
		}
		if !reflect.DeepEqual(decodeConvAny(t, got), decodeConvAny(t, c.want)) {
			t.Errorf("QueryToJSON(%q) = %s, want %s", c.q, got, c.want)
		}
	}
	// 顶层纯数字 base 键仍为对象键（不受方括号数字下标规则影响）。
	j, err := QueryToJSON("0=x&1=y")
	if err != nil {
		t.Fatal(err)
	}
	if want := decodeConvAny(t, `{"0":"x","1":"y"}`); !reflect.DeepEqual(decodeConvAny(t, j), want) {
		t.Fatalf("top-level numeric keys changed: %s", j)
	}
	// 原混合形态检测不受本次改动影响。
	for _, q := range []string{
		"a[0]=x&a[b]=y", "a=1&a[b]=2", "a[b]=1&a=2",
		"a[0]=x&a[]=y", "a=1&a[0]=2", "a[b]=1&a[b][0]=2",
	} {
		if out, err := QueryToJSON(q); err == nil {
			t.Errorf("mixed shape %q should still error, got %s", q, out)
		} else {
			var ie *i18n.Error
			if !errors.As(err, &ie) || ie.Key != "err.convert.query_mixed" {
				t.Errorf("mixed shape %q: want err.convert.query_mixed, got %v", q, err)
			}
		}
	}
}
