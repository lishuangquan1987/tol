package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/tools/imgx"
)

func TestParseArgsBooleanFlagDoesNotConsumePositional(t *testing.T) {
	p := parseArgs([]string{"image", "in.png", "--favicon", "out.ico"})
	if !p.bools["favicon"] {
		t.Fatalf("favicon should be boolean true: %+v", p)
	}
	if strings.Join(p.pos, ",") != "image,in.png,out.ico" {
		t.Fatalf("positional = %v", p.pos)
	}
	if _, ok := p.flags["favicon"]; ok {
		t.Fatalf("favicon should not be in flags: %v", p.flags)
	}
	// --key=value 与布尔等号写法
	p = parseArgs([]string{"--sort=true", "--favicon=false", "-n=5"})
	if !p.bools["sort"] || p.bools["favicon"] || p.flags["n"] != "5" {
		t.Fatalf("equals parsing = %+v", p)
	}
}

func TestParseArgsNegativeValueAndTerminator(t *testing.T) {
	p := parseArgs([]string{"mock", "--seed", "-1", "-n", "3", "--", "-literal"})
	if p.flags["seed"] != "-1" || p.flags["n"] != "3" {
		t.Fatalf("flags = %v", p.flags)
	}
	if strings.Join(p.pos, ",") != "mock,-literal" {
		t.Fatalf("pos = %v", p.pos)
	}
	seed, err := p.int64Flag("seed", 42)
	if err != nil || seed != -1 {
		t.Fatalf("seed = %d, %v", seed, err)
	}
}

func TestNumericFlagValidation(t *testing.T) {
	tmp := t.TempDir()
	out := filepath.Join(tmp, "out.json")
	// 负 seed 正常生成
	if err := cmdMock([]string{"--seed", "-1", "-n", "1", "-o", out}); err != nil {
		t.Fatalf("negative seed should work: %v", err)
	}
	if b, err := os.ReadFile(out); err != nil || len(b) == 0 {
		t.Fatalf("mock output missing: %v", err)
	}
	// 非法数字 / 缺值 / 越界均报错，不静默回落默认值
	for _, args := range [][]string{
		{"-n", "abc"},
		{"-n"},
		{"-seed", "xyz"},
		{"-n", "0"},
		{"-n", "1001"},
	} {
		if err := cmdMock(args); err == nil {
			t.Errorf("cmdMock(%v) should error", args)
		}
	}
	p := parseArgs([]string{"-n", "abc"})
	if _, err := p.intFlag("n", 10); err == nil {
		t.Fatal("intFlag should reject non-integer")
	}
}

func TestImageAndQRFlagValidation(t *testing.T) {
	tmp := t.TempDir()
	in := filepath.Join(tmp, "in.png")
	if err := os.WriteFile(in, imgx.Sample(), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-i", in, "-q", "abc"},
		{"-i", in, "-q", "0"},
		{"-i", in, "-q", "101"},
		{"-i", in, "-w", "-1"},
		{"-i", in, "-h", "xyz"},
	} {
		if err := cmdImage(args); err == nil {
			t.Errorf("cmdImage(%v) should error", args)
		}
	}
	// 非法 -w 即使拼在 --favicon 之后也应被发现
	if err := cmdImage([]string{"-i", in, "--favicon", "-w", "xyz"}); err == nil {
		t.Fatal("image with invalid -w after boolean flag should error")
	}
	for _, args := range [][]string{
		{"encode", "hi", "-size", "abc"},
		{"encode", "hi", "-size", "0"},
		{"encode", "hi", "-size", "5000"},
	} {
		if err := cmdQR(args); err == nil {
			t.Errorf("cmdQR(%v) should error", args)
		}
	}
	// 合法参数可正常编码
	out := filepath.Join(tmp, "q.png")
	if err := cmdQR([]string{"encode", "hi", "-size", "256", "-o", out}); err != nil {
		t.Fatalf("valid qr encode failed: %v", err)
	}
	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		t.Fatalf("qr output missing: %v", err)
	}
}
