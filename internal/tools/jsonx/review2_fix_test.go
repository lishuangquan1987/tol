package jsonx

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// --- Schema: 大指数 / 超长数字复杂度预检 ---

func TestSchemaTooComplexNumbersRejectedFast(t *testing.T) {
	longMantissa := "1" + strings.Repeat("0", 5000)
	cases := []struct {
		name, doc, schema string
	}{
		{"scalar_doc", `1e1000000`, `{"type":"number"}`},
		{"array_items", `[1e1000000,1e1000000,1e1000000,1e1000000,1e1000000]`, `{"type":"array","items":{"type":"integer"}}`},
		{"negative_exp", `1e-1000000`, `{"type":"number"}`},
		{"long_mantissa", longMantissa, `{"type":"number"}`},
		{"schema_number", `1`, `{"type":"number","minimum":1e1000000}`},
		{"nested_doc", `{"a":[{"b":1e1000000}]}`, `{"type":"object","properties":{"a":{"type":"array","items":{"type":"object","properties":{"b":{"type":"number"}}}}}}`},
		{"const_number", `1`, `{"const":1e1000000}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			start := time.Now()
			issues, err := ValidateSchema(c.doc, c.schema)
			elapsed := time.Since(start)
			if err == nil {
				t.Fatalf("too-complex number should be rejected, got issues=%v", issues)
			}
			if issues != nil {
				t.Fatalf("fatal schema error should return nil issues, got %v", issues)
			}
			var ie *i18n.Error
			if !errors.As(err, &ie) || ie.Key != "err.schema.number_too_large" {
				t.Fatalf("want localized err.schema.number_too_large, got %T %v", err, err)
			}
			if elapsed > 300*time.Millisecond {
				t.Fatalf("complexity precheck too slow: %v (big.Rat work must happen after the bound)", elapsed)
			}
			zh := err.Error()
			if strings.Contains(zh, "%!") || !strings.Contains(zh, "4096") || !strings.Contains(zh, "复杂") {
				t.Fatalf("zh error malformed: %q", zh)
			}
			en := i18n.FormatError(i18n.En, err)
			if strings.Contains(en, "%!") || !strings.Contains(en, "too complex") || !strings.Contains(en, "4096") {
				t.Fatalf("en error malformed: %q", en)
			}
		})
	}
	// 普通大整数 / 高精度小数 / 1e3 仍在有界范围内保持精确比较。
	if issues, err := ValidateSchema(`1e3`, `{"type":"integer","minimum":1000,"maximum":1000,"multipleOf":100}`); err != nil || len(issues) != 0 {
		t.Fatalf("1e3 should be exact integer 1000: issues=%v err=%v", issues, err)
	}
	if issues, err := ValidateSchema(`{"x":1e4096}`, `{"properties":{"x":{"minimum":1e4095}}}`); err != nil || len(issues) != 0 {
		t.Fatalf("bounded 1e4096 should still compare exactly: issues=%v err=%v", issues, err)
	}
	if issues, err := ValidateSchema(`9007199254740993`, `{"type":"integer","const":9007199254740993}`); err != nil || len(issues) != 0 {
		t.Fatalf("ordinary big integer exact compare broke: issues=%v err=%v", issues, err)
	}
}

// --- JSONC: 未闭合块注释 ---

func TestJSONCUnclosedBlockCommentRejected(t *testing.T) {
	cases := []string{
		`{"a":1} /*`,
		"{\n  \"a\": 1,\n  /* unterminated",
		`/* only a comment`,
		`{"a": /*`,
	}
	checks := []struct {
		name string
		run  func(string) error
	}{
		{"Validate", func(s string) error { return Validate(s) }},
		{"Format", func(s string) error { _, err := Format(s, Options{Indent: "  "}); return err }},
		{"Decode", func(s string) error { _, err := Decode(s); return err }},
	}
	for _, src := range cases {
		wantLine, wantCol := Position(src, int64(len(src)))
		for _, c := range checks {
			t.Run(c.name+"/"+src, func(t *testing.T) {
				err := c.run(src)
				if err == nil {
					t.Fatal("unclosed block comment should be rejected")
				}
				var se *SyntaxError
				if !errors.As(err, &se) {
					t.Fatalf("want *SyntaxError, got %T %v", err, err)
				}
				if se.Key != "err.json.unclosed_comment" {
					t.Fatalf("key=%q, want err.json.unclosed_comment (%v)", se.Key, err)
				}
				if se.Line != wantLine || se.Col != wantCol {
					t.Fatalf("want Position(src,len)=(%d,%d), got (%d,%d)", wantLine, wantCol, se.Line, se.Col)
				}
				zh := err.Error()
				en := i18n.FormatError(i18n.En, err)
				if strings.Contains(zh, "%!") || !strings.Contains(zh, "注释") {
					t.Fatalf("zh error malformed: %q", zh)
				}
				if strings.Contains(en, "%!") || !strings.Contains(en, "Unterminated block comment") {
					t.Fatalf("en error malformed: %q", en)
				}
			})
		}
	}
	// 闭合的块注释与字符串内的 /* 仍是合法 JSONC / JSON。
	for _, valid := range []string{`{"a":1} /* closed */`, `{"a":1} /* multi
line */`, `{"a":"/* not a comment */"}`} {
		if err := Validate(valid); err != nil {
			t.Errorf("valid input rejected (%q): %v", valid, err)
		}
	}
}

// --- ToGoStruct: 导出名、非 ASCII 数字开头、方法名冲突 ---

func typeCheckGeneratedGo(t *testing.T, out string) *ast.File {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "gen.go", "package p\n\n"+out, parser.AllErrors)
	if err != nil {
		t.Fatalf("generated Go does not parse: %v\n%s", err, out)
	}
	conf := types.Config{Importer: review2Importer}
	if _, err := conf.Check("p", fset, []*ast.File{f}, nil); err != nil {
		t.Fatalf("generated Go does not type-check/compile: %v\n%s", err, out)
	}
	return f
}

var review2Importer = importer.Default()

func firstFieldRunes(t *testing.T, f *ast.File, typeName string) []rune {
	t.Helper()
	st := structField(t, f, typeName, "")
	var out []rune
	for _, field := range st.Fields.List {
		if len(field.Names) == 0 {
			continue
		}
		name := field.Names[0].Name
		r := []rune(name)
		if len(r) == 0 {
			t.Fatalf("empty field name in %s", typeName)
		}
		out = append(out, r[0])
	}
	return out
}

func TestToGoStructExportsChineseDigitAndReservesMethods(t *testing.T) {
	// 中文 / 非 ASCII 数字开头键：首 rune 非 unicode.IsUpper，必须加 X 前缀成为
	// Go 导出字段，否则 encoding/json 会忽略该字段。
	exportedSources := []string{
		`{"普通":1,"名字":"x"}`,
		`{"١٢٣":1,"１２３":2,"१२३":3}`,
	}
	for _, src := range exportedSources {
		out, err := ToGoStruct(src, "Root")
		if err != nil {
			t.Fatal(err)
		}
		f := parseGeneratedGo(t, out)
		firsts := firstFieldRunes(t, f, "Root")
		if len(firsts) == 0 {
			t.Fatalf("no fields generated:\n%s", out)
		}
		for _, r := range firsts {
			if !unicode.IsUpper(r) {
				t.Fatalf("field name starts with non-uppercase rune %q (not exported):\n%s", string(r), out)
			}
		}
	}
	// 中文键即使只靠 json tag（无特殊键 → 不生成方法）也必须导出。
	out, err := ToGoStruct(`{"普通":1,"名字":"x"}`, "Root")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "X普通") || !strings.Contains(out, "X名字") {
		t.Fatalf("Chinese keys should become X-prefixed exported fields:\n%s", out)
	}
	if strings.Contains(out, "MarshalJSON") || strings.Contains(out, "UnmarshalJSON") {
		t.Fatalf("plain Chinese-key struct should not need custom JSON methods:\n%s", out)
	}
	// 一次类型检查覆盖中文 / 非 ASCII 数字开头的普通（无自定义方法）结构体。
	plainOut, err := ToGoStruct(`{"普通":1,"名字":"x","١٢٣":3,"１２３":4,"१२३":5}`, "Root")
	if err != nil {
		t.Fatal(err)
	}
	typeCheckGeneratedGo(t, plainOut)

	// 方法名冲突：marshalJSON / unmarshalJSON 会映射成 MarshalJSON / UnmarshalJSON
	// 字段名；当结构体因特殊键需要生成同名方法时，必须先预占方法名并给字段改名。
	conflictSrc := `{"marshalJSON":1,"unmarshalJSON":2,"MarshalJSON":3,"UnmarshalJSON":4,"jsON":5,"a,b":6,"普通":7,"١٢٣":8}`
	out, err = ToGoStruct(conflictSrc, "Root")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "MarshalJSON2") || !strings.Contains(out, "UnmarshalJSON2") {
		t.Fatalf("conflicting field names were not renamed:\n%s", out)
	}
	if !strings.Contains(out, "func (x *Root) UnmarshalJSON(") || !strings.Contains(out, "func (x Root) MarshalJSON(") {
		t.Fatalf("custom JSON methods missing:\n%s", out)
	}
	f := typeCheckGeneratedGo(t, out)
	st := structField(t, f, "Root", out)
	names := map[string]bool{}
	for _, field := range st.Fields.List {
		for _, n := range field.Names {
			if names[n.Name] {
				t.Fatalf("duplicate field name %s:\n%s", n.Name, out)
			}
			names[n.Name] = true
			if n.Name == "MarshalJSON" || n.Name == "UnmarshalJSON" {
				t.Fatalf("field collides with generated method: %s\n%s", n.Name, out)
			}
			r := []rune(n.Name)[0]
			if !unicode.IsUpper(r) {
				t.Fatalf("field %s is not exported:\n%s", n.Name, out)
			}
		}
	}

	// 临时编译并实际执行生成的代码，验证所有键（中文 / 非 ASCII 数字 / 方法名冲突 /
	// 逗号 / 反引号 / 引号 / 换行 / 反斜杠）都能 JSON 往返。
	runtimeSrc := map[string]any{}
	for _, k := range []string{
		"普通", "名字", "marshalJSON", "unmarshalJSON", "MarshalJSON", "UnmarshalJSON",
		"jsON", "a,b", "a`b", `a"b`, "a\nb", `a\b`, "١٢٣", "１２３", "१२३", "normal",
	} {
		runtimeSrc[k] = "v:" + k
	}
	runtimeData, err := json.Marshal(runtimeSrc)
	if err != nil {
		t.Fatal(err)
	}
	// 默认单测只做 go/parser + go/types 编译检查（快）；设置环境变量后可额外用
	// 临时 go run 真正执行生成代码并校验 JSON 往返（首次构建约数秒）。
	if os.Getenv("TOL_GENERATED_GO_E2E") == "1" {
		runtimeRoundTripGenerated(t, string(runtimeData))
	}
}

func runtimeRoundTripGenerated(t *testing.T, src string) {
	t.Helper()
	out, err := ToGoStruct(src, "Root")
	if err != nil {
		t.Fatalf("ToGoStruct: %v", err)
	}
	typeCheckGeneratedGo(t, out)

	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if _, err := os.Stat(goBin); err != nil {
		if p, lookErr := exec.LookPath("go"); lookErr == nil {
			goBin = p
		} else {
			t.Skip("go toolchain not available for generated-code compile test")
		}
	}
	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module gencheck\n\ngo 1.27\n")
	write("gen.go", "package main\n\n"+out+"\n")
	write("main.go", strings.Join([]string{
		`package main`,
		``,
		`import (`,
		`	"encoding/json"`,
		`	"fmt"`,
		`	"os"`,
		`	"reflect"`,
		`)`,
		``,
		`func main() {`,
		`	data, err := os.ReadFile("input.json")`,
		`	if err != nil { fmt.Println("read:", err); os.Exit(2) }`,
		`	var orig any`,
		`	if err := json.Unmarshal(data, &orig); err != nil { fmt.Println("orig:", err); os.Exit(3) }`,
		`	var x Root`,
		`	if err := json.Unmarshal(data, &x); err != nil { fmt.Println("unmarshal:", err); os.Exit(4) }`,
		`	encoded, err := json.Marshal(x)`,
		`	if err != nil { fmt.Println("marshal:", err); os.Exit(5) }`,
		`	var back any`,
		`	if err := json.Unmarshal(encoded, &back); err != nil { fmt.Println("back:", err); os.Exit(6) }`,
		`	if !reflect.DeepEqual(orig, back) {`,
		`		fmt.Printf("roundtrip mismatch\norig=%#v\nback=%#v\njson=%s\n", orig, back, encoded)`,
		`		os.Exit(7)`,
		`	}`,
		`	fmt.Println("ok")`,
		`}`,
	}, "\n"))
	// 构造包含全部键类的 JSON 输入。
	big := map[string]any{}
	for _, k := range []string{
		"普通", "名字", "marshalJSON", "unmarshalJSON", "MarshalJSON", "UnmarshalJSON",
		"jsON", "a,b", "a`b", `a"b`, "a\nb", `a\b`, "١٢٣", "１２３", "१२३", "normal",
	} {
		big[k] = "v:" + k
	}
	data, err := json.Marshal(big)
	if err != nil {
		t.Fatal(err)
	}
	write("input.json", string(data))

	cmd := exec.Command(goBin, "run", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GO111MODULE=on")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated Go failed compile/roundtrip: %v\n%s\nsource:\n%s", err, output, out)
	}
	if !strings.Contains(string(output), "ok") {
		t.Fatalf("generated Code roundtrip output: %s", output)
	}
}
