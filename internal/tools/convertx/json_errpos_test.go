package convertx

import (
	"strings"
	"testing"
)

// 转换页的 JSON 语法错误要带行列（与 JSON 工作台口径一致），所有走 decodeJSON 的方向都受益。
func TestJSONSyntaxErrorHasLineAndColumn(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
		col  int
	}{
		{"second-line", "{\n \"a\": }\n", 2, 7},
		{"first-line", "{\"a\": }", 1, 7},
		{"trailing-comma", "{\"a\":1,}", 1, 8},
	}
	for _, c := range cases {
		_, err := JSONToYAML(c.src)
		if err == nil {
			t.Errorf("%s: expected a syntax error", c.name)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, "第 ") || !strings.Contains(msg, " 行第 ") {
			t.Errorf("%s: error lacks position: %q", c.name, msg)
		}
	}
	// 精确核对一处行列：第二行第 7 列。
	_, err := JSONToYAML("{\n \"a\": }\n")
	if err == nil || !strings.Contains(err.Error(), "第 2 行第 7 列") {
		t.Fatalf("position mismatch: %v", err)
	}
	// 非语法错误（空输入）保持原文案。
	if _, err := JSONToYAML("   "); err == nil || strings.Contains(err.Error(), "行第") {
		t.Fatalf("empty input should keep the plain message: %v", err)
	}
}
