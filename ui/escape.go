package ui

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/escape"
)

// queryRow 是 URL 参数表中的一行（信号持久保存，重新渲染不丢输入）。
type queryRow struct {
	key *mgo.Signal[string]
	val *mgo.Signal[string]
}

const sampleEscaped = `"{\"msg\":\"hello\\nworld\",\"url\":\"https:\\/\\/example.com\\/a?b=1\"}"`

const (
	escapeAutoDelay        = 180 * time.Millisecond
	escapeAutoMaxBytes     = 256 << 10
	escapeSmartMaxShown    = 3
	escapeSmartPreviewRune = 240
	escapeCodeFont         = "Consolas, 'Courier New', monospace"
)

// escapeSmartState 是智能识别快照。Input 记录生成时的原始输入，避免输入刚
// 变化、防抖尚未触发时把旧建议误配到新内容上。
type escapeSmartState struct {
	Input        string
	URLComponent bool
	Candidates   []escape.DecodeCandidate
}

func (a *App) escapePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("escape.title"), ant.H3)
		ant.Paragraph(tr("escape.desc"))
		ant.Paragraph(tr("escape.gbk_hint"), ant.TextSecondary())

		textArea(a.escIn,
			ant.Placeholder(tr("escape.placeholder")),
			ant.TextAreaRows(8),
			ant.AriaLabel(tr("escape.aria")),
			ant.OnChange(a.scheduleEscape))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Checkbox(a.escURLComp, tr("escape.url_comp"), ant.OnChange(a.scheduleEscape))
			ant.Checkbox(a.escB64URL, tr("escape.b64_url"), ant.OnChange(a.scheduleEscape))
		})

		ant.Paragraph(tr("escape.live_hint", escapeAutoMaxBytes/1024), ant.TextSecondary())
		mgo.Dynamic(func() {
			if a.escAutoPaused.Get() {
				ant.Alert(tr("escape.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("escape.live_paused_desc", escapeAutoMaxBytes/1024)))
			}
		})
		a.escapeSmartCard(t, tr)
		a.errorAlert(a.escErr)
		a.resultCard(tr("escape.result"), a.escOut)

		// 按用途分三行摆放：常用解码 / 编码与图片 / 冷门编码与中文乱码修复，
		// 避免一大排按钮在 1200 宽桌面窗口里折出落单的一两个按钮。
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("escape.unescape"), ant.Primary(), ant.OnClick(func() { a.runEscape("unescape") }))
			ant.Button(tr("escape.json"), ant.OnClick(func() { a.runEscape("escape") }))
			ant.Button(tr("escape.url_enc"), ant.OnClick(func() { a.runEscape("urlenc") }))
			ant.Button(tr("escape.url_dec"), ant.OnClick(func() { a.runEscape("urldec") }))
			mgo.Box().Style(s.Grow(1))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.escAutoGen++
				a.escIn.Set(sampleEscaped)
				a.lastEscOp = ""
				a.refreshEscapeSmartNow()
				a.runEscape("unescape")
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearEscape))
		})
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("escape.b64_enc"), ant.OnClick(func() { a.runEscape("b64enc") }))
			ant.Button(tr("escape.b64_dec"), ant.OnClick(func() { a.runEscape("b64dec") }))
			ant.Button(tr("escape.hex_enc"), ant.OnClick(func() { a.runEscape("hexenc") }))
			ant.Button(tr("escape.hex_dec"), ant.OnClick(func() { a.runEscape("hexdec") }))
			ant.Button(tr("escape.image_uri"), ant.OnClick(a.pickImageDataURI))
			ant.Button(tr("escape.fix_mojibake"), ant.OnClick(func() { a.runEscape("fix") }))
		})
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("escape.b32_enc"), ant.OnClick(func() { a.runEscape("b32enc") }))
			ant.Button(tr("escape.b32_dec"), ant.OnClick(func() { a.runEscape("b32dec") }))
			ant.Button(tr("escape.html_enc"), ant.OnClick(func() { a.runEscape("htmlenc") }))
			ant.Button(tr("escape.html_dec"), ant.OnClick(func() { a.runEscape("htmldec") }))
			ant.Button(tr("escape.gbk_to_utf8"), ant.OnClick(func() { a.runEscape("gbk2utf8") }))
			ant.Button(tr("escape.utf8_to_gbk"), ant.OnClick(func() { a.runEscape("utf82gbk") }))
		})

		ant.Card(tr("escape.query_card"), func() {
			a.inlineFieldRow(t, func() {
				ant.TextInput(a.escQueryIn,
					ant.Placeholder(tr("escape.query_placeholder")),
					ant.AriaLabel(tr("escape.query_aria")),
					ant.OnChange(a.scheduleQueryParse))
			}, func() {
				ant.Button(tr("escape.query_parse"), ant.Primary(), ant.OnClick(a.parseQuery))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.queryAutoGen++
					a.escQueryIn.Set("https://example.com/search?q=tol%20toolbox&lang=zh&tags[0]=go&tags[1]=json#top")
					a.parseQueryNow()
				}))
			})
			ant.Paragraph(tr("escape.query_hint"), ant.TextSecondary())
			mgo.Dynamic(func() {
				_ = a.queryRev.Get()
				if len(a.queryRows) == 0 {
					return
				}
				for i := range a.queryRows {
					row := a.queryRows[i]
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
						mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							ant.TextInput(row.key,
								ant.Placeholder(tr("escape.query_key")),
								ant.AriaLabel(tr("escape.query_key")),
								ant.OnChange(a.syncQuery))
						})
						mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							ant.TextInput(row.val,
								ant.Placeholder(tr("escape.query_val")),
								ant.AriaLabel(tr("escape.query_val")),
								ant.OnChange(a.syncQuery))
						})
						ant.Button("✕", ant.ButtonText(), ant.AriaLabel(tr("escape.query_del")), ant.OnClick(func() {
							a.deleteQueryRow(i)
						}))
					})
				}
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
					ant.Button(tr("escape.query_add"), ant.OnClick(a.addQueryRow))
				})
			})
			a.resultCard(tr("escape.query_result"), a.queryOut)
		})
	})
}

