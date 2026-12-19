package idgen

import (
	"bytes"
	"encoding/hex"
	"math/big"
	"strings"
	"testing"
	"time"
)

func seqBytes(n int) []byte {
	out := make([]byte, n)
	x := uint32(2463534242)
	for i := range out {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		out[i] = byte(x)
	}
	return out
}

func TestUUIDv7(t *testing.T) {
	now := time.UnixMilli(1700000000123)
	ids, err := GenerateAt(Options{Kind: UUIDv7, Count: 20}, now, bytes.NewReader(seqBytes(4096)))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if len(id) != 36 {
			t.Fatalf("UUID 长度异常: %q", id)
		}
		parts := strings.Split(id, "-")
		if len(parts) != 5 || len(parts[0]) != 8 || len(parts[1]) != 4 || len(parts[2]) != 4 || len(parts[3]) != 4 || len(parts[4]) != 12 {
			t.Fatalf("UUID 分段异常: %q", id)
		}
		if id[14] != '7' {
			t.Fatalf("版本位应为 7: %q", id)
		}
		if !strings.ContainsRune("89ab", rune(id[19])) {
			t.Fatalf("变体位应为 10xx: %q", id)
		}
		raw, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
		if err != nil {
			t.Fatal(err)
		}
		ms := int64(raw[0])<<40 | int64(raw[1])<<32 | int64(raw[2])<<24 | int64(raw[3])<<16 | int64(raw[4])<<8 | int64(raw[5])
		if ms != now.UnixMilli() {
			t.Fatalf("时间戳 = %d, want %d", ms, now.UnixMilli())
		}
		if seen[id] {
			t.Fatalf("重复 UUID: %q", id)
		}
		seen[id] = true
	}
}

func TestULID(t *testing.T) {
	now := time.UnixMilli(1700000000000)
	raw := seqBytes(4096)
	ids, err := GenerateAt(Options{Kind: ULID, Count: 30}, now, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if len(id) != 26 {
			t.Fatalf("ULID 长度异常: %q", id)
		}
		for i := 0; i < len(id); i++ {
			if strings.IndexByte(crockford, id[i]) < 0 {
				t.Fatalf("ULID 含非法字符 %q: %q", id[i], id)
			}
		}
		n := new(big.Int)
		for i := 0; i < 10; i++ {
			idx := strings.IndexByte(crockford, id[i])
			n.Mul(n, big.NewInt(32))
			n.Add(n, big.NewInt(int64(idx)))
		}
		// 前 10 位含 2 个前导 0 与 48 位毫秒时间戳。
		if got := n.Int64(); got != now.UnixMilli() {
			t.Fatalf("ULID 时间戳 = %d, want %d (%q)", got, now.UnixMilli(), id)
		}
		if seen[id] {
			t.Fatalf("重复 ULID: %q", id)
		}
		seen[id] = true
	}
	// 不同毫秒时间生成的前缀应递增。
	earlier, _ := GenerateAt(Options{Kind: ULID, Count: 1}, time.UnixMilli(1700000000000), bytes.NewReader(raw))
	later, _ := GenerateAt(Options{Kind: ULID, Count: 1}, time.UnixMilli(1700000000001), bytes.NewReader(raw))
	if !(later[0][:10] > earlier[0][:10]) {
		t.Fatalf("ULID 前缀应随时间递增: %q vs %q", earlier[0], later[0])
	}
}

func TestNanoID(t *testing.T) {
	raw := seqBytes(8192)
	ids, err := GenerateAt(Options{Kind: NanoID, Count: 50}, time.Now(), bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if len(id) != DefaultNanoLen {
			t.Fatalf("默认长度应为 %d: %q", DefaultNanoLen, id)
		}
		for i := 0; i < len(id); i++ {
			if strings.IndexByte(DefaultAlpha, id[i]) < 0 {
				t.Fatalf("NanoID 含非法字符: %q", id)
			}
		}
		if seen[id] {
			t.Fatalf("重复 NanoID: %q", id)
		}
		seen[id] = true
	}
	custom, err := GenerateAt(Options{Kind: NanoID, Count: 2, Length: 8, Alpha: "ab"}, time.Now(), bytes.NewReader(bytes.Repeat([]byte{0, 1, 2, 3}, 64)))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range custom {
		if len(id) != 8 || strings.Trim(id, "ab") != "" {
			t.Fatalf("自定义字母表结果异常: %q", id)
		}
	}
}

func TestErrors(t *testing.T) {
	if _, err := Generate(Options{Kind: "bogus", Count: 1}); err == nil {
		t.Fatal("未知类型应报错")
	}
	if _, err := Generate(Options{Kind: UUIDv7, Count: 0}); err == nil {
		t.Fatal("数量 0 应报错")
	}
	if _, err := Generate(Options{Kind: UUIDv7, Count: MaxCount + 1}); err == nil {
		t.Fatal("数量超上限应报错")
	}
	if _, err := Generate(Options{Kind: NanoID, Count: 1, Length: MaxNanoLength + 1}); err == nil {
		t.Fatal("NanoID 长度超上限应报错")
	}
	if _, err := Generate(Options{Kind: NanoID, Count: 1, Alpha: "x"}); err == nil {
		t.Fatal("字母表过短应报错")
	}
	if _, err := GenerateAt(Options{Kind: ULID, Count: 1}, time.Now(), bytes.NewReader([]byte{1, 2, 3})); err == nil {
		t.Fatal("随机源不足应报错")
	}
}
