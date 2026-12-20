package ui

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/timex"
)

const sampleTime = "1700028800\n1700028800000\n2023-11-15 06:13:20\nnow"

const (
	timeAutoDelay    = 200 * time.Millisecond
	timeAutoMaxBytes = 256 << 10
)

// timeQuickField 是「一键复制」卡片中的一行。LabelKey 对应 i18n 文案，
// Value 是可直接复制的标准格式数据（不随界面语言变化）。
type timeQuickField struct {
	LabelKey string
	Value    string
}

func (a *App) timePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("time.title"), ant.H3)
		ant.Paragraph(tr("time.desc"))

		textArea(a.timeIn,
			ant.Placeholder(tr("time.placeholder")),
			ant.TextAreaRows(6),
			ant.AriaLabel(tr("time.aria")),
			ant.OnChange(a.scheduleTime))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			ant.Button(tr("time.convert"), ant.Primary(), ant.OnClick(a.runTimeAll))
			ant.Button(tr("time.now_btn"), ant.OnClick(func() {
				a.timeIn.Set(strconv.FormatInt(time.Now().Unix(), 10))
				a.runTimeAll()
			}))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.timeIn.Set(sampleTime)
				a.runTimeAll()
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearTime))
		})
		ant.Paragraph(tr("time.live_hint", timeAutoMaxBytes/1024), ant.TextSecondary())
		mgo.Dynamic(func() {
			if a.timeAutoPaused.Get() {
				ant.Alert(tr("time.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("time.live_paused_desc", timeAutoMaxBytes/1024)))
			}
		})

		a.resultCard(tr("time.result_title"), a.timeOut)
		a.timeQuickCopyCard(t, tr, lang)

		ant.Card(tr("time.zone_card"), func() {
			ant.Paragraph(tr("time.zone_hint"), ant.TextSecondary())
			zones := timex.Zones()
			a.inlineFieldRow(t, func() {
				items := make([]ant.SelectItem[int], 0, len(zones))
				for i, z := range zones {
					items = append(items, ant.SelectItem[int]{Label: tr(z.NameKey), Value: i})
				}
				ant.SelectOf(a.timeZone, items, ant.AriaLabel(tr("time.zone_aria")), ant.OnChange(a.runTimeZones))
			}, func() {
				ant.Button(tr("time.zone_btn"), ant.Primary(), ant.OnClick(a.runTimeZones))
			})
			a.resultCard(tr("time.zone_result"), a.timeZoneOut)
		})

		ant.Card(tr("time.snow_card"), func() {
			a.inlineFieldRow(t, func() {
				ant.TextInput(a.snowIn,
					ant.Placeholder(tr("time.snow_placeholder")),
					ant.AriaLabel(tr("time.snow_aria")),
					ant.OnChange(a.scheduleSnow))
			}, func() {
				ant.Button(tr("time.snow_btn"), ant.OnClick(a.runSnow))
				ant.Button(tr("time.snow_gen"), ant.OnClick(a.genSnow))
			})
			a.resultCard(tr("time.snow_result_title"), a.snowOut)
		})

		ant.Card(tr("time.cron_card"), func() {
			a.inlineFieldRow(t, func() {
				ant.TextInput(a.cronIn,
					ant.Placeholder(tr("time.cron_placeholder")),
					ant.AriaLabel(tr("time.cron_aria")),
					ant.OnChange(a.scheduleCron))
			}, func() {
				ant.Button(tr("time.cron_btn"), ant.OnClick(a.runCron))
			})
			a.errorAlert(a.cronErr)
			a.resultCard(tr("time.cron_result"), a.cronOut)
		})

		ant.Card(tr("time.date_card"), func() {
			fieldStyle := s.Grow(1)
			if a.isMobile() {
				fieldStyle = s.Width(s.Fill)
			}
			field := func(labelKey string, sig *mgo.Signal[string], ph string) {
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr(labelKey), ant.TextStrong())
					ant.TextInput(sig, ant.Placeholder(ph), ant.AriaLabel(tr(labelKey)), ant.OnChange(a.scheduleDate))
				})
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
				field("time.date_start", a.dateA, "2024-01-01")
				field("time.date_end", a.dateB, "2024-12-31")
				field("time.date_offset", a.dateOffset, "30")
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("time.date_btn"), ant.Primary(), ant.OnClick(a.runDate))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.dateA.Set("2024-01-01")
					a.dateB.Set("2024-12-31")
					a.dateOffset.Set("30")
					a.runDate()
				}))
			})
			a.errorAlert(a.dateErr)
			a.resultCard(tr("time.date_result"), a.dateOut)
		})
	})
}

