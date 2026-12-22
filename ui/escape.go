package ui

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"slices"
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
			8,
			ant.Placeholder(tr("escape.placeholder")),
			ant.AriaLabel(tr("escape.aria")),
			ant.OnChange(a.scheduleEscape))

		// 模式行：桌面端 3 个常用操作分段 + 「更多」下拉，手机端单个下拉列出全部文字操作；
		// 右侧一颗主操作「运行」是 > 256 KiB 暂停后的显式执行入口，当前段即当前操作。
		modePicker := func() {
			if a.isMobile() {
				ant.SelectOf(a.escOpAll, escapeSelectItems(tr, escapeTextOps), ant.AriaLabel(tr("common.op_aria")), ant.OnChange(func() { a.runEscape(a.escOpAll.Peek()) })).
					Style(s.Width(s.Fill))
				return
			}
			ant.Segmented(a.escMode, []string{tr("escape.unescape"), tr("escape.b64_enc"), tr("escape.b64_dec"), tr("common.more")},
				ant.AriaLabel(tr("common.op_aria")), ant.OnChange(func() { a.runEscape(a.escModeOp()) }))
			mgo.Dynamic(func() {
				if a.escMode.Get() != escModeMore {
					return
				}
				ant.SelectOf(a.escMore, escapeSelectItems(tr, escMoreOps), ant.AriaLabel(tr("common.more_aria")), ant.OnChange(func() { a.runEscape(a.escMore.Peek()) }))
			})
		}
		runButton := func() {
			ant.Button(tr("common.run"), ant.Primary(), ant.OnClick(func() { a.runEscape(a.escCurrentOp()) }))
		}
		if a.isMobile() {
			a.inlineFieldRow(t, modePicker, runButton)
		} else {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
				modePicker()
				runButton()
			})
		}

		// 选项行：URL / Base64 口径；右侧是文件型操作「图片转 Data URI」与示例 / 清空。
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Checkbox(a.escURLComp, tr("escape.url_comp"), ant.OnChange(a.scheduleEscape))
			ant.Checkbox(a.escB64URL, tr("escape.b64_url"), ant.OnChange(a.scheduleEscape))
			mgo.Box().Style(s.Grow(1))
			ant.Button(tr("escape.image_uri"), ant.ButtonText(), ant.OnClick(a.pickImageDataURI))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.escAutoGen++
				a.escIn.Set(sampleEscaped)
				a.lastEscOp = ""
				a.refreshEscapeSmartNow()
				a.runEscape("unescape")
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearEscape))
		})

		mgo.Dynamic(func() {
			if a.escAutoPaused.Get() {
				ant.Alert(tr("escape.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("escape.live_paused_desc", escapeAutoMaxBytes/1024)))
			}
		})
		a.escapeSmartCard(t, tr)
		a.errorAlert(a.escErr)
		mgo.Dynamic(func() {
			// 结果卡标题点明当前操作；图片 Data URI 等文件型结果没有对应操作，只显示「结果」。
			_ = a.escRev.Get()
			title := tr("escape.result")
			if op := a.lastEscOp; slices.Contains(escapeTextOps, op) {
				title = tr("common.result_op", tr(escapeOpLabelKey(op)))
			}
			a.resultCard(title, a.escOut)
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

// escModeMore 是桌面端分段「更多」段的下标：0 去转义 / 1 Base64 编码 / 2 Base64 解码 / 3 更多。
const escModeMore = 3

// escMoreOps 是桌面端收进「更多」下拉的操作（下拉展示顺序）。
var escMoreOps = []string{"urlenc", "urldec", "escape", "hexenc", "hexdec", "b32enc", "b32dec", "htmlenc", "htmldec", "fix", "gbk2utf8", "utf82gbk"}

// escapeTextOps 是全部可对输入文本执行的操作（手机端下拉按此顺序列出）。
var escapeTextOps = append([]string{"unescape", "b64enc", "b64dec"}, escMoreOps...)

// escapeOpLabelKey 返回操作在界面上的文案 key（分段 / 下拉项 / 结果标题共用）。
func escapeOpLabelKey(op string) string {
	switch op {
	case "escape":
		return "escape.json"
	case "urlenc":
		return "escape.url_enc"
	case "urldec":
		return "escape.url_dec"
	case "b64enc":
		return "escape.b64_enc"
	case "b64dec":
		return "escape.b64_dec"
	case "hexenc":
		return "escape.hex_enc"
	case "hexdec":
		return "escape.hex_dec"
	case "b32enc":
		return "escape.b32_enc"
	case "b32dec":
		return "escape.b32_dec"
	case "htmlenc":
		return "escape.html_enc"
	case "htmldec":
		return "escape.html_dec"
	case "fix":
		return "escape.fix_mojibake"
	case "gbk2utf8":
		return "escape.gbk_to_utf8"
	case "utf82gbk":
		return "escape.utf8_to_gbk"
	default:
		return "escape.unescape"
	}
}

// escapeSelectItems 把操作列表转成下拉项。
func escapeSelectItems(tr func(string, ...any) string, ops []string) []ant.SelectItem[string] {
	items := make([]ant.SelectItem[string], 0, len(ops))
	for _, op := range ops {
		items = append(items, ant.SelectItem[string]{Label: tr(escapeOpLabelKey(op)), Value: op})
	}
	return items
}

// escModeOp 返回桌面端分段当前指向的操作：「更多」段取下拉当前项。
func (a *App) escModeOp() string {
	switch a.escMode.Peek() {
	case 1:
		return "b64enc"
	case 2:
		return "b64dec"
	case escModeMore:
		return a.escMore.Peek()
	default:
		return "unescape"
	}
}

// escCurrentOp 返回当前布局下模式选择器指向的操作（手机端读全量下拉）。
func (a *App) escCurrentOp() string {
	if a.isMobile() {
		return a.escOpAll.Peek()
	}
	return a.escModeOp()
}

// syncEscMode 让模式选择器反映刚执行的操作（分段 / 下拉 / 智能候选采用 / 清空 / 首页带入）。
func (a *App) syncEscMode(op string) {
	switch op {
	case "unescape":
		a.escMode.Set(0)
	case "b64enc":
		a.escMode.Set(1)
	case "b64dec":
		a.escMode.Set(2)
	default:
		if slices.Contains(escMoreOps, op) {
			a.escMore.Set(op)
			a.escMode.Set(escModeMore)
		}
	}
	if slices.Contains(escapeTextOps, op) {
		a.escOpAll.Set(op)
	}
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
	a.syncEscMode("unescape")
	a.bumpEscRev()
}

// openWithEscape 带入首页 / 历史内容：清掉旧结果并立即预计算智能候选（不写历史）；
// 模式回到默认的「去转义」。
func (a *App) openWithEscape(text string) {
	a.escAutoGen++
	a.escPickGen++
	a.escIn.Set(text)
	a.lastEscOp = ""
	a.escPickErrRaw = nil
	a.escOut.Set("")
	a.escErr.Set("")
	a.escAutoPaused.Set(false)
	a.syncEscMode("unescape")
	a.refreshEscapeSmartNow()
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
			a.syncEscMode("unescape")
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
	a.syncEscMode(op)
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
