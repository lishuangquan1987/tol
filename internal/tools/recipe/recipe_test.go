package recipe

import (
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
)

func TestSampleChain(t *testing.T) {
	steps := []Step{{Op: "base64_decode"}, {Op: "gzip_decompress"}, {Op: "json_format"}}
	res := Run(SampleInput(), steps)
	if len(res) != 3 {
		t.Fatalf("got %d results, want 3", len(res))
	}
	for i, r := range res {
		if r.Err != nil {
			t.Fatalf("step %d failed: %v", i, r.Err)
		}
	}
	if !strings.Contains(res[2].Output, "\"name\": \"recipe\"") {
		t.Fatalf("unexpected output: %s", res[2].Output)
	}
}

func TestJQAndTextOps(t *testing.T) {
	res := Run(`{"a":{"b":[1,2,3]}}`, []Step{
		{Op: "json_jq", Arg: ".a.b[1]"},
		{Op: "text_trim"},
	})
	if len(res) != 2 || res[0].Err != nil || res[1].Err != nil {
		t.Fatalf("unexpected results: %+v", res)
	}
	if res[1].Output != "2" {
		t.Fatalf("jq output = %q, want 2", res[1].Output)
	}

	sorted := Run("b\na\nc\na\n", []Step{{Op: "text_sort"}, {Op: "text_unique"}})
	if sorted[1].Err != nil || sorted[1].Output != "a\nb\nc\n" {
		t.Fatalf("sort/unique = %q (%v)", sorted[1].Output, sorted[1].Err)
	}
	up := Run("tol", []Step{{Op: "text_upper"}})
	if up[0].Output != "TOL" {
		t.Fatalf("upper = %q", up[0].Output)
	}
}

func TestFailureStops(t *testing.T) {
	res := Run("not-json", []Step{{Op: "json_format"}, {Op: "base64_encode"}})
	if len(res) != 1 {
		t.Fatalf("expected stop at first failure, got %d results", len(res))
	}
	if res[0].Err == nil {
		t.Fatal("expected error")
	}
}

func TestGzipRoundTrip(t *testing.T) {
	res := Run("hello 世界", []Step{{Op: "gzip_compress"}, {Op: "gzip_decompress"}})
	if len(res) != 2 || res[1].Err != nil {
		t.Fatalf("results: %+v", res)
	}
	if res[1].Output != "hello 世界" {
		t.Fatalf("round trip = %q", res[1].Output)
	}
	// gzip.decompress 也能直接解 Base64 文本
	one := Run(res[0].Output, []Step{{Op: "gzip_decompress"}})
	if one[0].Err != nil || one[0].Output != "hello 世界" {
		t.Fatalf("base64 gzip decode = %q (%v)", one[0].Output, one[0].Err)
	}
}

func TestHexAndURL(t *testing.T) {
	res := Run("0x48656c6c6f", []Step{{Op: "hex_decode"}, {Op: "url_encode"}})
	if res[1].Err != nil || res[1].Output != "Hello" {
		t.Fatalf("hex/url = %q (%v)", res[1].Output, res[1].Err)
	}
	bad := Run("zz", []Step{{Op: "hex_decode"}})
	if bad[0].Err == nil {
		t.Fatal("expected hex error")
	}
}

func TestShareRoundTrip(t *testing.T) {
	steps := []Step{{Op: "base64_decode"}, {Op: "gzip_decompress"}, {Op: "json_jq", Arg: ".[0]"}}
	enc := Encode(steps)
	if !strings.HasPrefix(enc, sharePrefix) {
		t.Fatalf("unexpected share prefix: %q", enc)
	}
	got, err := Decode(enc)
	if err != nil || len(got) != len(steps) || got[2].Arg != ".[0]" {
		t.Fatalf("decode = %+v, %v", got, err)
	}
	if _, err := Decode("not-a-recipe"); err == nil {
		t.Fatal("expected decode error")
	}
	if _, err := Decode(Encode([]Step{{Op: "unknown.op"}})); err == nil {
		t.Fatal("expected unknown op error")
	}
}

func TestNeedsArgAndKeys(t *testing.T) {
	for _, op := range Ops {
		if !IsOp(op) {
			t.Errorf("%s should be IsOp", op)
		}
		if !strings.HasPrefix(LabelKey(op), "recipe.op.") {
			t.Errorf("bad label key for %s", op)
		}
	}
	if !NeedsArg("json_jq") || NeedsArg("json_format") {
		t.Fatal("NeedsArg mismatch")
	}
}

func TestResourceLimits(t *testing.T) {
	// 步骤数上限
	steps := make([]Step, MaxSteps+1)
	for i := range steps {
		steps[i] = Step{Op: "text_trim"}
	}
	if err := Validate(steps); err == nil {
		t.Fatal("too many steps should error")
	}
	// 参数过长
	long := make([]Step, 1)
	long[0] = Step{Op: "json_jq", Arg: strings.Repeat("a", MaxStepArgBytes+1)}
	if err := Validate(long); err == nil {
		t.Fatal("too long arg should error")
	}
	if _, err := Decode(strings.Repeat("A", MaxShareBytes+1)); err == nil {
		t.Fatal("oversized share string should error")
	}
	// gzip 解压上限：压缩 32 MiB 零字节，输出超限必须拒绝
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	chunk := make([]byte, 1<<20)
	for i := 0; i <= MaxDecompressBytes>>20; i++ {
		if _, err := zw.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := gunzip(buf.String()); err == nil {
		t.Fatal("gzip bomb output should be rejected")
	}
}
