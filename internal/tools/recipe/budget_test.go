package recipe

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func fixBRecipeKey(t *testing.T, err error, key string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with key %s, got nil", key)
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != key {
		t.Fatalf("error = %v (%T), want key %s", err, err, key)
	}
}

func TestFixBLineOpsRejectHugeLineCountBeforeSplitting(t *testing.T) {
	for _, op := range []string{"text_sort", "text_unique"} {
		// 仅比上限多一行：约 200 KiB 输入，但旧实现会为百万行分配约 1 GB。
		big := strings.Repeat("x\n", MaxLines+1)
		start := time.Now()
		res := Run(big, []Step{{Op: op}, {Op: "text_trim"}})
		if len(res) != 1 {
			t.Fatalf("%s: expected stop at first failure, got %d results", op, len(res))
		}
		fixBRecipeKey(t, res[0].Err, "err.recipe.too_many_lines")
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("%s: budget error took %v; line counting should reject before splitting", op, d)
		}
	}

	// 恰好在上限内的行数应正常处理（边界不误伤）。
	atLimit := strings.Repeat("x\n", MaxLines)
	res := Run(atLimit, []Step{{Op: "text_sort"}})
	if res[0].Err != nil {
		t.Fatalf("exactly %d lines should be allowed: %v", MaxLines, res[0].Err)
	}
	if res[0].Output != atLimit {
		t.Fatalf("sort at limit changed output length %d -> %d", len(atLimit), len(res[0].Output))
	}
}

func TestFixBLineOpsCumulativeWorkBudget(t *testing.T) {
	// 单行 6 MiB（行数只有 1，不触发行数上限）：连续 3 次 text_sort 累计 18 MiB，
	// 超过 16 MiB 累计预算，第 3 步应在处理前报错。
	chunk := strings.Repeat("a", 6<<20)
	res := Run(chunk, []Step{{Op: "text_sort"}, {Op: "text_sort"}, {Op: "text_sort"}})
	if len(res) != 3 {
		t.Fatalf("got %d results, want 3", len(res))
	}
	if res[0].Err != nil || res[1].Err != nil {
		t.Fatalf("first two steps should fit budget: %v %v", res[0].Err, res[1].Err)
	}
	fixBRecipeKey(t, res[2].Err, "err.recipe.line_work")

	// 每次 Run 的累计预算是独立的：同样输入单独再跑仍应成功。
	again := Run(chunk, []Step{{Op: "text_sort"}})
	if again[0].Err != nil {
		t.Fatalf("fresh Run should reset line work budget: %v", again[0].Err)
	}

	// 行级操作与非行级操作交错时，只有行级步骤计入累计预算。
	mixed := Run(chunk, []Step{{Op: "text_trim"}, {Op: "text_upper"}, {Op: "text_sort"}, {Op: "text_sort"}})
	if mixed[2].Err != nil || mixed[3].Err != nil {
		t.Fatalf("non-line ops should not consume line budget: %v %v", mixed[2].Err, mixed[3].Err)
	}
}

