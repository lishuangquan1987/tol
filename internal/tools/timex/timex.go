// Package timex 提供宽松的时间戳 / 日期解析与展示、雪花 ID 与 ObjectId 反解。
package timex

import (
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Unit 表示解析出的时间精度（稳定标识，展示文案走 UnitName）。
type Unit string

const (
	UnitSecond Unit = "second"
	UnitMilli  Unit = "milli"
	UnitMicro  Unit = "micro"
	UnitNano   Unit = "nano"
	UnitDate   Unit = "date"
	UnitNow    Unit = "now"
)

var unitKeys = map[Unit]string{
	UnitSecond: "time.unit.second",
	UnitMilli:  "time.unit.milli",
	UnitMicro:  "time.unit.micro",
	UnitNano:   "time.unit.nano",
	UnitDate:   "time.unit.date",
	UnitNow:    "time.unit.now",
}

// UnitName 返回精度的本地化名称。
func UnitName(u Unit, lang i18n.Lang) string {
	if k, ok := unitKeys[u]; ok {
		return i18n.T(lang, k)
	}
	return string(u)
}

// Parsed 是一次解析的结果。Local 视调用方传入的时区而定。
type Parsed struct {
	Raw  string
	Time time.Time
	Unit Unit
}

// ParseLoose 解析时间戳或日期文本：
//   - 10 位纯数字：Unix 秒；13 位：毫秒；16 位：微秒；19 位：纳秒
//   - RFC3339、2006-01-02 15:04:05、2006-01-02、15:04:05
//   - "now" 表示当前时间
func ParseLoose(s string) (time.Time, Unit, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, "", i18n.E("err.time.empty")
	}
	if strings.EqualFold(s, "now") {
		return time.Now(), UnitNow, nil
	}
	if isDigits(s) {
		return parseNumeric(s)
	}
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"15:04:05",
	}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, UnitDate, nil
		}
	}
	return time.Time{}, "", i18n.E("err.time.unrecognized", s)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func parseNumeric(s string) (time.Time, Unit, error) {
	switch len(s) {
	case 10:
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return time.Time{}, "", err
		}
		return time.Unix(n, 0), UnitSecond, nil
	case 13:
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return time.Time{}, "", err
		}
		return time.UnixMilli(n), UnitMilli, nil
	case 16:
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return time.Time{}, "", err
		}
		return time.Unix(int64(n/1e6), int64(n%1e6)*1e3), UnitMicro, nil
	case 19:
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return time.Time{}, "", err
		}
		return time.Unix(int64(n/1e9), int64(n%1e9)), UnitNano, nil
	default:
		return time.Time{}, "", i18n.E("err.time.digits", len(s))
	}
}

// Describe 把时间格式化为「UTC ｜ 本地」两栏文本。
func Describe(t time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.Local
	}
	return t.UTC().Format("2006-01-02 15:04:05") + " UTC ｜ " + t.In(loc).Format("2006-01-02 15:04:05 MST")
}

// ConvertLine 解析一行并返回展示文本；单行失败不影响其它行。
func ConvertLine(s string, loc *time.Location) (Parsed, error) {
	t, u, err := ParseLoose(s)
	if err != nil {
		return Parsed{Raw: s}, err
	}
	return Parsed{Raw: strings.TrimSpace(s), Time: t, Unit: u}, nil
}

// ConvertLines 批量转换多行文本，返回每一行的结果与错误（错误行为原始内容 + 提示）。
// lang 决定单位、相对时间与错误文案的语言。
func ConvertLines(input string, loc *time.Location, lang i18n.Lang) []string {
	lines := strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		p, err := ConvertLine(line, loc)
		if err != nil {
			out = append(out, line+"  →  "+i18n.FormatError(lang, err))
			continue
		}
		out = append(out, p.Raw+"  →  【"+UnitName(p.Unit, lang)+"】"+Describe(p.Time, loc)+"  ｜  "+TimeAgo(p.Time, lang))
	}
	return out
}

// TimeAgo 返回相对当前时间的粗略描述。
func TimeAgo(t time.Time, lang i18n.Lang) string {
	d := time.Since(t)
	after := false
	if d < 0 {
		after = true
		d = -d
	}
	pick := func(beforeKey, afterKey string, n int) string {
		if after {
			return i18n.T(lang, afterKey, n)
		}
		return i18n.T(lang, beforeKey, n)
	}
	switch {
	case d < time.Minute:
		return pick("time.ago.sec.before", "time.ago.sec.after", int(d.Seconds()))
	case d < time.Hour:
		return pick("time.ago.min.before", "time.ago.min.after", int(d.Minutes()))
	case d < 24*time.Hour:
		return pick("time.ago.hour.before", "time.ago.hour.after", int(d.Hours()))
	default:
		return pick("time.ago.day.before", "time.ago.day.after", int(d.Hours()/24))
	}
}

// Format 把时间按指定布局格式化（供 UI 直接调用）。
func Format(t time.Time, layout string, loc *time.Location) string {
	if loc == nil {
		loc = time.Local
	}
	if layout == "" {
		layout = "2006-01-02 15:04:05"
	}
	return t.In(loc).Format(layout)
}

// ---------------------------------------------------------------- 雪花 ID

// SnowflakeOptions 描述雪花 ID 的位分配。零值按常见约定：
// 41 位毫秒时间戳 + 10 位机器号 + 12 位序列号，epoch = Twitter 起始时间。
type SnowflakeOptions struct {
	EpochMS    int64
	WorkerBits uint
	SeqBits    uint
}

// DefaultSnowflake 返回常见默认参数。
func DefaultSnowflake() SnowflakeOptions {
	return SnowflakeOptions{EpochMS: 1288834974657, WorkerBits: 10, SeqBits: 12}
}

// SnowflakeInfo 是雪花 ID 反解结果。
type SnowflakeInfo struct {
	Time    time.Time
	Millis  int64
	Machine int64
	Seq     int64
}

// DecodeSnowflake 反解雪花 ID。id 为 64 位整数文本或数字。
func DecodeSnowflake(id uint64, opt SnowflakeOptions) SnowflakeInfo {
	if opt.SeqBits == 0 && opt.WorkerBits == 0 {
		opt = DefaultSnowflake()
	}
	seqMask := uint64(1)<<opt.SeqBits - 1
	workerMask := uint64(1)<<opt.WorkerBits - 1
	seq := int64(id & seqMask)
	machine := int64((id >> opt.SeqBits) & workerMask)
	ms := int64(id>>(opt.SeqBits+opt.WorkerBits)) + opt.EpochMS
	return SnowflakeInfo{Time: time.UnixMilli(ms), Millis: ms, Machine: machine, Seq: seq}
}

// DecodeObjectID 反解 MongoDB ObjectId（24 位十六进制）：前 4 字节是秒级时间戳。
func DecodeObjectID(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if len(s) != 24 {
		return time.Time{}, i18n.E("err.time.objectid_len", len(s))
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return time.Time{}, i18n.E("err.time.objectid_hex", err)
	}
	sec := int64(b[0])<<24 | int64(b[1])<<16 | int64(b[2])<<8 | int64(b[3])
	return time.Unix(sec, 0), nil
}
