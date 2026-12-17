package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/tools/timex"
)

const sampleTime = "1700028800\n1700028800000\n2023-11-15 06:13:20\nnow"

func (a *App) timePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title("时间戳", ant.H3)
		ant.Paragraph("每行一条：10 / 13 / 16 / 19 位 Unix 时间戳（秒 / 毫秒 / 微秒 / 纳秒）、日期文本或 now；一次转换多行。")

		ant.TextArea(a.timeIn,
			ant.Placeholder("1700000000"),
			ant.TextAreaRows(6),
			ant.AriaLabel("时间输入"))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			ant.Button("转换全部", ant.Primary(), ant.OnClick(a.runTime))
			ant.Button("填入当前时间戳", ant.OnClick(func() {
				a.timeIn.Set(strconv.FormatInt(time.Now().Unix(), 10))
			}))
			ant.Button("填入示例", ant.ButtonText(), ant.OnClick(func() { a.timeIn.Set(sampleTime) }))
		})

		resultCard("转换结果", a.timeOut)

		ant.Card("雪花 ID / ObjectId 反解", func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				mgo.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
					ant.TextInput(a.snowIn,
						ant.Placeholder("64 位雪花 ID 或 24 位十六进制 ObjectId"),
						ant.AriaLabel("雪花 ID 或 ObjectId"))
				})
				ant.Button("反解", ant.OnClick(a.runSnow))
			})
			resultCard("反解结果", a.snowOut)
		})
	})
}

func (a *App) runTime() {
	in := strings.TrimSpace(a.timeIn.Peek())
	if in == "" {
		a.timeOut.Set("")
		return
	}
	lines := timex.ConvertLines(in, time.Local)
	a.timeOut.Set(strings.Join(lines, "\n"))
}

func (a *App) runSnow() {
	s := strings.TrimSpace(a.snowIn.Peek())
	var b strings.Builder
	if v, err := strconv.ParseUint(s, 10, 64); err == nil && s != "" {
		opt := timex.DefaultSnowflake()
		info := timex.DecodeSnowflake(v, opt)
		fmt.Fprintf(&b, "按雪花 ID 反解（41 位毫秒 + 10 位机器 + 12 位序列，epoch = %d）：\n", opt.EpochMS)
		fmt.Fprintf(&b, "时间：%s\n", timex.Describe(info.Time, time.Local))
		fmt.Fprintf(&b, "毫秒时间戳：%d\n机器号：%d\n序列号：%d\n", info.Millis, info.Machine, info.Seq)
	}
	if t, err := timex.DecodeObjectID(s); err == nil {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "按 MongoDB ObjectId 反解：\n时间：%s\n", timex.Describe(t, time.Local))
	}
	if b.Len() == 0 {
		a.snowOut.Set("既不是雪花 ID（纯数字），也不是 24 位十六进制 ObjectId。")
		return
	}
	a.snowOut.Set(strings.TrimRight(b.String(), "\n"))
}