// scheduleTimeRun 延迟执行某个时间工具的自动重算；各输入使用独立 generation，
// 连续输入只执行最后一次，互不取消对方的待执行任务。自动执行不写历史。
func (a *App) scheduleTimeRun(gen *int, fn func()) {
	*gen++
	seq := *gen
	a.deferAuto(timeAutoDelay, seq, gen, func() {
		oldSuppress := a.suppressHis
		a.suppressHis = true
		fn()
		a.suppressHis = oldSuppress
	})
}

func (a *App) scheduleTime() {
	if len(a.timeIn.Peek()) > timeAutoMaxBytes {
		a.timeAutoGen++
		a.timeOut.Set("")
		a.timeZoneOut.Set("")
		a.timeAutoPaused.Set(true)
		return
	}
	a.timeAutoPaused.Set(false)
	a.scheduleTimeRun(&a.timeAutoGen, a.runTimeAll)
}

func (a *App) scheduleSnow() { a.scheduleTimeRun(&a.snowAutoGen, a.runSnow) }

func (a *App) scheduleCron() { a.scheduleTimeRun(&a.cronAutoGen, a.runCron) }

func (a *App) scheduleDate() { a.scheduleTimeRun(&a.dateAutoGen, a.runDate) }

// runTimeAll 同时刷新主换算结果与已经开启的多时区结果；时区刷新不重复写历史。
func (a *App) runTimeAll() {
	a.runTime()
	if a.timeZonesOn.Peek() || a.timeZoneOut.Peek() != "" {
		oldSuppress := a.suppressHis
		a.suppressHis = true
		a.runTimeZones()
		a.suppressHis = oldSuppress
	}
}

// clearTime 清空主输入与时间 / 时区结果，并取消尚未触发的自动换算。
func (a *App) clearTime() {
	a.timeAutoGen++
	a.timeIn.Set("")
	a.timeOut.Set("")
	a.timeZoneOut.Set("")
	a.timeZonesOn.Set(false)
	a.timeAutoPaused.Set(false)
}

// timeFirstValidInput 返回输入中的第一条有效时间（跳过空行与无法识别的行）。
func timeFirstValidInput(input string) (raw string, tm time.Time, unit timex.Unit, ok bool) {
	for _, line := range strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n") {
		raw = strings.TrimSpace(line)
		if raw == "" {
			continue
		}
		parsed, parsedUnit, err := timex.ParseLoose(raw)
		if err == nil {
			return raw, parsed, parsedUnit, true
		}
	}
	return "", time.Time{}, "", false
}

// timeQuickFields 返回第一行有效时间的不同表示，供逐项一键复制。
func timeQuickFields(tm time.Time) []timeQuickField {
	return []timeQuickField{
		{LabelKey: "time.quick_seconds", Value: strconv.FormatInt(tm.Unix(), 10)},
		{LabelKey: "time.quick_milliseconds", Value: strconv.FormatInt(tm.UnixMilli(), 10)},
		{LabelKey: "time.quick_microseconds", Value: strconv.FormatInt(tm.UnixMicro(), 10)},
		{LabelKey: "time.quick_nanoseconds", Value: timeUnixNanoString(tm)},
		{LabelKey: "time.quick_utc", Value: tm.UTC().Format("2006-01-02 15:04:05 UTC")},
		{LabelKey: "time.quick_local", Value: tm.In(time.Local).Format("2006-01-02 15:04:05 MST")},
		{LabelKey: "time.quick_iso", Value: tm.UTC().Format(time.RFC3339Nano)},
	}
}

