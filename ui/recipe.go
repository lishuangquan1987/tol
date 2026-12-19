package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

// recipeTemplate 是内置配方模板。
type recipeTemplate struct {
	NameKey string
	Steps   []recipe.Step
}

var recipeTemplates = []recipeTemplate{
	{"recipe.tpl.decode_json", []recipe.Step{{Op: "base64_decode"}, {Op: "gzip_decompress"}, {Op: "json_format"}}},
	{"recipe.tpl.escape_chain", []recipe.Step{{Op: "html_unescape"}, {Op: "text_trim"}, {Op: "json_format"}}},
	{"recipe.tpl.url_clean", []recipe.Step{{Op: "url_decode"}, {Op: "html_unescape"}, {Op: "text_trim"}}},
	{"recipe.tpl.hex_clean", []recipe.Step{{Op: "hex_decode"}, {Op: "text_lower"}, {Op: "text_unique"}, {Op: "text_sort"}}},
}

// recipeStepState 是一步的界面状态：操作 ID 与参数各一个信号，便于控件绑定。
type recipeStepState struct {
	op  *mgo.Signal[string]
	arg *mgo.Signal[string]
}

// initRecipe 载入已保存的步骤；URL 参数 ?recipe= 优先，没有时给一条默认示例流水线。
func (a *App) initRecipe() {
	if raw := platform.URLParam("recipe"); raw != "" {
		if steps, err := recipe.Decode(raw); err == nil {
			a.resetRecipeSteps(steps)
			a.saveRecipeNow()
			return
		}
	}
	steps, ok := loadSavedRecipe()
	if !ok || len(steps) == 0 {
		steps = []recipe.Step{
			{Op: "base64_decode"},
			{Op: "gzip_decompress"},
			{Op: "json_format"},
		}
	}
	a.resetRecipeSteps(steps)
}

func (a *App) resetRecipeSteps(steps []recipe.Step) {
	a.recipeSteps = make([]recipeStepState, 0, len(steps))
	for _, st := range steps {
		a.recipeSteps = append(a.recipeSteps, recipeStepState{
			op:  mgo.NewSignal(st.Op),
			arg: mgo.NewSignal(st.Arg),
		})
	}
}

func (a *App) recipeStepsNow() []recipe.Step {
	out := make([]recipe.Step, len(a.recipeSteps))
	for i, st := range a.recipeSteps {
		out[i] = recipe.Step{Op: st.op.Peek(), Arg: st.arg.Peek()}
	}
	return out
}

func (a *App) recipePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("recipe.title"), ant.H3)
		ant.Paragraph(tr("recipe.desc"))

		textArea(a.recipeIn,
			ant.Placeholder(tr("recipe.placeholder")),
			ant.TextAreaRows(5),
			ant.AriaLabel(tr("recipe.input_aria")),
			ant.OnChange(func() { a.runRecipe(false) }))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("recipe.run"), ant.Primary(), ant.OnClick(func() { a.runRecipe(true) }))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.recipeIn.Set(recipe.SampleInput())
				a.runRecipe(true)
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(func() {
				a.recipeIn.Set("")
				a.recipeErr.Set("")
				a.recipeResults = nil
				a.recipeRev.Set(a.recipeRev.Peek() + 1)
			}))
			ant.Button(tr("recipe.add_step"), ant.OnClick(func() {
				a.addRecipeStep("json_format")
			}))
		})

		mgo.Dynamic(func() {
			if k := a.recipeErr.Get(); k != "" {
				ant.Alert(tr("common.error_title"), ant.AlertType(ant.StatusError), ant.AlertDescription(tr(k)))
			}
		})

		ant.Title(tr("recipe.steps_title"), ant.H4)
		mgo.DynamicOn(a.recipeRev.Get, func(int) {
			if len(a.recipeSteps) == 0 {
				ant.Paragraph(tr("recipe.empty_steps"), ant.TextSecondary())
				return
			}
			for i := range a.recipeSteps {
				a.recipeStepCard(i)
			}
		})

		ant.Card(tr("recipe.templates_title"), func() {
			ant.Paragraph(tr("recipe.templates_desc"), ant.TextSecondary())
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				for _, tpl := range recipeTemplates {
					tpl := tpl
					ant.Button(tr(tpl.NameKey), ant.OnClick(func() {
						a.resetRecipeSteps(tpl.Steps)
						a.saveRecipeNow()
						a.recipeRev.Set(a.recipeRev.Peek() + 1)
						a.runRecipe(false)
					}))
				}
			})
		})

		ant.Card(tr("recipe.share_title"), func() {
			ant.Paragraph(tr("recipe.share_desc"), ant.TextSecondary())
			textArea(a.recipeShare,
				ant.Placeholder(tr("recipe.share_placeholder")),
				ant.TextAreaRows(2),
				ant.AriaLabel(tr("recipe.share_aria")))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("recipe.export"), ant.OnClick(func() {
					a.recipeShare.Set(recipe.Encode(a.recipeStepsNow()))
				}))
				ant.Button(tr("recipe.import"), ant.OnClick(func() {
					steps, err := recipe.Decode(a.recipeShare.Peek())
					if err != nil {
						if ie, ok := err.(*i18n.Error); ok {
							a.recipeErr.Set(ie.Key)
						} else {
							a.recipeErr.Set("err.recipe.share")
						}
						return
					}
					a.recipeErr.Set("")
					a.resetRecipeSteps(steps)
					a.saveRecipeNow()
					a.runRecipe(false)
				}))
				ant.Button(tr("common.copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.recipeShare.Peek()) }))
				ant.Button(tr("recipe.copy_link"), ant.OnClick(func() {
					link := recipe.Encode(a.recipeStepsNow())
					if base := platform.PageURL(); base != "" {
						link = base + "?recipe=" + link
					}
					a.recipeShare.Set(link)
					a.copyText(link)
				}))
			})
		})
	})
}

