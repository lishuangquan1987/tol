package ui

import (
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/registry"
	"github.com/lishuangquan1987/tol/internal/tools/detect"
	"github.com/lishuangquan1987/tol/internal/tools/escape"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
	"github.com/lishuangquan1987/tol/internal/tools/jsonx"
)

const (
	homeAutoDelay    = 180 * time.Millisecond
	homeAutoMaxBytes = 256 << 10
)

// homeAutoAfter 是首页防抖任务的调度入口；测试替换为手动捕获，用于验证
// 过期任务确实被 generation 丢弃，而不是仅依赖“读取当前输入”的巧合。
var homeAutoAfter = func(a *App, delay time.Duration, run func()) {
	if ctx := currentUIContext(); ctx != nil {
		ctx.After(delay, run)
		return
	}
	time.AfterFunc(delay, func() { a.postUI(run) })
}

type homeView struct {
	Name string
	Body string
}

func (a *App) homePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("home.title"), ant.H3)
		ant.Paragraph(tr("home.desc"))
		hintParagraph(tr("home.drop_hint"), ant.TextSecondary())
		mgo.Dynamic(func() {
			if e := a.homeDropErr.Get(); e != "" {
				liveAlert(tr("home.drop_failed"), ant.AlertType(ant.StatusError), ant.AlertDescription(e))
			}
		})

		textArea(a.homeIn, 8, tr("home.placeholder"), tr("home.aria"), a.scheduleHomeAnalysis)

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.homeIn.Set(sampleJSON)
				a.scheduleHomeAnalysis()
			}))
			ant.Button(tr("home.analyze"), ant.OnClick(a.runHomeAnalysis))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearHome))
		})
		// 桌面端：把唤醒热键写在输入框下方——「按一下热键就识别剪贴板」是首页最省事的入口，
		// 不该只在设置页里才能发现。热键未绑定时不显示。
		if platform.IsDesktop() {
			mgo.Dynamic(func() {
				k := a.wakeKeySig.Get()
				// 只有开关开启且首页输入为空时，热键才会自动识别剪贴板。
				if k.IsZero() || !a.wakePaste.Get() || strings.TrimSpace(a.homeIn.Get()) != "" {
					return
				}
				hintParagraph(tr("home.wake_hint", k.Accelerator()), ant.TextSecondary())
			})
		}
		mgo.Dynamic(func() {
			if a.homeAutoPaused.Get() {
				liveAlert(tr("home.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("home.live_paused_desc")))
			}
		})

		a.homeQuickCard(t, tr)

		mgo.DynamicOn(a.homeRev.Get, func(int) {
			if !a.homeAnalyzed {
				return
			}
			res := a.homeDetect
			a.section(tr("home.result_title"), func() {
				row := mgo.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2)), s.Wrap(true))
				row.Children(func() {
					ant.Tag(tr(res.LabelKey))
					hintParagraph(tr(res.HintKey), ant.TextSecondary())
				})
				if len(res.Actions) > 0 {
					actRow := mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true))
					actRow.Children(func() {
						for i, act := range res.Actions {
							act := act
							opts := []ant.ControlOption{ant.OnClick(func() {
								a.openWith(act.ToolID, a.homeIn.Peek())
							})}
							if i == 0 {
								opts = append(opts, ant.Primary())
							}
							ant.Button(tr(act.LabelKey), opts...)
						}
					})
				}
			})

			if len(a.homeViewList) == 0 {
				return
			}
			a.section(tr("home.views_title"), func() {
				for _, v := range a.homeViewList {
					v := v
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
						ant.Paragraph(v.Name, ant.TextStrong())
						// 复制按钮靠右对齐，与下方代码块的右缘在同一列。
						mgo.Box().Style(s.Grow(1))
						a.copyFieldButton(
							ant.AriaLabel(tr("common.copy")+" "+v.Name),
							ant.OnClick(func() { a.copyText(v.Body) }))
					})
					a.codeBlock(a.clip(v.Body))
				}
			})
		})

		a.historyCard(lang)
	})
}

// runHomeAnalysis 是显式入口：取消待执行自动任务并立即识别当前输入（不写历史）。
func (a *App) runHomeAnalysis() {
	a.homeAutoGen++
	a.homeAutoPaused.Set(false)
	a.runHomeAnalysisNow()
}

// runHomeAnalysisNow 同步计算检测结果与多视角，仅刷新 homeRev 让动态区重绘。
func (a *App) runHomeAnalysisNow() {
	text := a.homeIn.Peek()
	a.homeDetect = detect.Detect(text)
	a.homeViewList = nil
	if strings.TrimSpace(text) != "" {
		a.homeViewList = a.homeViews(text, a.lang.Peek())
	}
	a.homeAnalyzed = true
	a.homeRev.Set(a.homeRev.Peek() + 1)
}

