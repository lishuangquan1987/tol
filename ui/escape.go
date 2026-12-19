package ui

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"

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
			ant.AriaLabel(tr("escape.aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Checkbox(a.escURLComp, tr("escape.url_comp"), ant.OnChange(a.rerunEscape))
			ant.Checkbox(a.escB64URL, tr("escape.b64_url"), ant.OnChange(a.rerunEscape))
		})

		// 按用途分三行摆放：常用解码 / 编码与图片 / 冷门编码与中文乱码修复，
		// 避免一大排按钮在 1200 宽桌面窗口里折出落单的一两个按钮。
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("escape.unescape"), ant.Primary(), ant.OnClick(func() { a.runEscape("unescape") }))
			ant.Button(tr("escape.json"), ant.OnClick(func() { a.runEscape("escape") }))
			ant.Button(tr("escape.url_enc"), ant.OnClick(func() { a.runEscape("urlenc") }))
			ant.Button(tr("escape.url_dec"), ant.OnClick(func() { a.runEscape("urldec") }))
			mgo.Box().Style(s.Grow(1))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.escIn.Set(sampleEscaped) }))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(func() {
				a.escIn.Set("")
				a.escOut.Set("")
				a.escErr.Set("")
				a.lastEscOp = ""
			}))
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
		a.errorAlert(a.escErr)
		a.resultCard(tr("escape.result"), a.escOut)

		ant.Card(tr("escape.query_card"), func() {
			a.inlineFieldRow(t, func() {
				ant.TextInput(a.escQueryIn,
					ant.Placeholder(tr("escape.query_placeholder")),
					ant.AriaLabel(tr("escape.query_aria")))
			}, func() {
				ant.Button(tr("escape.query_parse"), ant.Primary(), ant.OnClick(a.parseQuery))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.escQueryIn.Set("https://example.com/search?q=tol%20toolbox&lang=zh&tags[0]=go&tags[1]=json#top")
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

// parseQuery 把输入的 URL / query 字符串解析成可编辑参数表。
func (a *App) parseQuery() {
	a.lastEscOp = ""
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
func (a *App) pickImageDataURI() {
	platform.PickFileData(a.t("escape.image_uri"),
		[]platform.FileFilter{{Name: "Images", Exts: []string{"png", "jpg", "jpeg", "gif", "webp", "bmp", "ico", "svg"}}},
		func(name string, data []byte, err error) {
			if err != nil {
				a.escErr.Set(a.errText(err))
				return
			}
			if len(data) == 0 {
				return
			}
			a.escErr.Set("")
			a.lastEscOp = ""
			a.escOut.Set(escape.ImageDataURI(name, data))
			a.pushHistory("escape", name)
		})
}

func (a *App) runEscape(op string) {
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

func (a *App) rerunEscape() {
	if a.lastEscOp == "" {
		return
	}
	if a.escOut.Peek() == "" && a.escErr.Peek() == "" {
		return
	}
	a.suppressHis = true
	a.runEscape(a.lastEscOp)
	a.suppressHis = false
}
