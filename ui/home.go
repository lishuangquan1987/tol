package ui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/tools/detect"
	"github.com/lishuangquan1987/tol/internal/tools/escape"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
	"github.com/lishuangquan1987/tol/internal/tools/jsonx"
)

type homeView struct {
	Name string
	Body string
}

func (a *App) homePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title("粘贴即识别", ant.H3)
		ant.Paragraph("把任何文本粘进下面的框：自动判断它是什么（JSON、Base64、JWT、时间戳、URL…），并给出可以直接做的事。")

		ant.TextArea(a.homeIn,
			ant.Placeholder("在这里粘贴内容，例如一段 JSON、一个时间戳、一段 Base64……"),
			ant.TextAreaRows(8),
			ant.AriaLabel("粘贴内容"))

		mgo.Dynamic(func() {
			text := a.homeIn.Get()
			res := detect.Detect(text)

			ant.Card("识别结果", func() {
				row := mgo.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2)), s.Wrap(true))
				row.Children(func() {
					ant.Tag(res.Label)
					ant.Paragraph(res.Hint, ant.TextSecondary())
				})
				if len(res.Actions) > 0 {
					actRow := mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true))
					actRow.Children(func() {
						for _, act := range res.Actions {
							act := act
							ant.Button(act.Label, ant.Primary(), ant.OnClick(func() {
								a.openWith(act.ToolID, a.homeIn.Peek())
							}))
						}
					})
				}
			})

			if strings.TrimSpace(text) == "" {
				return
			}
			ant.Card("同一段文本的多个视角", func() {
				for _, v := range homeViews(text) {
					ant.Paragraph(v.Name, ant.TextStrong())
					ant.CodeBlock(clip(v.Body))
				}
			})
		})
	})
}

// homeViews 生成首页「多视角」卡片：同一段文本的统计、转义、编码、哈希结果。
func homeViews(text string) []homeView {
	var out []homeView
	trimmed := strings.TrimSpace(text)
	lines := strings.Count(strings.ReplaceAll(text, "\r\n", "\n"), "\n") + 1
	out = append(out, homeView{
		Name: "原文统计",
		Body: fmt.Sprintf("%d 字符 · %d 字节 · %d 行", utf8.RuneCountInString(text), len(text), lines),
	})
	if len(text) > 20000 {
		out = append(out, homeView{Name: "提示", Body: "文本较长，编码类视图已省略；可在对应工具页里处理。"})
		return out
	}
	if jsonx.Validate(trimmed) == nil {
		if pretty, err := jsonx.Format(trimmed, jsonx.Options{Indent: "  "}); err == nil {
			out = append(out, homeView{Name: "JSON 格式化", Body: pretty})
		}
	}
	out = append(out, homeView{Name: "JSON 字符串转义", Body: escape.EscapeJSON(text)})
	if layers := escape.UnescapeLayers(text); len(layers) > 0 {
		out = append(out, homeView{
			Name: "去转义（第 " + strconv.Itoa(len(layers)) + " 层）",
			Body: layers[len(layers)-1],
		})
	}
	out = append(out, homeView{Name: "Base64", Body: escape.Base64Encode(text, false)})
	out = append(out, homeView{Name: "URL 编码", Body: escape.URLEncode(text)})
	for _, h := range hashx.Hashes(text) {
		if h.Name == "MD5" || h.Name == "SHA-256" {
			out = append(out, homeView{Name: h.Name, Body: h.Value})
		}
	}
	return out
}
