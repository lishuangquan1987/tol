package idgen

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestULIDLowercaseOption(t *testing.T) {
	now := time.UnixMilli(1700000000123)
	upper, err := GenerateAt(Options{Kind: ULID, Count: 5}, now, bytes.NewReader(seqBytes(4096)))
	if err != nil {
		t.Fatal(err)
	}
	lower, err := GenerateAt(Options{Kind: ULID, Count: 5, Lowercase: true}, now, bytes.NewReader(seqBytes(4096)))
	if err != nil {
		t.Fatal(err)
	}
	for i := range upper {
		if lower[i] != strings.ToLower(upper[i]) {
			t.Errorf("lowercase ULID[%d] = %q, want %q", i, lower[i], strings.ToLower(upper[i]))
		}
		if lower[i] == upper[i] {
			t.Errorf("lowercase option did not change ULID[%d]: %q", i, lower[i])
		}
		if len(lower[i]) != 26 {
			t.Errorf("lowercase ULID length = %d, want 26", len(lower[i]))
		}
	}
	// Lowercase 只影响 ULID；UUID v7 保持标准小写，NanoID 保持所选字母表。
	uuids, err := GenerateAt(Options{Kind: UUIDv7, Count: 1, Lowercase: true}, now, bytes.NewReader(seqBytes(128)))
	if err != nil || len(uuids[0]) != 36 || uuids[0] != strings.ToLower(uuids[0]) {
		t.Fatalf("UUID with Lowercase: %v %v", uuids, err)
	}
	nanos, err := GenerateAt(Options{Kind: NanoID, Count: 2, Length: 12, Lowercase: true}, now, bytes.NewReader(seqBytes(512)))
	if err != nil || len(nanos) != 2 || len(nanos[0]) != 12 || len(nanos[1]) != 12 {
		t.Fatalf("NanoID with Lowercase: %v %v", nanos, err)
	}
}