// timeUnixNanoString 用大整数计算纳秒时间戳，避免 time.UnixNano 在 2262 年
// 之后 / 1678 年之前溢出；负时间也按 floor(秒) + 非负纳秒正确换算。
func timeUnixNanoString(tm time.Time) string {
	n := new(big.Int).Mul(big.NewInt(tm.Unix()), big.NewInt(1_000_000_000))
	n.Add(n, big.NewInt(int64(tm.Nanosecond())))
	return n.String()
}

// timeQuickCopyCard 对第一行有效时间给出逐格式复制按钮。
func (a *App) timeQuickCopyCard(theme *mgo.Theme, tr func(string, ...any) string, lang i18n.Lang) {
	mgo.Dynamic(func() {
		input := a.timeIn.Get()
		if len(input) > timeAutoMaxBytes {
			return
		}
		raw, tm, unit, ok := timeFirstValidInput(input)
		if !ok {
			return
		}
		ant.Card(tr("time.quick_title"), func() {
			ant.Paragraph(tr("time.quick_hint", raw, timex.UnitName(unit, lang)), ant.TextSecondary())
			for _, field := range timeQuickFields(tm) {
				field := field
				mgo.Row().Style(s.Width(s.Fill), s.Gap(theme.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
					mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ant.Paragraph(tr(field.LabelKey), ant.TextSecondary())
						ant.Paragraph(field.Value, ant.TextStrong())
					})
					ant.Button(tr("common.copy"), ant.Size(ant.Small), ant.ButtonText(),
						ant.AriaLabel(tr("time.quick_copy_aria", tr(field.LabelKey))),
						ant.OnClick(func() { a.copyText(field.Value) }))
				})
			}
		})
	})
}

