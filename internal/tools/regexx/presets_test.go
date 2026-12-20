package regexx

import (
	"regexp"
	"strings"
	"testing"
)

func TestPresetsCompileAndMatch(t *testing.T) {
	for _, p := range Presets {
		re, err := regexp.Compile(p.Pattern)
		if err != nil {
			t.Fatalf("preset %s: %v", p.Key, err)
		}
		if !re.MatchString(p.Sample) {
			t.Fatalf("preset %s does not match its sample %q", p.Key, p.Sample)
		}
	}
}

func TestCodeGeneration(t *testing.T) {
	code, err := Code("go", `(\w+)=(\w+)`, "a=1", "$1:$2")
	if err != nil || !strings.Contains(code, "ReplaceAllString") || !strings.Contains(code, "package main") {
		t.Fatalf("go code: %v\n%s", err, code)
	}
	js, err := Code("js", `(\w+)`, "abc", "")
	if err != nil || !strings.Contains(js, "matchAll") || !strings.Contains(js, "/(") {
		t.Fatalf("js code: %v\n%s", err, js)
	}
	py, err := Code("python", `\d+`, "a1b2", "")
	if err != nil || !strings.Contains(py, "re.compile") || !strings.Contains(py, "finditer") {
		t.Fatalf("py code: %v\n%s", err, py)
	}
	if _, err := Code("ruby", `a`, "", ""); err == nil {
		t.Fatal("unsupported lang should error")
	}
	if _, err := Code("go", `(`, "", ""); err == nil {
		t.Fatal("invalid pattern should error")
	}
}

func TestCodeGenerationWithFlags(t *testing.T) {
	opt := Options{IgnoreCase: true, Multiline: true, DotAll: true}
	goCode, err := CodeWithOptions("go", `^abc$`, "ABC", "x", opt)
	if err != nil || !strings.Contains(goCode, "(?ims)^abc$") {
		t.Fatalf("go flags: err=%v\n%s", err, goCode)
	}
	jsCode, err := CodeWithOptions("js", `^abc$`, "ABC", "x", opt)
	if err != nil || !strings.Contains(jsCode, "/^abc$/gims") {
		t.Fatalf("js flags: err=%v\n%s", err, jsCode)
	}
	jsSlash, err := CodeWithOptions("js", `a/b`, "a/b", "", opt)
	if err != nil || !strings.Contains(jsSlash, `"gims"`) {
		t.Fatalf("js constructor flags: err=%v\n%s", err, jsSlash)
	}
	pyCode, err := CodeWithOptions("python", `^abc$`, "ABC", "x", opt)
	if err != nil || !strings.Contains(pyCode, "re.IGNORECASE | re.MULTILINE | re.DOTALL") {
		t.Fatalf("python flags: err=%v\n%s", err, pyCode)
	}
}
