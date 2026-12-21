package jsonx

import (
	"strings"
	"testing"
	"time"
)

func TestSchemaStepBudgetAcceptsLargeValidObjectArray(t *testing.T) {
	schema := `{"type":"array","items":{"type":"object","properties":{"id":{"type":"integer"},"name":{"type":"string"}}}}`
	// 40,000 行 / 约 600KB 的合法对象数组：Round 2 前因 validateAny+validate 双计数
	// 在 40k 行即误报 too_complex；修复后应通过（每个节点只计一次 + 20 万步）。
	row := `{"id":1,"name":"x"}`
	doc := "[" + strings.TrimSuffix(strings.Repeat(row+",", 40_000), ",") + "]"
	start := time.Now()
	issues, err := ValidateSchema(doc, schema)
	if err != nil || len(issues) != 0 {
		t.Fatalf("40k-row valid array rejected: issues=%d err=%v (elapsed %s)", len(issues), err, time.Since(start))
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("40k-row validation took too long: %s", time.Since(start))
	}
}

func TestSchemaStepBudgetStillStopsExponentialDAG(t *testing.T) {
	// 无环但共享 $ref 指数展开的 DAG 仍应被 20 万步预算快速中止。
	const depth = 24
	// 直接构造 a24 -> allOf{a23,a23} ... a1 -> {} 的指数 DAG。
	var sb strings.Builder
	sb.WriteString(`{"$defs":{`)
	for i := 1; i <= depth; i++ {
		if i > 1 {
			sb.WriteByte(',')
		}
		if i == 1 {
			sb.WriteString(`"a1":{"type":"object"}`)
		} else {
			prev := "a" + itoa(i-1)
			sb.WriteString(`"a` + itoa(i) + `":{"allOf":[{"$ref":"#/$defs/` + prev + `"},{"$ref":"#/$defs/` + prev + `"}]}`)
		}
	}
	sb.WriteString(`},"$ref":"#/$defs/a` + itoa(depth) + `"}`)
	start := time.Now()
	_, err := ValidateSchema(`{}`, sb.String())
	if err == nil {
		t.Fatal("exponential DAG should hit the step budget")
	}
	if !strings.Contains(err.Error(), "步骤") && !strings.Contains(err.Error(), "step") {
		t.Fatalf("unexpected DAG error: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("exponential DAG took too long: %s", time.Since(start))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
