package ui

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/mockx"
)

const mockAutoDelay = 180 * time.Millisecond

var mockFormats = []string{"json", "csv", "sql", "lines"}

func mockFormatLabel(format string) string {
	switch format {
	case "csv":
		return "CSV"
	case "sql":
		return "SQL"
	case "lines":
		return "Lines"
	}
	return "JSON"
}

func (a *App) mockPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("mock.title"), ant.H3)
		ant.Paragraph(tr("mock.desc"))

		a.section(tr("mock.card"), func() {
			field := func(labelKey string, children func()) {
				mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(28)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr(labelKey), ant.TextStrong())
					children()
				})
			}
			countField := func() {
				ant.TextInput(a.mockCount,
					ant.AriaLabel(tr("mock.count")),
					ant.OnChange(a.scheduleMock))
			}
			seedField := func() {
				ant.TextInput(a.mockSeed,
					ant.AriaLabel(tr("mock.seed")),
					ant.OnChange(a.scheduleMock))
			}
			localeField := func() {
				mgo.Dynamic(func() {
					ant.Segmented(a.mockLocale, []string{tr("mock.zh"), tr("mock.en")}, ant.OnChange(a.scheduleMock))
				})
			}
			formatField := func() {
				mgo.Dynamic(func() {
					ant.Segmented(a.mockFormat, []string{"JSON", "CSV", "SQL", "Lines"}, ant.OnChange(a.scheduleMock))
				})
			}
			if a.isMobile() {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
					field("mock.count", countField)
					field("mock.seed", seedField)
					field("mock.locale", localeField)
					field("mock.format", formatField)
				})
			} else {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
					field("mock.count", countField)
					field("mock.seed", seedField)
					field("mock.locale", localeField)
					field("mock.format", formatField)
				})
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("mock.run"), ant.Primary(), ant.OnClick(a.runMock))
				ant.Button(tr("mock.regenerate"), ant.OnClick(a.regenerateMock))
			})
			ant.Paragraph(tr("mock.auto_hint"), ant.TextSecondary())
		})

		a.errorAlert(a.mockErr)
		a.mockResultCard(t, tr)
	})
	// 首次打开：默认参数（10 条 / 种子 42 / 中文 / JSON）自动生成一次（不写历史），
	// 避免「有默认参数但没有数据」的空状态。
	if strings.TrimSpace(a.mockCount.Peek()) != "" && a.mockOut.Peek() == "" && a.mockErr.Peek() == "" {
		a.scheduleMock()
	}
}

// mockResultCard 展示结果元信息（条数 / 语言 / 格式 / 实际种子）+ 代码块 +
// 复制结果；「换一批」位于参数区。
func (a *App) mockResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		out := a.mockOut.Get()
		meta := a.mockMeta.Get()
		if strings.TrimSpace(out) == "" {
			return
		}
		a.section(tr("mock.result_title"), func() {
			if meta != "" {
				ant.Paragraph(meta, ant.TextSecondary())
			}
			a.codeBlock(a.clip(out))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("common.copy_result"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.mockOut.Peek()) }))
			})
		})
	})
}

// scheduleMock 在数量 / 种子 / 语言 / 格式变化后 180 ms 自动重新生成（不写历史）。
// 在 Web / 桌面窗口用 MyGo 引擎计时器 Context.After（与事件处理器同上下文批量
// 重建动态卡）；无窗口单元测试回退 postUI + timer。
func (a *App) scheduleMock() {
	a.mockAutoGen++
	seq := a.mockAutoGen
	run := func() {
		if seq != a.mockAutoGen {
			return
		}
		a.runMockNow(false)
	}
	if ctx := currentUIContext(); ctx != nil {
		ctx.After(mockAutoDelay, run)
		return
	}
	time.AfterFunc(mockAutoDelay, func() { a.postUI(run) })
}

// runMock 是显式入口：取消待执行自动任务并立即生成，成功时写一次历史。
func (a *App) runMock() {
	a.mockAutoGen++
	a.runMockNow(true)
}

func (a *App) runMockNow(record bool) {
	a.mockRan = true
	a.mockErr.Set("")
	defaults := mockx.DefaultOptions()
	count := defaults.Count
	if raw := strings.TrimSpace(a.mockCount.Peek()); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 1000 {
			a.failMock(a.t("mock.err_count"))
			return
		}
		count = n
	}
	seed := defaults.Seed
	if raw := strings.TrimSpace(a.mockSeed.Peek()); raw != "" {
		s, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			a.failMock(a.t("mock.err_seed"))
			return
		}
		seed = s
	}
	locale := "zh"
	if a.mockLocale.Peek() == 1 {
		locale = "en"
	}
	format := defaults.Format
	if idx := a.mockFormat.Peek(); idx >= 0 && idx < len(mockFormats) {
		format = mockFormats[idx]
	}
	out, err := mockx.Generate(mockx.Options{Count: count, Locale: locale, Seed: seed, Format: format})
	if err != nil {
		a.failMock(a.errText(err))
		return
	}
	localeLabel := a.t("mock.zh")
	if locale == "en" {
		localeLabel = a.t("mock.en")
	}
	a.mockOut.Set(out)
	a.mockMeta.Set(a.t("mock.meta", count, localeLabel, mockFormatLabel(format), seed))
	if record {
		a.pushHistory("mock", strconv.Itoa(count)+" "+locale)
	}
}

func (a *App) failMock(errText string) {
	a.mockErr.Set(errText)
	a.mockOut.Set("")
	a.mockMeta.Set("")
}

// regenerateMock 实现「换一批」：把当前种子（非法 / 空时用默认 42）加 1 并立即
// 按新种子重新生成；结果仍可复现（种子显示在输入框与结果元信息里）。
func (a *App) regenerateMock() {
	seed := mockx.DefaultOptions().Seed
	if s, err := strconv.ParseInt(strings.TrimSpace(a.mockSeed.Peek()), 10, 64); err == nil {
		seed = s
	}
	a.mockAutoGen++
	a.mockSeed.Set(strconv.FormatInt(seed+1, 10))
	a.runMockNow(true)
}
