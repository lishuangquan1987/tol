package timex

import (
	"strings"
	"testing"
	"time"
)

func TestParseNumericUnits(t *testing.T) {
	base := time.Date(2023, 11, 15, 6, 13, 20, 0, time.UTC)
	cases := []struct {
		in   string
		unit Unit
	}{
		{"1700028800", UnitSecond},        // 2023-11-15 06:13:20 UTC
		{"1700028800000", UnitMilli},      // 毫秒
		{"1700028800000000", UnitMicro},   // 微秒
		{"1700028800000000000", UnitNano}, // 纳秒
	}
	for _, c := range cases {
		got, u, err := ParseLoose(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		if u != c.unit {
			t.Fatalf("%s: unit=%s want %s", c.in, u, c.unit)
		}
		if !got.UTC().Equal(base) {
			t.Fatalf("%s: got %s want %s", c.in, got.UTC(), base)
		}
	}
}

func TestParseText(t *testing.T) {
	for _, s := range []string{"2023-11-15 06:13:20", "2023-11-15T06:13:20", "2023-11-15 06:13:20Z"} {
		if _, _, err := ParseLoose(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	if _, _, err := ParseLoose("not a time"); err == nil {
		t.Fatal("应报错")
	}
	if _, _, err := ParseLoose("12345"); err == nil {
		t.Fatal("位数不支持应报错")
	}
}

func TestConvertLines(t *testing.T) {
	out := ConvertLines("1700028800\n\nbad-time\n1700028800000", time.UTC)
	if len(out) != 3 {
		t.Fatalf("got %d lines: %q", len(out), out)
	}
	if !strings.Contains(out[0], "2023-11-15 06:13:20") {
		t.Fatalf("line0: %s", out[0])
	}
	if !strings.Contains(out[2], "毫秒") {
		t.Fatalf("line2: %s", out[2])
	}
}

func TestSnowflake(t *testing.T) {
	// 构造一个 ID：时间 1700000000000ms，机器 3，序列 7
	opt := DefaultSnowflake()
	ms := int64(1700000000000)
	id := uint64(ms-opt.EpochMS)<<(opt.WorkerBits+opt.SeqBits) | uint64(3)<<opt.SeqBits | uint64(7)
	info := DecodeSnowflake(id, opt)
	if info.Millis != ms {
		t.Fatalf("millis=%d", info.Millis)
	}
	if info.Machine != 3 || info.Seq != 7 {
		t.Fatalf("machine=%d seq=%d", info.Machine, info.Seq)
	}
}

func TestObjectID(t *testing.T) {
	ts, err := DecodeObjectID("65545e200000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if ts.UTC().Year() < 2020 {
		t.Fatalf("wrong time: %s", ts)
	}
	if _, err := DecodeObjectID("xyz"); err == nil {
		t.Fatal("非法输入应报错")
	}
}
