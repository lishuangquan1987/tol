package timex

import (
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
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
	out := ConvertLines("1700028800\n\nbad-time\n1700028800000", time.UTC, i18n.ZhHans)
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

func TestCronNext(t *testing.T) {
	sch, err := ParseCron("*/15 9-18 * * 1-5")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2024, 1, 5, 8, 50, 0, 0, time.UTC) // 周五
	got := sch.Next(from, 5)
	want := []string{
		"2024-01-05 09:00:00",
		"2024-01-05 09:15:00",
		"2024-01-05 09:30:00",
		"2024-01-05 09:45:00",
		"2024-01-05 10:00:00",
	}
	if len(got) != 5 {
		t.Fatalf("got %d", len(got))
	}
	for i, w := range want {
		if s := got[i].Format("2006-01-02 15:04:05"); s != w {
			t.Errorf("[%d] got %s want %s", i, s, w)
		}
	}

	if s, err := ParseCron("@daily"); err != nil || len(s.Next(from, 1)) != 1 {
		t.Fatalf("@daily failed: %v", err)
	} else if got := s.Next(from, 1)[0].Format("2006-01-02 15:04:05"); got != "2024-01-06 00:00:00" {
		t.Fatalf("@daily got %s", got)
	}

	if s, err := ParseCron("30 15 10 * * *"); err != nil {
		t.Fatal(err)
	} else if got := s.Next(from, 1)[0].Format("2006-01-02 15:04:05"); got != "2024-01-05 10:15:30" {
		t.Fatalf("6-field got %s", got)
	}

	for _, bad := range []string{"", "* * *", "60 * * * *", "*/0 * * * *", "@nope"} {
		if _, err := ParseCron(bad); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestParseTimeOnly(t *testing.T) {
	tm, unit, err := ParseLoose("15:04:05")
	if err != nil {
		t.Fatal(err)
	}
	if unit != UnitDate {
		t.Fatalf("unit=%s", unit)
	}
	now := time.Now()
	if tm.Year() != now.Year() || tm.Month() != now.Month() || tm.Day() != now.Day() ||
		tm.Hour() != 15 || tm.Minute() != 4 || tm.Second() != 5 {
		t.Fatalf("got %v", tm)
	}
}

func TestCronStepAndImpossible(t *testing.T) {
	sch, err := ParseCron("5/10 * * * *")
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	runs := sch.Next(base, 3)
	if len(runs) != 3 || runs[0].Minute() != 5 || runs[1].Minute() != 15 || runs[2].Minute() != 25 {
		t.Fatalf("runs=%v", runs)
	}
	impossible, err := ParseCron("0 0 31 2 *")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if got := impossible.Next(base, 5); len(got) != 0 {
		t.Fatalf("expected no runs, got %v", got)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("impossible cron took %v", d)
	}
}

func TestDateAndSnowflakeEncode(t *testing.T) {
	a, err := ParseDate("2024-01-01", time.Local)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseDate("2024/01/10", time.Local)
	if err != nil {
		t.Fatal(err)
	}
	if d := DateDiffDays(a, b, time.Local); d != 9 {
		t.Fatalf("days=%d", d)
	}
	if _, err := ParseDate("bad", time.Local); err == nil {
		t.Fatal("bad date should error")
	}
	opt := DefaultSnowflake()
	now := time.Now().Truncate(time.Millisecond)
	id, err := EncodeSnowflake(now, 5, 7, opt)
	if err != nil {
		t.Fatal(err)
	}
	info := DecodeSnowflake(id, opt)
	if !info.Time.Truncate(time.Millisecond).Equal(now) || info.Machine != 5 || info.Seq != 7 {
		t.Fatalf("info=%+v", info)
	}
	if _, err := EncodeSnowflake(now, 9999, 0, opt); err == nil {
		t.Fatal("out of range machine should error")
	}
}
