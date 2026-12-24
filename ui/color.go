package ui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/colorx"
)

const (
	colorAutoDelay    = 140 * time.Millisecond
	colorAutoMaxBytes = 256 << 10
)

type colorRow struct {
	NameKey string
	Value   string
}

type colorContrastRow struct {
	NameKey string
	Ratio   string
	Level   colorx.ContrastLevel
}

func colorContrastLevelKey(level colorx.ContrastLevel) string {
	switch level {
	case colorx.ContrastAAA:
		return "color.wcag_aaa"
	case colorx.ContrastAA:
		return "color.wcag_aa"
	case colorx.ContrastAALarge:
		return "color.wcag_aa_large"
	default:
		return "color.wcag_fail"
	}
}

func colorContrastTag(level colorx.ContrastLevel) ant.TagOption {
	switch level {
	case colorx.ContrastAAA, colorx.ContrastAA:
		return ant.TagSuccess()
	case colorx.ContrastAALarge:
		return ant.TagWarning()
	default:
		return ant.TagError()
	}
}

func (a *App) colorPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("color.title"), ant.H3)
		ant.Paragraph(tr("color.desc"))

		mgo.Dynamic(func() {
			v := strings.TrimSpace(a.colorIn.Get())
			if v == "" {
				// 清空后不再画一整条无文字、无意义的灰色占位块；用一句可读提示说明
				// 颜色预览的位置。非法输入由下方 errorAlert 说明，不画误导性的灰块。
				hintParagraph(tr("color.empty_hint"), ant.TextSecondary())
				return
			}
			if c, err := colorx.Parse(v); err == nil {
				mgo.Box().Style(
					s.Width(s.Fill), s.Height(t.Space(18)),
					s.Background(s.RGB(c.R, c.G, c.B)),
					s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong), s.Radius(8),
				)
			}
		})

		a.inlineFieldRow(t, func() {
			mainTextInput(a.colorIn, "#2563eb / rgb(37, 99, 235) / hsl(221, 83%, 53%) / hsv(…) / cmyk(…)", tr("color.input_aria"), a.scheduleColor)
		}, func() {
			primary := func() {
				ant.Button(tr("color.convert"), ant.Primary(), ant.OnClick(func() { a.runColor(true) }))
				ant.Button(tr("color.random"), ant.OnClick(a.randomColor))
			}
			secondary := func() {
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.colorIn.Set("#2563eb")
					a.runColor(true)
				}))
				ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearColor))
			}
			if a.isMobile() {
				// 手机端主操作与示例 / 清空分两行，示例与清空作为一组靠右，英文不再把
				// Clear 单独留成一行的行首按钮。
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(primary)
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Justify(s.End), s.Align(s.Center)).Children(secondary)
				})
				return
			}
			primary()
			secondary()
		})

		mgo.Dynamic(func() {
			if a.colorAutoPaused.Get() {
				liveAlert(tr("color.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("color.live_paused_desc", colorAutoMaxBytes/1024)))
			}
		})

		a.errorAlert(a.colorErr)
		a.colorResultCard(t, tr)
		a.colorContrastCard(t, tr)
	})
	// 首次打开时默认 #2563eb：若尚无结果则自动解析一次（不写历史）。
	if strings.TrimSpace(a.colorIn.Peek()) != "" && a.colorOut.Peek() == "" && a.colorErr.Peek() == "" {
		a.scheduleColor()
	}
}

func (a *App) colorCopyButton(value, label string, tr func(string, ...any) string) {
	ant.Tooltip(tr("common.copy"), func() {
		a.copyFieldButton(
			ant.AriaLabel(tr("color.copy_field_aria", label)),
			ant.OnClick(func() { a.copyText(value) }))
	})
}

// colorResultRow：桌面标签定宽同排，手机标签 + 复制在上、值下一行。
func (a *App) colorResultRow(t *mgo.Theme, tr func(string, ...any) string, nameKey, value string) {
	label := tr(nameKey)
	if a.isMobile() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				ant.Paragraph(label, ant.TextStrong())
				mgo.Box().Style(s.Grow(1))
				a.colorCopyButton(value, label, tr)
			})
			ant.Paragraph(value)
		})
		return
	}
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
		mgo.Box().Style(s.Width(t.Space(28)), s.NoShrink(true)).Children(func() {
			ant.Paragraph(label, ant.TextStrong())
		})
		mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ant.Paragraph(value)
		})
		a.colorCopyButton(value, label, tr)
	})
}

// colorResultCard 展示 HEX / RGB / HSL / HSV / CMYK 五行结构化结果，逐项可复制；
// 底部「复制全部文本」继续使用旧版多行报告（colorOut）兼容。
func (a *App) colorResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		ptr := a.colorRows.Get()
		if ptr == nil || len(*ptr) == 0 {
			return
		}
		rows := *ptr
		a.section(tr("color.result"), func() {
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
				for _, row := range rows {
					row := row
					a.colorResultRow(t, tr, row.NameKey, row.Value)
				}
			})
			a.linkButton(tr("color.copy_all"), func() { a.copyText(a.colorOut.Peek()) })
		})
	})
}

func (a *App) colorContrastRowView(t *mgo.Theme, tr func(string, ...any) string, row colorContrastRow) {
	label := tr(row.NameKey)
	ratio := row.Ratio
	badge := func() {
		ant.Tag(tr(colorContrastLevelKey(row.Level)), colorContrastTag(row.Level))
	}
	if a.isMobile() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			ant.Paragraph(label, ant.TextStrong())
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ant.Paragraph(ratio, ant.TextStrong())
				badge()
			})
		})
		return
	}
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
		mgo.Box().Style(s.Grow(1)).Children(func() {
			ant.Paragraph(label, ant.TextStrong())
		})
		ant.Paragraph(ratio, ant.TextStrong())
		badge()
	})
}