// clearHome 取消待执行自动识别并复位输入 / 识别结果 / 多视角 / 暂停（保留历史）。
func (a *App) clearHome() {
	a.homeAutoGen++
	a.homeIn.Set("")
	a.homeAutoPaused.Set(false)
	a.homeDetect = detect.Detect("")
	a.homeViewList = nil
	a.homeAnalyzed = true
	a.homeRev.Set(a.homeRev.Peek() + 1)
}

// scheduleHomeAnalysis 在输入变化后 180 ms 自动识别并生成多视角（不写历史）；
// 输入 >256 KiB 清空过期识别并暂停，显式「识别当前输入」仍可立即分析一次。
func (a *App) scheduleHomeAnalysis() {
	a.homeAutoGen++
	seq := a.homeAutoGen
	if len(a.homeIn.Peek()) > homeAutoMaxBytes {
		a.homeAnalyzed = false
		a.homeViewList = nil
		a.homeDetect = detect.Result{}
		a.homeAutoPaused.Set(true)
		a.homeRev.Set(a.homeRev.Peek() + 1)
		return
	}
	a.homeAutoPaused.Set(false)
	run := func() {
		if seq != a.homeAutoGen {
			return
		}
		a.runHomeAnalysisNow()
	}
	homeAutoAfter(a, homeAutoDelay, run)
}

// homeQuickCard 在首页输入为空时展示收藏、最近使用（或首次使用时的常用推荐）快捷入口，
// 让首页既能粘贴处理，也能一键进入常用工具；在侧栏点 ☆ 收藏的工具会出现在这里。
func (a *App) homeQuickCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		if strings.TrimSpace(a.homeIn.Get()) != "" {
			return
		}
		_ = a.favRev.Get()
		_ = a.recentRev.Get()
		favs, recent, suggested := quickAccessRows(a.favTools, a.recentTools)
		if len(favs) == 0 && len(recent) == 0 {
			return
		}
		a.section(tr("home.quick_title"), func() {
			hintParagraph(tr("home.quick_hint"), ant.TextSecondary())
			row := func(labelKey string, ids []string, starred bool) {
				if len(ids) == 0 {
					return
				}
				ant.Paragraph(tr(labelKey), ant.TextStrong())
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					for _, id := range ids {
						e, ok := registry.Get(id)
						if !ok {
							continue
						}
						label := tr(e.NameKey)
						if starred {
							ant.Button(label, ant.ButtonIcon(ant.Star), ant.OnClick(func() { a.navigate(id) }))
							continue
						}
						id := id
						ant.Button(label, ant.OnClick(func() { a.navigate(id) }))
					}
				})
			}
			switch {
			case suggested:
				row("home.quick_suggest", recent, false)
			default:
				row("common.group_favorites", favs, true)
				row("common.group_recent", recent, false)
			}
		})
	})
}

// historyRow 是历史列表的一行：保留原切片下标以便单条删除，Label 为当前语言工具名。
type historyRow struct {
	Index int
	Item  historyItem
	Label string
}

func historyToolLabel(it historyItem, lang i18n.Lang) string {
	if e, ok := registry.Get(it.ToolID); ok {
		return i18n.T(lang, e.NameKey)
	}
	return it.ToolID
}

// historyRows 按当前语言工具名 / 工具 ID / 预览 / 原文做大小写不敏感筛选。
func (a *App) historyRows(lang i18n.Lang, query string) []historyRow {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]historyRow, 0, len(a.history))
	for i, it := range a.history {
		label := historyToolLabel(it, lang)
		if q != "" {
			hay := strings.ToLower(label + " " + it.ToolID + " " + it.Preview + " " + it.Text)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, historyRow{Index: i, Item: it, Label: label})
	}
	return out
}

// askClearHistory 先进入清空确认态，避免一次误点清掉全部历史。
func (a *App) askClearHistory() { a.homeHistoryClearAsk.Set(true) }

func (a *App) cancelClearHistory() { a.homeHistoryClearAsk.Set(false) }

func (a *App) confirmClearHistory() {
	if !a.homeHistoryClearAsk.Peek() {
		return
	}
	a.history = nil
	clearHistory()
	a.homeHistoryClearAsk.Set(false)
	a.homeHistoryQuery.Set("")
	a.historyRev.Set(a.historyRev.Peek() + 1)
}

// deleteHistoryItem 删除单条历史并写回存储；删空时复位筛选与确认态。
func (a *App) deleteHistoryItem(i int) {
	if i < 0 || i >= len(a.history) {
		return
	}
	next := make([]historyItem, 0, len(a.history)-1)
	next = append(next, a.history[:i]...)
	next = append(next, a.history[i+1:]...)
	a.history = next
	saveHistory(next)
	if len(next) == 0 {
		a.homeHistoryQuery.Set("")
		a.homeHistoryClearAsk.Set(false)
	}
	a.historyRev.Set(a.historyRev.Peek() + 1)
}

