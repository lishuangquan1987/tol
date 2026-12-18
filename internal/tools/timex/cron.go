package timex

import (
	"strconv"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// CronSchedule 是解析后的 cron 表达式（5 段：分 时 日 月 周；6 段：秒 分 时 日 月 周）。
type CronSchedule struct {
	second     uint64
	minute     uint64
	hour       uint64
	dom        uint64
	month      uint64
	dow        uint64
	domAny     bool
	dowAny     bool
	hasSeconds bool
	Source     string
}

var cronMacros = map[string]string{
	"@yearly":   "0 0 1 1 *",
	"@annually": "0 0 1 1 *",
	"@monthly":  "0 0 1 * *",
	"@weekly":   "0 0 * * 0",
	"@daily":    "0 0 * * *",
	"@midnight": "0 0 * * *",
	"@hourly":   "0 * * * *",
}

// ParseCron 解析 cron 表达式。支持 *、a、a-b、*/n、a-b/n 与用逗号分隔的组合，
// 以及 @yearly / @monthly / @weekly / @daily / @hourly 宏。
func ParseCron(expr string) (*CronSchedule, error) {
	src := strings.TrimSpace(expr)
	if src == "" {
		return nil, i18n.E("err.cron.empty")
	}
	expanded := src
	if strings.HasPrefix(src, "@") {
		m, ok := cronMacros[strings.ToLower(src)]
		if !ok {
			return nil, i18n.E("err.cron.value", 0, src)
		}
		expanded = m
	}
	fields := strings.Fields(expanded)
	if len(fields) != 5 && len(fields) != 6 {
		return nil, i18n.E("err.cron.fields", len(fields))
	}
	sch := &CronSchedule{Source: src}
	idx := 0
	if len(fields) == 6 {
		sch.hasSeconds = true
		bits, _, err := parseCronField(fields[0], 0, 59, 0)
		if err != nil {
			return nil, err
		}
		sch.second = bits
		idx = 1
	} else {
		sch.second = 1 // 仅第 0 秒
	}
	specs := []struct {
		min, max int
		dst      *uint64
		any      *bool
	}{
		{0, 59, &sch.minute, nil},
		{0, 23, &sch.hour, nil},
		{1, 31, &sch.dom, &sch.domAny},
		{1, 12, &sch.month, nil},
		{0, 7, &sch.dow, &sch.dowAny},
	}
	for i, sp := range specs {
		bits, any, err := parseCronField(fields[idx+i], sp.min, sp.max, i+1)
		if err != nil {
			return nil, err
		}
		if sp.dst == &sch.dow && bits&(1<<7) != 0 {
			bits &^= 1 << 7
			bits |= 1 // 7 也代表周日
		}
		*sp.dst = bits
		if sp.any != nil {
			*sp.any = any
		}
	}
	return sch, nil
}

func parseCronField(field string, min, max, idx int) (uint64, bool, error) {
	var bits uint64
	isAny := field == "*"
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return 0, false, i18n.E("err.cron.value", idx, field)
		}
		step := 1
		hasStep := false
		rangePart := part
		if strings.Contains(part, "/") {
			sp := strings.SplitN(part, "/", 2)
			rangePart = sp[0]
			n, err := strconv.Atoi(sp[1])
			if err != nil || n <= 0 {
				return 0, false, i18n.E("err.cron.step", idx, part)
			}
			step = n
			hasStep = true
		}
		var lo, hi int
		switch {
		case rangePart == "*":
			lo, hi = min, max
		case strings.Contains(rangePart, "-"):
			rp := strings.SplitN(rangePart, "-", 2)
			a, err1 := strconv.Atoi(rp[0])
			b, err2 := strconv.Atoi(rp[1])
			if err1 != nil || err2 != nil {
				return 0, false, i18n.E("err.cron.value", idx, part)
			}
			lo, hi = a, b
		default:
			n, err := strconv.Atoi(rangePart)
			if err != nil {
				return 0, false, i18n.E("err.cron.value", idx, part)
			}
			lo, hi = n, n
			// 标准 cron 语义：a/n 表示从 a 到最大值，每 n 一次（如 5/10 → 5,15,...,55）。
			if hasStep {
				hi = max
			}
		}
		if lo < min || hi > max || lo > hi {
			return 0, false, i18n.E("err.cron.range", idx, part)
		}
		for v := lo; v <= hi; v += step {
			bits |= 1 << uint(v)
		}
	}
	if bits == 0 {
		return 0, false, i18n.E("err.cron.value", idx, field)
	}
	return bits, isAny, nil
}

// Next 返回 from 之后（不含 from）的接下来 n 次执行时间。
func (s *CronSchedule) Next(from time.Time, n int) []time.Time {
	loc := from.Location()
	var cur time.Time
	if s.hasSeconds {
		cur = from.Truncate(time.Second).Add(time.Second)
	} else {
		cur = time.Date(from.Year(), from.Month(), from.Day(), from.Hour(), from.Minute(), 0, 0, loc).Add(time.Minute)
	}
	out := make([]time.Time, 0, n)
	limitYear := from.Year() + 100
	for attempts := 0; attempts < 3_000_000 && len(out) < n && cur.Year() <= limitYear; attempts++ {
		if s.month&(1<<uint(cur.Month())) == 0 {
			cur = time.Date(cur.Year(), cur.Month()+1, 1, 0, 0, 0, 0, loc)
			continue
		}
		if !s.dayMatch(cur) {
			cur = time.Date(cur.Year(), cur.Month(), cur.Day()+1, 0, 0, 0, 0, loc)
			continue
		}
		if s.hour&(1<<uint(cur.Hour())) == 0 {
			cur = time.Date(cur.Year(), cur.Month(), cur.Day(), cur.Hour()+1, 0, 0, 0, loc)
			continue
		}
		if s.minute&(1<<uint(cur.Minute())) == 0 {
			cur = time.Date(cur.Year(), cur.Month(), cur.Day(), cur.Hour(), cur.Minute()+1, 0, 0, loc)
			continue
		}
		if s.second&(1<<uint(cur.Second())) == 0 {
			cur = cur.Add(time.Second)
			continue
		}
		out = append(out, cur)
		if s.hasSeconds {
			cur = cur.Add(time.Second)
		} else {
			cur = time.Date(cur.Year(), cur.Month(), cur.Day(), cur.Hour(), cur.Minute()+1, 0, 0, loc)
		}
	}
	return out
}

func (s *CronSchedule) dayMatch(t time.Time) bool {
	domOK := s.dom&(1<<uint(t.Day())) != 0
	dowOK := s.dow&(1<<uint(int(t.Weekday()))) != 0
	switch {
	case s.domAny && s.dowAny:
		return true
	case s.domAny:
		return dowOK
	case s.dowAny:
		return domOK
	default:
		return domOK || dowOK
	}
}