func (a *App) bumpEscRev() {
	a.escRev.Set(a.escRev.Peek() + 1)
}

// scheduleEscape 在输入 / 选项变化后延迟重算：先刷新智能建议，再重跑上次显式
// 操作（若有）。自动执行不写历史；超过阈值时清掉过期结果并暂停，显式按钮仍可用。
func (a *App) scheduleEscape() {
	a.escAutoGen++
	a.escPickGen++
	if a.escPickErrRaw != nil {
		// 输入或选项已变化：旧的图片选择错误不再适用，后续按当前输入刷新。
		a.escPickErrRaw = nil
		a.escErr.Set("")
	}
	seq := a.escAutoGen
	if len(a.escIn.Peek()) > escapeAutoMaxBytes {
		a.escSmart.Set(&escapeSmartState{})
		a.escOut.Set("")
		a.escErr.Set("")
		a.escAutoPaused.Set(true)
		a.bumpEscRev()
		return
	}
	a.escAutoPaused.Set(false)
	a.deferAuto(escapeAutoDelay, seq, &a.escAutoGen, func() {
		a.refreshEscapeSmartNow()
		if a.escIn.Peek() == "" {
			a.escOut.Set("")
			a.escErr.Set("")
			a.bumpEscRev()
			return
		}
		if a.lastEscOp != "" {
			oldSuppress := a.suppressHis
			a.suppressHis = true
			a.runEscape(a.lastEscOp)
			a.suppressHis = oldSuppress
		}
	})
}

// refreshEscapeSmartNow 对当前输入立即计算一组「可打印、确实解码成功」的候选。
func (a *App) refreshEscapeSmartNow() {
	src := a.escIn.Peek()
	if src == "" || len(src) > escapeAutoMaxBytes {
		a.escSmart.Set(&escapeSmartState{})
		return
	}
	cands := escape.SmartDecodeCandidates(src, escape.SmartOptions{URLComponent: a.escURLComp.Peek()})
	a.escSmart.Set(&escapeSmartState{Input: src, URLComponent: a.escURLComp.Peek(), Candidates: cands})
}

func (a *App) clearEscape() {
	a.escAutoGen++
	a.escPickGen++
	a.escIn.Set("")
	a.escOut.Set("")
	a.escErr.Set("")
	a.escPickErrRaw = nil
	a.escSmart.Set(&escapeSmartState{})
	a.escAutoPaused.Set(false)
	a.lastEscOp = ""
	a.bumpEscRev()
}