func (a *App) historyCard(lang i18n.Lang) {
	t := mgo.Untrack(mgo.Current().Theme)
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	mgo.Dynamic(func() {
		_ = a.historyRev.Get()
		_ = a.homeHistoryClearAsk.Get()
		q := strings.TrimSpace(a.homeHistoryQuery.Get())
		items := a.history
		rows := a.historyRows(lang, q)
		a.section(tr("home.history_title"), func() {
			if len(items) == 0 {
				hintParagraph(tr("home.history_empty"), ant.TextSecondary())
				return
			}
			ant.TextInput(a.homeHistoryQuery, ant.Placeholder(tr("home.history_search")), ant.AriaLabel(tr("home.history_search_aria"))).Style(s.Width(s.Fill))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					if q != "" {
						hintParagraph(tr("home.history_filter_count", len(items), len(rows)), ant.TextSecondary())
					} else {
						hintParagraph(tr("home.history_count", len(items)), ant.TextSecondary())
					}
				})
				if q != "" {
					ant.Button(tr("home.history_clear_filter"), ant.Size(ant.Small), ant.ButtonText(), ant.OnClick(func() { a.homeHistoryQuery.Set("") }))
				}
				if a.homeHistoryClearAsk.Peek() {
					ant.Button(tr("home.history_confirm_clear"), ant.Size(ant.Small), ant.Danger(), ant.OnClick(a.confirmClearHistory))
					ant.Button(tr("home.history_cancel"), ant.Size(ant.Small), ant.ButtonText(), ant.OnClick(a.cancelClearHistory))
				} else {
					ant.Button(tr("home.history_clear"), ant.Size(ant.Small), ant.ButtonText(), ant.OnClick(a.askClearHistory))
				}
			})
			if a.homeHistoryClearAsk.Peek() {
				liveAlert(tr("home.history_clear_confirm", len(items)), ant.AlertType(ant.StatusWarning))
			}
			if len(rows) == 0 {
				hintParagraph(tr("home.history_no_match", q), ant.TextSecondary())
				return
			}
			for _, hr := range rows {
				hr := hr
				it := hr.Item
				text := it.Text
				if text == "" {
					text = it.Preview
				}
				idx := hr.Index
				preview := func() {
					hintParagraph(it.Preview, ant.TextSecondary())
					if !it.At.IsZero() {
						hintParagraph(tr("home.history_at", it.At.Local().Format("2006-01-02 15:04")), ant.TextSecondary())
					}
				}
				actions := func() {
					a.copyFieldButton(
						ant.AriaLabel(tr("common.copy")+" "+hr.Label),
						ant.OnClick(func() { a.copyText(text) }))
					ant.Button(tr("home.history_open"), ant.Size(ant.Small), ant.ButtonText(), ant.OnClick(func() {
						a.openWith(it.ToolID, text)
					}))
					ant.Button(tr("home.history_delete"), ant.Size(ant.Small), ant.ButtonText(),
						ant.AriaLabel(tr("home.history_delete_aria", hr.Label)),
						ant.OnClick(func() { a.deleteHistoryItem(idx) }))
				}
				if a.isMobile() {
					// 手机端：工具 Tag、预览 / 时间与操作按钮分行，避免预览列被挤成窄条。
					mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Padding(t.Space(1), 0)).Children(func() {
						ant.Tag(hr.Label)
						preview()
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Wrap(true), s.Align(s.Center)).Children(actions)
					})
					continue
				}
				row := mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true))
				row.Children(func() {
					ant.Tag(hr.Label)
					mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(preview)
					actions()
				})
			}
		})
	})
}

// homeViews 生成首页「多视角」卡片：同一段文本的统计、转义、编码、哈希结果。
func (a *App) homeViews(text string, lang i18n.Lang) []homeView {
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	var out []homeView
	trimmed := strings.TrimSpace(text)
	lines := strings.Count(strings.ReplaceAll(text, "\r\n", "\n"), "\n") + 1
	out = append(out, homeView{
		Name: tr("home.stat_name"),
		Body: tr("home.stat_format", utf8.RuneCountInString(text), len(text), lines),
	})
	if len(text) > 20000 {
		out = append(out, homeView{Name: tr("home.long_name"), Body: tr("home.long_body")})
		return out
	}
	if jsonx.Validate(trimmed) == nil {
		if pretty, err := jsonx.Format(trimmed, jsonx.Options{Indent: "  "}); err == nil {
			out = append(out, homeView{Name: tr("home.view_json"), Body: pretty})
		}
	}
	out = append(out, homeView{Name: tr("home.view_escape"), Body: escape.EscapeJSON(text)})
	if layers := escape.UnescapeLayers(text); len(layers) > 0 {
		out = append(out, homeView{
			Name: tr("home.view_unescape", len(layers)),
			Body: layers[len(layers)-1],
		})
	}
	out = append(out, homeView{Name: tr("home.view_b64"), Body: escape.Base64Encode(text, false)})
	out = append(out, homeView{Name: tr("home.view_url"), Body: escape.URLEncode(text)})
	for _, h := range hashx.Hashes(text) {
		if h.Name == "MD5" || h.Name == "SHA-256" {
			out = append(out, homeView{Name: h.Name, Body: h.Value})
		}
	}
	return out
}
