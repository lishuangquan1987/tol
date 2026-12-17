// Package timex 提供宽松的时间戳 / 日期解析与展示、雪花 ID 与 ObjectId 反解。
package timex

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Unit 表示解析出的时间精度。
type Unit string

const (
	UnitSecond Unit = "秒"
	UnitMilli  Unit = "毫秒"
	UnitMicro  Unit = "微秒"
	UnitNano   Unit = "纳秒"
	UnitDate   Unit = "日期文本"
	UnitNow    Unit = "当前时间"
)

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
		return time.Time{}, "", errors.New("输入为空")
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
	return time.Time{}, "", fmt.Errorf("无法识别的时间：%q", s)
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
		return time.Time{}, "", fmt.Errorf("纯数字时间戳位数不支持：%d 位（支持 10 / 13 / 16 / 19 位，若为雪花 ID 请用下方解析）", len(s))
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
func ConvertLines(input string, loc *time.Location) []string {
	lines := strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		p, err := ConvertLine(line, loc)
		if err != nil {
			out = append(out, line+"  →  "+(err.Error()))
			continue
		}
		out = append(out, p.Raw+"  →  【"+string(p.Unit)+"】"+Describe(p.Time, loc)+"  ｜  "+timeAgo(p.Time))
	}
	return out
}

// timeAgo 返回相对当前时间的粗略描述。
func timeAgo(t time.Time) string {
	d := time.Since(t)
	sign := "前"
	if d < 0 {
		sign = "后"
		d = -d
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d 秒%s", int(d.Seconds()), sign)
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟%s", int(d.Minutes()), sign)
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时%s", int(d.Hours()), sign)
	default:
		return fmt.Sprintf("%d 天%s", int(d.Hours()/24), sign)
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
		return time.Time{}, fmt.Errorf("ObjectId 应为 24 位十六进制，实际 %d 位", len(s))
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return time.Time{}, fmt.Errorf("不是合法的十六进制：%w", err)
	}
	sec := int64(b[0])<<24 | int64(b[1])<<16 | int64(b[2])<<8 | int64(b[3])
	return time.Unix(sec, 0), nil
}