// colorContrastCard 额外给出当前颜色相对纯白 / 纯黑背景的 WCAG 文本对比度与等级，
// 让开发者在取色时直接判断可读性；数据来自 colorx 纯函数。
func (a *App) colorContrastCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		ptr := a.colorContrasts.Get()
		if ptr == nil || len(*ptr) == 0 {
			return
		}
		rows := *ptr
		a.section(tr("color.contrast_title"), func() {
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
				for _, row := range rows {
					row := row
					a.colorContrastRowView(t, tr, row)
				}
				hintParagraph(tr("color.contrast_hint"), ant.TextSecondary())
			})
		})
	})
}

// scheduleColor 在颜色输入变化后 140 ms 自动解析（不写历史）；输入 >256 KiB
// 清空过期结果并暂停，显式「转换」仍可立即运行。
func (a *App) scheduleColor() {
	a.colorAutoGen++
	seq := a.colorAutoGen
	if len(a.colorIn.Peek()) > colorAutoMaxBytes {
		a.colorOut.Set("")
		a.colorErr.Set("")
		a.colorRows.Set(nil)
		a.colorContrasts.Set(nil)
		a.colorAutoPaused.Set(true)
		return
	}
	a.colorAutoPaused.Set(false)
	run := func() {
		if seq != a.colorAutoGen {
			return
		}
		a.runColorNow(false)
	}
	// Web / 桌面窗口里用 MyGo 的引擎计时器（与事件处理器同样在窗口上下文内批量
	// 执行，避免 Go 定时器 goroutine 直接驱动响应式重建）；调用发生在视图构建或
	// OnChange 事件内时 Current 可用。单元测试无窗口上下文时退回 postUI + timer。
	if ctx := currentUIContext(); ctx != nil {
		ctx.After(colorAutoDelay, run)
		return
	}
	time.AfterFunc(colorAutoDelay, func() { a.postUI(run) })
}

// currentUIContext 返回当前窗口上下文；在 Tester / 单元测试直接调用且无窗口时
// mgo.Current 会 panic，这里安全地返回 nil 让调用方走定时器回退。
func currentUIContext() (ctx *mgo.Context) {
	defer func() { _ = recover() }()
	return mgo.Current()
}

// runColor 是显式入口（并发代次自增以取消待执行自动任务）：成功时按 record 写历史。
func (a *App) runColor(record bool) {
	a.colorAutoGen++
	a.runColorNow(record)
}

func (a *App) runColorNow(record bool) {
	a.colorAutoPaused.Set(false)
	a.colorErr.Set("")
	raw := strings.TrimSpace(a.colorIn.Peek())
	if raw == "" {
		a.colorOut.Set("")
		a.colorRows.Set(nil)
		a.colorContrasts.Set(nil)
		return
	}
	c, err := colorx.Parse(raw)
	if err != nil {
		a.colorOut.Set("")
		a.colorRows.Set(nil)
		a.colorContrasts.Set(nil)
		a.colorErr.Set(a.errText(err))
		return
	}
	rows := []colorRow{
		{NameKey: "color.hex", Value: c.Hex()},
		{NameKey: "color.rgb", Value: colorx.FormatRGB(c)},
		{NameKey: "color.hsl", Value: colorx.FormatHSL(c)},
		{NameKey: "color.hsv", Value: colorx.FormatHSV(c)},
		{NameKey: "color.cmyk", Value: colorx.FormatCMYK(c)},
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		lines = append(lines, fmt.Sprintf("%s: %s", a.t(row.NameKey), row.Value))
	}
	a.colorOut.Set(strings.Join(lines, "\n"))
	a.colorRows.Set(&rows)

	white := colorx.RGB{R: 255, G: 255, B: 255}
	black := colorx.RGB{}
	contrast := func(nameKey string, bg colorx.RGB) colorContrastRow {
		ratio := colorx.ContrastRatio(c, bg)
		return colorContrastRow{NameKey: nameKey, Ratio: fmt.Sprintf("%.2f : 1", ratio), Level: colorx.ContrastLevelFor(ratio)}
	}
	contrasts := []colorContrastRow{
		contrast("color.contrast_white", white),
		contrast("color.contrast_black", black),
	}
	a.colorContrasts.Set(&contrasts)
	if record {
		a.pushHistory("color", c.Hex())
	}
}

func (a *App) randomColor() {
	n := uint32(time.Now().UnixNano())
	n ^= n << 13
	n ^= n >> 17
	n ^= n << 5
	c := colorx.RGB{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n)}
	a.colorIn.Set(c.Hex())
	a.runColor(true)
}

// clearColor 取消待执行自动解析并清空颜色输入 / 结果 / 结构化行 / 对比度 / 错误 / 暂停。
func (a *App) clearColor() {
	a.colorAutoGen++
	a.colorIn.Set("")
	a.colorOut.Set("")
	a.colorErr.Set("")
	a.colorRows.Set(nil)
	a.colorContrasts.Set(nil)
	a.colorAutoPaused.Set(false)
}

// openWithColor 接收首页 / 外部颜色：重置旧结果并立即解析（不写历史）。
func (a *App) openWithColor(text string) {
	a.colorAutoGen++
	a.colorIn.Set(strings.TrimSpace(text))
	a.colorOut.Set("")
	a.colorErr.Set("")
	a.colorRows.Set(nil)
	a.colorContrasts.Set(nil)
	a.colorAutoPaused.Set(false)
	if strings.TrimSpace(text) != "" {
		a.runColorNow(false)
	}
}