// runTimeZones 把输入的时间（复用上方输入框）同时按 UTC、本地与所选时区列出。
func (a *App) runTimeZones() {
	a.timeZonesOn.Set(true)
	a.timeAutoPaused.Set(false)
	in := strings.TrimSpace(a.timeIn.Peek())
	if in == "" {
		a.timeZoneOut.Set("")
		return
	}
	zones := timex.Zones()
	idx := a.timeZone.Peek()
	if idx < 0 || idx >= len(zones) {
		idx = 0
	}
	z := zones[idx]
	loc, ok := timex.LoadZone(z.ID)
	var b strings.Builder
	for _, raw := range strings.Split(strings.ReplaceAll(in, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		parsed, _, err := timex.ParseLoose(line)
		if err != nil {
			fmt.Fprintf(&b, "%s  →  %s\n", line, a.errText(err))
			continue
		}
		fmt.Fprintf(&b, "%s\n", line)
		fmt.Fprintf(&b, "  UTC ｜ %s\n", parsed.UTC().Format("2006-01-02 15:04:05"))
		fmt.Fprintf(&b, "  %s ｜ %s\n", a.t("time.zone_local", timex.LocalZoneID()), parsed.In(time.Local).Format("2006-01-02 15:04:05 MST"))
		if ok {
			fmt.Fprintf(&b, "  %s ｜ %s\n", a.t(z.NameKey), parsed.In(loc).Format("2006-01-02 15:04:05 MST"))
		}
	}
	a.timeZoneOut.Set(strings.TrimRight(b.String(), "\n"))
	a.pushHistory("time", in)
}

func (a *App) runTime() {
	a.timeAutoPaused.Set(false)
	in := strings.TrimSpace(a.timeIn.Peek())
	if in == "" {
		a.timeOut.Set("")
		return
	}
	lines := timex.ConvertLines(in, time.Local, a.lang.Peek())
	a.timeOut.Set(strings.Join(lines, "\n"))
	a.pushHistory("time", in)
}

func (a *App) runSnow() {
	s := strings.TrimSpace(a.snowIn.Peek())
	if s == "" {
		a.snowOut.Set("")
		return
	}
	var b strings.Builder
	if v, err := strconv.ParseUint(s, 10, 64); err == nil && s != "" {
		opt := timex.DefaultSnowflake()
		info := timex.DecodeSnowflake(v, opt)
		fmt.Fprintf(&b, "%s\n", a.t("time.snow_header", opt.EpochMS))
		fmt.Fprintf(&b, "%s\n", a.t("time.snow_time", timex.Describe(info.Time, time.Local)))
		fmt.Fprintf(&b, "%s\n", a.t("time.snow_millis_seq", info.Millis, info.Machine, info.Seq))
	}
	if ts, err := timex.DecodeObjectID(s); err == nil {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s\n", a.t("time.objectid_header", timex.Describe(ts, time.Local)))
	}
	if b.Len() == 0 {
		a.snowOut.Set(a.t("time.not_recognized"))
		return
	}
	a.snowOut.Set(strings.TrimRight(b.String(), "\n"))
	a.pushHistory("time", s)
}

func (a *App) runCron() {
	expr := strings.TrimSpace(a.cronIn.Peek())
	a.cronErr.Set("")
	if expr == "" {
		a.cronOut.Set("")
		return
	}
	sch, err := timex.ParseCron(expr)
	if err != nil {
		a.cronErr.Set(a.errText(err))
		a.cronOut.Set("")
		return
	}
	runs := sch.Next(time.Now(), 5)
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", a.t("time.cron_header", 5, sch.Source))
	if len(runs) == 0 {
		b.WriteString(a.t("time.cron_none") + "\n")
	}
	for _, r := range runs {
		fmt.Fprintf(&b, "%s  ｜  %s\n", r.In(time.Local).Format("2006-01-02 15:04:05 MST"), timex.TimeAgo(r, a.lang.Peek()))
	}
	a.cronOut.Set(strings.TrimRight(b.String(), "\n"))
	a.pushHistory("time", expr)
}

func (a *App) genSnow() {
	now := time.Now()
	id, err := timex.EncodeSnowflake(now, 1, int64(now.UnixNano()&0xfff), timex.DefaultSnowflake())
	if err != nil {
		a.snowOut.Set(a.errText(err))
		return
	}
	a.snowIn.Set(strconv.FormatUint(id, 10))
	a.runSnow()
}

func (a *App) runDate() {
	a.dateErr.Set("")
	a.dateOut.Set("")
	lang := a.lang.Peek()
	tr := a.t
	startRaw := strings.TrimSpace(a.dateA.Peek())
	if startRaw == "" {
		a.dateOut.Set("")
		return
	}
	start, err := timex.ParseDate(startRaw, time.Local)
	if err != nil {
		a.dateErr.Set(a.errText(err))
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", tr("time.date_line", tr("time.date_start"), start.Format("2006-01-02"), timex.WeekdayName(start.Weekday(), lang)))
	if endRaw := strings.TrimSpace(a.dateB.Peek()); endRaw != "" {
		end, err := timex.ParseDate(endRaw, time.Local)
		if err != nil {
			a.dateErr.Set(a.errText(err))
			return
		}
		fmt.Fprintf(&b, "%s\n", tr("time.date_line", tr("time.date_end"), end.Format("2006-01-02"), timex.WeekdayName(end.Weekday(), lang)))
		fmt.Fprintf(&b, "%s\n", tr("time.date_diff", timex.DateDiffDays(start, end, time.Local)))
	}
	if offRaw := strings.TrimSpace(a.dateOffset.Peek()); offRaw != "" {
		off, err := strconv.Atoi(offRaw)
		if err != nil {
			a.dateErr.Set(tr("err.time.offset", offRaw))
			return
		}
		target := start.AddDate(0, 0, off)
		fmt.Fprintf(&b, "%s\n", tr("time.date_offset_line", off, target.Format("2006-01-02"), timex.WeekdayName(target.Weekday(), lang)))
	}
	a.dateOut.Set(strings.TrimRight(b.String(), "\n"))
	a.pushHistory("time", startRaw)
}
