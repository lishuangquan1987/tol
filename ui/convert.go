package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/convertx"
)

func (a *App) convertPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("convert.title"), ant.H3)
		ant.Paragraph(tr("convert.desc"))

		textArea(a.convIn,
			ant.Placeholder(tr("convert.placeholder")),
			ant.TextAreaRows(10),
			ant.AriaLabel(tr("convert.aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			ant.Button(tr("convert.to_yaml"), ant.Primary(), ant.OnClick(func() { a.runConvert("to_yaml") }))
			ant.Button(tr("convert.from_yaml"), ant.OnClick(func() { a.runConvert("from_yaml") }))
			ant.Button(tr("convert.to_csv"), ant.OnClick(func() { a.runConvert("to_csv") }))
			ant.Button(tr("convert.from_csv"), ant.OnClick(func() { a.runConvert("from_csv") }))
			ant.Button(tr("convert.to_sql"), ant.OnClick(func() { a.runConvert("to_sql") }))
			ant.Button(tr("convert.to_xml"), ant.OnClick(func() { a.runConvert("to_xml") }))
			ant.Button(tr("convert.from_xml"), ant.OnClick(func() { a.runConvert("from_xml") }))
			ant.Button(tr("convert.to_ini"), ant.OnClick(func() { a.runConvert("to_ini") }))
			ant.Button(tr("convert.from_ini"), ant.OnClick(func() { a.runConvert("from_ini") }))
			ant.Button(tr("convert.to_env"), ant.OnClick(func() { a.runConvert("to_env") }))
			ant.Button(tr("convert.from_env"), ant.OnClick(func() { a.runConvert("from_env") }))
			ant.Button(tr("convert.to_toml"), ant.OnClick(func() { a.runConvert("to_toml") }))
			ant.Button(tr("convert.to_query"), ant.OnClick(func() { a.runConvert("to_query") }))
			ant.Button(tr("convert.from_query"), ant.OnClick(func() { a.runConvert("from_query") }))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.convIn.Set(tr("convert.sample")) }))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(func() {
				a.convIn.Set("")
				a.convOut.Set("")
				a.convErr.Set("")
				a.lastConvOp = ""
			}))
		})

		a.errorAlert(a.convErr)
		a.resultCard(tr("convert.result_title"), a.convOut)
	})
}

func (a *App) runConvert(op string) {
	src := a.convIn.Peek()
	a.lastConvOp = op
	a.convErr.Set("")
	var out string
	var err error
	switch op {
	case "to_yaml":
		out, err = convertx.JSONToYAML(src)
	case "from_yaml":
		out, err = convertx.YAMLToJSON(src)
	case "to_csv":
		out, err = convertx.JSONToCSV(src)
	case "from_csv":
		out, err = convertx.CSVToJSON(src)
	case "to_sql":
		out, err = convertx.JSONToSQL(src)
	case "to_xml":
		out, err = convertx.JSONToXML(src)
	case "from_xml":
		out, err = convertx.XMLToJSON(src)
	case "to_ini":
		out, err = convertx.JSONToINI(src)
	case "from_ini":
		out, err = convertx.INIToJSON(src)
	case "to_env":
		out, err = convertx.JSONToENV(src)
	case "from_env":
		out, err = convertx.ENVToJSON(src)
	case "to_toml":
		out, err = convertx.JSONToTOML(src)
	case "to_query":
		out, err = convertx.JSONToQuery(src)
	case "from_query":
		out, err = convertx.QueryToJSON(src)
	}
	if err != nil {
		a.convErr.Set(a.errText(err))
		a.convOut.Set("")
		return
	}
	a.convOut.Set(out)
	a.pushHistory("convert", src)
}