func TestFixBGzipDecompressedHugeLineCountRejectedByLineOps(t *testing.T) {
	// 复现审查场景：一个很小的 gzip 解压出大量换行文本（<256 KiB 压缩输入），
	// 随后 text_unique 必须在拆行前被行数预算拒绝，而不是分配上 GB 内存 / 卡住数秒。
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	const lines = 300_000
	block := strings.Repeat("row\n", 1000)
	for i := 0; i < lines/1000; i++ {
		if _, err := zw.Write([]byte(block)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	compressed := buf.Len()
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())
	if compressed > 256<<10 {
		t.Fatalf("test fixture compressed size = %d, expected a small gzip", compressed)
	}
	start := time.Now()
	res := Run(b64, []Step{
		{Op: "base64_decode"},
		{Op: "gzip_decompress"},
		{Op: "text_unique"},
		{Op: "text_sort"},
	})
	elapsed := time.Since(start)
	if len(res) != 3 {
		t.Fatalf("expected stop at text_unique, got %d results", len(res))
	}
	if res[0].Err != nil || res[1].Err != nil {
		t.Fatalf("decode/decompress should succeed: %v %v", res[0].Err, res[1].Err)
	}
	if res[1].Output == "" || !strings.HasPrefix(res[1].Output, "row\n") {
		t.Fatalf("unexpected decompressed output prefix: %.20q", res[1].Output)
	}
	fixBRecipeKey(t, res[2].Err, "err.recipe.too_many_lines")
	if elapsed > 2*time.Second {
		t.Fatalf("rejected pipeline took %v; should reject before splitting", elapsed)
	}

	// 同一 gzip 若是少量行则应正常去重排序（预算不误伤正常数据）。
	small := Run("b\na\nb\n", []Step{{Op: "gzip_compress"}, {Op: "gzip_decompress"}, {Op: "text_unique"}, {Op: "text_sort"}})
	if small[3].Err != nil || small[3].Output != "a\nb\n" {
		t.Fatalf("small gzip line ops = %q (%v)", small[3].Output, small[3].Err)
	}
}

func gzipBase64Text(t *testing.T, data []byte) string {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestFixBRecipeTotalOutputBudgetBase64Chain(t *testing.T) {
	// 256 KiB 零字节 gzip 后 Base64 输入很小；gzip_decompress 后连续 base64_encode
	// 输出按 4/3 倍增长，累计约 16 步超过 64 MiB 预算，必须在 ~16 步内被拒，
	// 而不是继续放大到 GB 级。
	b64 := gzipBase64Text(t, make([]byte, 256<<10))
	if len(b64) > 8<<10 {
		t.Fatalf("fixture should be a small text input, got %d bytes", len(b64))
	}
	steps := []Step{{Op: "gzip_decompress"}}
	for i := 0; i < 20; i++ {
		steps = append(steps, Step{Op: "base64_encode"})
	}
	start := time.Now()
	res := Run(b64, steps)
	elapsed := time.Since(start)
	if len(res) >= len(steps) {
		t.Fatalf("base64 chain was not stopped by output budget: %d results", len(res))
	}
	if len(res) < 14 || len(res) > 19 {
		t.Fatalf("expected budget rejection around ~16 steps, stopped after %d results", len(res))
	}
	if res[0].Err != nil || len(res[0].Output) != 256<<10 {
		t.Fatalf("decompress step: len=%d err=%v", len(res[0].Output), res[0].Err)
	}
	lastIdx := len(res) - 1
	last := res[lastIdx]
	fixBRecipeKey(t, last.Err, "err.recipe.output_budget")
	if last.Output != "" {
		t.Fatalf("rejected step must clear Output, got %d bytes", len(last.Output))
	}
	var ie *i18n.Error
	if errors.As(last.Err, &ie) && (len(ie.Args) != 1 || fmt.Sprint(ie.Args[0]) != "64") {
		t.Fatalf("output_budget args = %v, want 64", ie.Args)
	}
	// 前序步骤都成功，累计输出不超预算；而按 4/3 增长，本步若保留必超预算。
	cum := 0
	for i := 0; i < lastIdx; i++ {
		if res[i].Err != nil || res[i].Output == "" {
			t.Fatalf("step %d (%s) should succeed before budget: len=%d err=%v", i, res[i].Op, len(res[i].Output), res[i].Err)
		}
		cum += len(res[i].Output)
	}
	if cum > MaxTotalOutputBytes {
		t.Fatalf("prior cumulative output %d already exceeds budget", cum)
	}
	prevLen := len(res[lastIdx-1].Output)
	// base64.StdEncoding 输出长度 = 4 * ceil(n/3)。
	nextLen := 4 * ((prevLen + 2) / 3)
	if cum+nextLen <= MaxTotalOutputBytes {
		t.Fatalf("step rejected while cumulative %d + next %d would fit budget %d", cum, nextLen, MaxTotalOutputBytes)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("base64 chain rejection took %v, should be well under 2s", elapsed)
	}
	// 新 key 中英都有可读文案（不暴露裸 key）。
	if zh := i18n.T(i18n.ZhHans, "err.recipe.output_budget", 64); !strings.Contains(zh, "64") || strings.Contains(zh, "err.recipe") {
		t.Fatalf("zh output_budget text = %q", zh)
	}
	if en := i18n.T(i18n.En, "err.recipe.output_budget", 64); !strings.Contains(en, "64") || strings.Contains(en, "err.recipe") {
		t.Fatalf("en output_budget text = %q", en)
	}
}

func TestFixBRecipeDecompress32MiBThenEncodeRejected(t *testing.T) {
	const size = MaxDecompressBytes // 32 MiB
	b64 := gzipBase64Text(t, make([]byte, size))
	// 单步 32 MiB 解压本身允许（累计 32 MiB ≤ 64 MiB 预算）。
	one := Run(b64, []Step{{Op: "gzip_decompress"}})
	if len(one) != 1 || one[0].Err != nil {
		t.Fatalf("single 32MiB decompress should be allowed: len=%d err=%v", len(one), one[0].Err)
	}
	if len(one[0].Output) != size {
		t.Fatalf("decompressed len = %d, want %d", len(one[0].Output), size)
	}
	one = nil

	// 解压后再 Base64：累计 32 MiB + ~42.7 MiB > 64 MiB，第二步必须被拒并清空输出。
	start := time.Now()
	res := Run(b64, []Step{{Op: "gzip_decompress"}, {Op: "base64_encode"}, {Op: "base64_encode"}})
	elapsed := time.Since(start)
	if len(res) != 2 {
		t.Fatalf("expected stop at base64_encode, got %d results", len(res))
	}
	if res[0].Err != nil || len(res[0].Output) != size {
		t.Fatalf("decompress result: len=%d err=%v", len(res[0].Output), res[0].Err)
	}
	fixBRecipeKey(t, res[1].Err, "err.recipe.output_budget")
	if res[1].Output != "" {
		t.Fatalf("rejected base64 step must clear Output, got %d bytes", len(res[1].Output))
	}
	if elapsed > 5*time.Second {
		t.Fatalf("32MiB decompress+encode rejection took %v", elapsed)
	}
}

func TestFixBRecipeSingleOutputOverBudgetRejected(t *testing.T) {
	// 单步本身输出超过 64 MiB（50 MiB → Base64 ≈ 66.7 MiB）也必须被拒并清空输出。
	input := strings.Repeat("a", 50<<20)
	res := Run(input, []Step{{Op: "base64_encode"}, {Op: "text_trim"}})
	if len(res) != 1 {
		t.Fatalf("expected stop at first step, got %d results", len(res))
	}
	fixBRecipeKey(t, res[0].Err, "err.recipe.output_budget")
	if res[0].Output != "" {
		t.Fatalf("rejected single step must clear Output, got %d bytes", len(res[0].Output))
	}
}