func escapeCandidateLabelKey(op string) string {
	switch op {
	case escape.DecodeUnescape:
		return "escape.unescape"
	case escape.DecodeURL:
		return "escape.url_dec"
	case escape.DecodeBase64:
		return "escape.b64_dec"
	case escape.DecodeHex:
		return "escape.hex_dec"
	case escape.DecodeBase32:
		return "escape.b32_dec"
	case escape.DecodeHTML:
		return "escape.html_dec"
	default:
		return ""
	}
}

func escapePreviewText(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}

// escapeSmartCard 展示智能识别认为最可能的解码操作与可打印预览。仅消费工具层
// 结构化候选；当前已采用的操作会被过滤，避免和完整结果区重复。输入与快照不一致
// 时（防抖尚未完成）不显示旧建议。
func (a *App) escapeSmartCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		st := a.escSmart.Get()
		_ = a.escRev.Get()
		if st == nil || len(st.Candidates) == 0 || st.Input != a.escIn.Get() || st.URLComponent != a.escURLComp.Get() {
			return
		}
		shown := make([]escape.DecodeCandidate, 0, escapeSmartMaxShown)
		for _, c := range st.Candidates {
			if c.Operation == a.lastEscOp || escapeCandidateLabelKey(c.Operation) == "" {
				continue
			}
			shown = append(shown, c)
			if len(shown) >= escapeSmartMaxShown {
				break
			}
		}
		if len(shown) == 0 {
			return
		}
		ant.Card(tr("escape.smart_title"), func() {
			ant.Paragraph(tr("escape.smart_hint"), ant.TextSecondary())
			for _, cand := range shown {
				cand := cand
				label := tr(escapeCandidateLabelKey(cand.Operation))
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ant.Paragraph(label, ant.TextStrong())
						mgo.Box().Style(s.Grow(1))
						ant.Button(tr("escape.smart_adopt"), ant.Size(ant.Small), ant.Primary(),
							ant.AriaLabel(tr("escape.smart_adopt_aria", label)),
							ant.OnClick(func() { a.runEscape(cand.Operation) }))
						ant.Button(tr("common.copy"), ant.Size(ant.Small), ant.ButtonText(),
							ant.AriaLabel(tr("escape.smart_copy_aria", label)),
							ant.OnClick(func() { a.copyText(cand.Output) }))
					})
					preview := escapePreviewText(cand.Output, escapeSmartPreviewRune)
					if preview == "" {
						preview = tr("escape.smart_empty")
					}
					mgo.Spans([]mgo.Span{{Text: preview}}).Style(
						s.Font(escapeCodeFont), s.FontSize(t.FontSize), s.LineHeight(1.45),
						s.TextColor(t.Text), s.Width(s.Fill),
						s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.Border),
						s.Radius(t.Space(1)), s.Padding(t.Space(1.5), t.Space(2)), s.BreakAll(true),
					).Selectable()
				})
			}
		})
	})
}

// scheduleQueryParse 在 URL 输入变化后自动解析参数表；与解码区互不影响。
func (a *App) scheduleQueryParse() {
	a.queryAutoGen++
	seq := a.queryAutoGen
	a.deferAuto(escapeAutoDelay, seq, &a.queryAutoGen, func() {
		a.parseQueryNow()
	})
}

// parseQuery 是手动解析入口：取消尚未触发的自动解析并立即执行。
func (a *App) parseQuery() {
	a.queryAutoGen++
	a.parseQueryNow()
}

// parseQueryNow 把当前 URL / query 字符串解析成可编辑参数表并自动拼回。
func (a *App) parseQueryNow() {
	base, pairs := escape.ParseQueryParams(a.escQueryIn.Peek())
	a.queryBase = base
	a.queryRows = make([]queryRow, 0, len(pairs))
	for _, p := range pairs {
		a.queryRows = append(a.queryRows, queryRow{
			key: mgo.NewSignal(p.Key),
			val: mgo.NewSignal(p.Value),
		})
	}
	a.queryOut.Set("")
	if len(a.queryRows) > 0 {
		a.syncQuery()
	}
	a.queryRev.Set(a.queryRev.Peek() + 1)
}

// syncQuery 按当前参数行重新拼回 URL。
func (a *App) syncQuery() {
	pairs := make([]escape.QueryPair, 0, len(a.queryRows))
	for _, r := range a.queryRows {
		pairs = append(pairs, escape.QueryPair{Key: r.key.Peek(), Value: r.val.Peek()})
	}
	a.queryOut.Set(escape.BuildQuery(a.queryBase, pairs))
}

