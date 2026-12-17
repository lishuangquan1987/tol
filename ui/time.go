package ui

import (
	"fmt"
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

func (a *App) timePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title(tr("time.title"), ant.H3)
		ant.Paragraph(tr("time.desc"))

		ant.TextArea(a.timeIn,
			ant.Placeholder(tr("time.placeholder")),
			ant.TextAreaRows(6),
			ant.AriaLabel(tr("time.aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			ant.Button(tr("time.convert"), ant.Primary(), ant.OnClick(a.runTime))
			ant.Button(tr("time.now_btn"), ant.OnClick(func() {
				a.timeIn.Set(strconv.FormatInt(time.Now().Unix(), 10))
			}))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.timeIn.Set(sampleTime) }))
		})

		a.resultCard(tr("time.result_title"), a.timeOut)

		ant.Card(tr("time.snow_card"), func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				mgo.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
					ant.TextInput(a.snowIn,
						ant.Placeholder(tr("time.snow_placeholder")),
						ant.AriaLabel(tr("time.snow_aria")))
				})
				ant.Button(tr("time.snow_btn"), ant.OnClick(a.runSnow))
			})
			a.resultCard(tr("time.snow_result_title"), a.snowOut)
		})

		ant.Card(tr("time.cron_card"), func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				mgo.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
					ant.TextInput(a.cronIn,
						ant.Placeholder(tr("time.cron_placeholder")),
						ant.AriaLabel(tr("time.cron_aria")))
				})
				ant.Button(tr("time.cron_btn"), ant.OnClick(a.runCron))
			})
			a.errorAlert(a.cronErr)
			a.resultCard(tr("time.cron_result"), a.cronOut)
		})
	})
}

func (a *App) runTime() {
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