func (a *App) recipeStepCard(i int) {
	st := a.recipeSteps[i]
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	ant.Card(tr("recipe.step_n", i+1), func() {
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			// 步骤类型下拉与参数输入框平分整行（无参数时下拉撑满），按钮靠右。
			mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(24))).Children(func() {
				mgo.Dynamic(func() {
					items := make([]ant.SelectItem[string], 0, len(recipe.Ops))
					for _, op := range recipe.Ops {
						items = append(items, ant.SelectItem[string]{Label: i18n.T(lang, recipe.LabelKey(op)), Value: op})
					}
					ant.SelectOf[string](st.op, items,
						ant.AriaLabel(tr("recipe.op_aria", i+1)),
						ant.OnChange(func() { a.runRecipe(false) })).Style(s.Width(s.Fill))
				})
			})
			mgo.DynamicOn(st.op.Get, func(op string) {
				if !recipe.NeedsArg(op) {
					return
				}
				mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(24))).Children(func() {
					ant.TextInput(st.arg,
						ant.Placeholder(tr("recipe.arg_jq")),
						ant.AriaLabel(tr("recipe.arg_aria", i+1)),
						ant.OnChange(func() { a.runRecipe(false) }))
				})
			})
			if i > 0 {
				ant.Button(tr("recipe.up"), ant.ButtonText(), ant.OnClick(func() { a.moveRecipeStep(i, -1) }))
			}
			if i < len(a.recipeSteps)-1 {
				ant.Button(tr("recipe.down"), ant.ButtonText(), ant.OnClick(func() { a.moveRecipeStep(i, 1) }))
			}
			ant.Button(tr("recipe.remove"), ant.ButtonText(), ant.OnClick(func() { a.removeRecipeStep(i) }))
		})

		mgo.DynamicOn(a.recipeRev.Get, func(int) {
			if i >= len(a.recipeResults) {
				ant.Paragraph(tr("recipe.not_run"), ant.TextSecondary())
				return
			}
			r := a.recipeResults[i]
			if r.Err != nil {
				ant.Alert(tr("common.error_title"), ant.AlertType(ant.StatusError), ant.AlertDescription(a.errText(r.Err)))
				return
			}
			ant.Paragraph(tr("recipe.output_title"), ant.TextStrong())
			if recipe.IsBinary(r.Output) {
				a.codeBlock(tr("recipe.binary_output", len(r.Output)))
			} else {
				a.codeBlock(a.clip(r.Output))
			}
			out := r.Output
			mgo.Row().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
				ant.Button(tr("common.copy_result"), ant.ButtonText(), ant.OnClick(func() { a.copyText(out) }))
			})
		})
	})
}

func (a *App) addRecipeStep(op string) {
	if !recipe.IsOp(op) {
		op = recipe.Ops[0]
	}
	if len(a.recipeSteps) >= recipe.MaxSteps {
		a.recipeErr.Set(a.t("err.recipe.too_many_steps", recipe.MaxSteps))
		return
	}
	a.recipeSteps = append(a.recipeSteps, recipeStepState{op: mgo.NewSignal(op), arg: mgo.NewSignal("")})
	a.saveRecipeNow()
	a.runRecipe(false)
}

func (a *App) removeRecipeStep(i int) {
	if i < 0 || i >= len(a.recipeSteps) {
		return
	}
	a.recipeSteps = append(a.recipeSteps[:i:i], a.recipeSteps[i+1:]...)
	a.saveRecipeNow()
	a.runRecipe(false)
}

func (a *App) moveRecipeStep(i, delta int) {
	j := i + delta
	if i < 0 || i >= len(a.recipeSteps) || j < 0 || j >= len(a.recipeSteps) {
		return
	}
	a.recipeSteps[i], a.recipeSteps[j] = a.recipeSteps[j], a.recipeSteps[i]
	a.saveRecipeNow()
	a.runRecipe(false)
}

func (a *App) saveRecipeNow() {
	saveRecipe(a.recipeStepsNow())
}

func (a *App) runRecipe(record bool) {
	a.recipeErr.Set("")
	if strings.TrimSpace(a.recipeIn.Peek()) == "" {
		a.recipeResults = nil
		a.recipeErr.Set("err.recipe.no_input")
		a.recipeRev.Set(a.recipeRev.Peek() + 1)
		return
	}
	steps := a.recipeStepsNow()
	if len(steps) == 0 {
		a.recipeResults = nil
		a.recipeErr.Set("err.recipe.no_steps")
		a.recipeRev.Set(a.recipeRev.Peek() + 1)
		return
	}
	res := recipe.Run(a.recipeIn.Peek(), steps)
	a.recipeResults = res
	a.recipeRev.Set(a.recipeRev.Peek() + 1)
	if record && len(res) > 0 && res[len(res)-1].Err == nil {
		a.pushHistory("recipe", a.recipeIn.Peek())
	}
}