func (a *App) addQueryRow() {
	a.queryRows = append(a.queryRows, queryRow{key: mgo.NewSignal(""), val: mgo.NewSignal("")})
	a.queryRev.Set(a.queryRev.Peek() + 1)
	a.syncQuery()
}

func (a *App) deleteQueryRow(idx int) {
	if idx < 0 || idx >= len(a.queryRows) {
		return
	}
	a.queryRows = append(a.queryRows[:idx], a.queryRows[idx+1:]...)
	a.queryRev.Set(a.queryRev.Peek() + 1)
	a.syncQuery()
}

// pickImageDataURI 选择图片并生成 data URI。
var pickImageFileData = platform.PickFileData

func (a *App) pickImageDataURI() {
	a.escPickGen++
	seq := a.escPickGen
	pickImageFileData(a.t("escape.image_uri"),
		[]platform.FileFilter{{Name: "Images", Exts: []string{"png", "jpg", "jpeg", "gif", "webp", "bmp", "ico", "svg"}}},
		func(name string, data []byte, err error) {
			// Web 端文件读取异步完成；等待期间输入 / 选项 / 清空 / 新的选择
			// 已经变化时丢弃迟到回调，不能覆盖新输入对应结果或写无关历史。
			if seq != a.escPickGen {
				return
			}
			if err != nil {
				a.escPickErrRaw = err
				a.escErr.Set(a.errText(err))
				a.escOut.Set("")
				a.bumpEscRev()
				return
			}
			if len(data) == 0 {
				return
			}
			a.escPickErrRaw = nil
			a.escErr.Set("")
			a.lastEscOp = ""
			a.escOut.Set(escape.ImageDataURI(name, data))
			a.escAutoPaused.Set(false)
			a.bumpEscRev()
			a.pushHistory("escape", name)
		})
}

func (a *App) runEscape(op string) {
	a.escAutoGen++
	a.escPickGen++
	a.escPickErrRaw = nil
	a.escAutoPaused.Set(false)
	defer a.bumpEscRev()
	src := a.escIn.Peek()
	a.lastEscOp = op
	a.escErr.Set("")
	var out string
	var err error
	switch op {
	case "unescape":
		layers := escape.UnescapeLayers(src)
		if len(layers) == 0 {
			out = a.t("escape.none")
		} else {
			var b strings.Builder
			for i, l := range layers {
				fmt.Fprintf(&b, "%s\n%s\n", a.t("escape.layer", i+1), l)
			}
			out = strings.TrimRight(b.String(), "\n")
		}
	case "escape":
		out = escape.EscapeJSON(src)
	case "urlenc":
		if a.escURLComp.Peek() {
			out = escape.URLEncodeComponent(src)
		} else {
			out = escape.URLEncode(src)
		}
	case "urldec":
		if a.escURLComp.Peek() {
			out, err = escape.URLDecodeComponent(src)
		} else {
			out, err = escape.URLDecode(src)
		}
	case "b64enc":
		if a.escB64URL.Peek() {
			out = escape.Base64URLEncode(src)
		} else {
			out = escape.Base64Encode(src, false)
		}
	case "b64dec":
		out, err = escape.Base64Decode(src)
	case "hexenc":
		out = escape.HexEncode(src)
	case "hexdec":
		out, err = escape.HexDecode(src)
	case "b32enc":
		out = escape.Base32Encode(src)
	case "b32dec":
		out, err = escape.Base32Decode(src)
	case "htmlenc":
		out = escape.HTMLEscape(src)
	case "htmldec":
		out = escape.HTMLUnescape(src)
	case "gbk2utf8":
		out, err = escape.DecodeGBKInput(src)
	case "utf82gbk":
		var raw string
		raw, err = escape.UTF8ToGBK(src)
		if err == nil {
			b := []byte(raw)
			out = a.t("escape.gbk_hex") + strings.ToUpper(hex.EncodeToString(b)) + "\n" +
				a.t("escape.gbk_b64") + base64.StdEncoding.EncodeToString(b)
		}
	case "fix":
		fixed, ok := escape.FixMojibake(src)
		if !ok {
			out = a.t("escape.mojibake_none")
		} else {
			out = fixed
		}
	}
	if err != nil {
		a.escErr.Set(a.errText(err))
		a.escOut.Set("")
		return
	}
	a.escOut.Set(out)
	a.pushHistory("escape", src)
}
