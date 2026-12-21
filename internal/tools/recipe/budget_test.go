package recipe

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"errors"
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
