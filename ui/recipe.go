package ui

import (
	"errors"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

const (
	recipeAutoDelay    = 220 * time.Millisecond
	recipeAutoMaxBytes = 256 << 10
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

// recipeURLParam 读取 ?recipe= 分享参数；测试可替换为桩以覆盖深链接加载路径。
var recipeURLParam = platform.URLParam

// initRecipe 载入已保存的步骤；URL 参数 ?recipe= 优先，没有时给一条默认示例流水线。
// 注意：通过 ?recipe= 分享链接载入的步骤只进入内存，绝不回写用户已保存的配方；
// 只有用户的显式编辑 / 增删 / 排序 / 模板 / 导入才会持久化。
func (a *App) initRecipe() {
	if raw := recipeURLParam("recipe"); raw != "" {
		if steps, err := recipe.Decode(raw); err == nil {
			a.resetRecipeSteps(steps)
			return
		}
	}
	steps, ok := loadSavedRecipe()
	// 只有从未保存过（key 不存在 / 已存值无效）才注入默认示例；用户删空全部
	// 步骤后持久化的空列表（ok=true, len=0）必须保留为空流水线。
	if !ok {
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
		arg := st.Arg
		// 无参操作不保留历史 / 分享串里夹带的隐藏参数。
		if !recipe.NeedsArg(st.Op) {
			arg = ""
		}
		a.recipeSteps = append(a.recipeSteps, recipeStepState{
			op:  mgo.NewSignal(st.Op),
			arg: mgo.NewSignal(arg),
		})
	}
}

func (a *App) recipeStepsNow() []recipe.Step {
	out := make([]recipe.Step, len(a.recipeSteps))
	for i, st := range a.recipeSteps {
		op := st.op.Peek()
		arg := st.arg.Peek()
		// 只有需要参数的操作才携带 Arg：切到 base64_encode / text_upper 等无参操作后
		// Arg 输入框虽隐藏，st.arg 里可能仍留着旧 jq 表达式（甚至超长值）；若不丢弃，
		// Validate 会持续报 arg_too_long，保存 / 自动运行被卡死。
		if !recipe.NeedsArg(op) {
			arg = ""
		}
		out[i] = recipe.Step{Op: op, Arg: arg}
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
			ant.OnChange(a.scheduleRecipe))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("recipe.run"), ant.Primary(), ant.OnClick(func() { a.runRecipe(true) }))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.recipeIn.Set(recipe.SampleInput())
				a.runRecipe(true)
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearRecipe))
			ant.Button(tr("recipe.add_step"), ant.OnClick(func() {
				a.addRecipeStep("json_format")
			}))
		})

		mgo.Dynamic(func() {
			if k := a.recipeErr.Get(); k != "" {
				ant.Alert(tr("common.error_title"), ant.AlertType(ant.StatusError), ant.AlertDescription(tr(k, a.recipeErrArgs...)))
			}
		})
		ant.Paragraph(tr("recipe.live_hint", recipeAutoMaxBytes/1024), ant.TextSecondary())
		mgo.Dynamic(func() {
			if a.recipeAutoPaused.Get() {
				ant.Alert(tr("recipe.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("recipe.live_paused_desc", recipeAutoMaxBytes/1024)))
			}
		})
		a.recipeFinalCard(t, tr)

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
						a.recipeResults = nil
						a.recipeSummary.Set("")
						a.recipeRev.Set(a.recipeRev.Peek() + 1)
						a.scheduleRecipe()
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
					a.importRecipeShare(a.recipeShare.Peek())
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
						ant.OnChange(a.recipeStepsEdited)).Style(s.Width(s.Fill))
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
						ant.OnChange(a.recipeStepsEdited))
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
		a.recipeAutoGen++
		a.setRecipeErr("err.recipe.too_many_steps", recipe.MaxSteps)
		return
	}
	a.recipeSteps = append(a.recipeSteps, recipeStepState{op: mgo.NewSignal(op), arg: mgo.NewSignal("")})
	a.recipeRev.Set(a.recipeRev.Peek() + 1)
	a.afterRecipeStructureChange()
}

func (a *App) removeRecipeStep(i int) {
	if i < 0 || i >= len(a.recipeSteps) {
		return
	}
	a.recipeSteps = append(a.recipeSteps[:i:i], a.recipeSteps[i+1:]...)
	a.recipeRev.Set(a.recipeRev.Peek() + 1)
	a.afterRecipeStructureChange()
}

func (a *App) moveRecipeStep(i, delta int) {
	j := i + delta
	if i < 0 || i >= len(a.recipeSteps) || j < 0 || j >= len(a.recipeSteps) {
		return
	}
	a.recipeSteps[i], a.recipeSteps[j] = a.recipeSteps[j], a.recipeSteps[i]
	a.recipeRev.Set(a.recipeRev.Peek() + 1)
	a.afterRecipeStructureChange()
}

func (a *App) saveRecipeNow() {
	saveRecipe(a.recipeStepsNow())
}

// setRecipeValidationErr 把 recipe.Validate 的具体错误 key + 参数显示出来。
func (a *App) setRecipeValidationErr(err error) {
	var ie *i18n.Error
	if errors.As(err, &ie) {
		a.setRecipeErr(ie.Key, ie.Args...)
	} else {
		a.setRecipeErr("err.recipe.share")
	}
}

// validateAndSaveRecipeSteps 校验并保存步骤：无效时取消待执行的自动任务、保留上一次
// 有效快照并显示具体错误，返回 false；有效时清空错误并落盘，返回 true。
func (a *App) validateAndSaveRecipeSteps(steps []recipe.Step) bool {
	if len(steps) > 0 {
		if err := recipe.Validate(steps); err != nil {
			a.recipeAutoGen++
			a.setRecipeValidationErr(err)
			return false
		}
	}
	a.setRecipeErr("")
	saveRecipe(steps)
	return true
}

// afterRecipeStructureChange 在增删 / 移动步骤后统一校验并持久化：
//   - 若仍有无效的 jq 参数（例如超长参数尚未修正），保留上一次有效快照并继续显示
//     具体错误、取消自动运行，不再静默不落盘；
//   - 全部有效时清掉错误、保存并重新排自动运行。
func (a *App) afterRecipeStructureChange() {
	a.recipeResults = nil
	a.recipeSummary.Set("")
	if !a.validateAndSaveRecipeSteps(a.recipeStepsNow()) {
		return
	}
	a.scheduleRecipe()
}

// recipeStepsEdited 在步骤操作类型 / jq 参数被用户编辑后立即持久化当前步骤并触发
// 自动重跑。操作类型是离散选择，参数通常是很短的 jq 表达式；直接落盘可避免防抖
// 窗口内退出应用或重启时丢掉刚编辑的步骤。主输入变化仍只走防抖，不写盘。
// 编辑结果先经 recipe.Validate：无效步骤（如 jq 参数超过上限）不写入偏好、保留
// 上一次有效快照，显示具体错误并取消待执行的自动任务，避免稍后自动运行清掉错误。
func (a *App) recipeStepsEdited() {
	// 切到无参操作时清掉隐藏的旧参数信号：避免切回 jq 时旧的超长表达式“复活”。
	for i := range a.recipeSteps {
		st := a.recipeSteps[i]
		if !recipe.NeedsArg(st.op.Peek()) && st.arg.Peek() != "" {
			st.arg.Set("")
		}
	}
	steps := a.recipeStepsNow()
	if !a.validateAndSaveRecipeSteps(steps) {
		return
	}
	a.scheduleRecipe()
}

// recipeFinalCard 在步骤区上方展示最终结果与运行摘要；失败时只由步骤卡展示错误，
// 不显示误导性的「最终结果」。
func (a *App) recipeFinalCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		_ = a.recipeRev.Get()
		if len(a.recipeResults) == 0 {
			return
		}
		last := a.recipeResults[len(a.recipeResults)-1]
		if last.Err != nil {
			if summary := a.recipeSummary.Get(); summary != "" {
				ant.Alert(summary, ant.AlertType(ant.StatusWarning))
			}
			return
		}
		ant.Card(tr("recipe.result_title"), func() {
			if summary := a.recipeSummary.Get(); summary != "" {
				ant.Paragraph(summary, ant.TextSecondary())
			}
			if recipe.IsBinary(last.Output) {
				ant.Paragraph(tr("recipe.binary_output", len(last.Output)), ant.TextSecondary())
			} else {
				a.codeBlock(a.clip(last.Output))
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("common.copy_result"), ant.ButtonText(), ant.OnClick(func() { a.copyText(last.Output) }))
				if !recipe.IsBinary(last.Output) {
					ant.Button(tr("recipe.apply_input"), ant.ButtonText(), ant.OnClick(a.applyRecipeFinalResult))
				}
			})
		})
	})
}

// applyRecipeFinalResult 把最终输出回填为流水线输入并清空旧结果，方便换步骤 /
// 再处理；不自动重跑旧流水线，避免立刻对回填内容重复应用同一变换。
func (a *App) applyRecipeFinalResult() {
	if len(a.recipeResults) == 0 {
		return
	}
	last := a.recipeResults[len(a.recipeResults)-1]
	if last.Err != nil {
		return
	}
	if recipe.IsBinary(last.Output) {
		return
	}
	a.recipeAutoGen++
	a.recipeAutoPaused.Set(false)
	a.recipeIn.Set(last.Output)
	a.setRecipeErr("")
	a.recipeSummary.Set("")
	a.recipeFailStep, a.recipeStepTotal, a.recipeElapsedMs = 0, 0, 0
	a.recipeResults = nil
	a.recipeRev.Set(a.recipeRev.Peek() + 1)
}

// setRecipeErr 以 i18n key + 参数保存步骤级错误；视图按当前语言渲染，切换语言
// 时（外层重建）连同 max-steps 的参数一起重译，不残留旧语言。
func (a *App) setRecipeErr(key string, args ...any) {
	a.recipeErrArgs = args
	a.recipeErr.Set(key)
}

// importRecipeShare 解析并导入分享串。解析 / 步骤上限错误会取消尚未触发的
// 自动运行，避免 220 ms 后旧定时任务清掉导入错误、替换旧结果。
func (a *App) importRecipeShare(share string) {
	steps, err := recipe.Decode(share)
	if err != nil {
		a.recipeAutoGen++
		if ie, ok := err.(*i18n.Error); ok {
			a.setRecipeErr(ie.Key, ie.Args...)
		} else {
			a.setRecipeErr("err.recipe.share")
		}
		a.recipeRev.Set(a.recipeRev.Peek() + 1)
		return
	}
	a.setRecipeErr("")
	a.resetRecipeSteps(steps)
	a.saveRecipeNow()
	a.recipeResults = nil
	a.recipeSummary.Set("")
	a.recipeRev.Set(a.recipeRev.Peek() + 1)
	a.scheduleRecipe()
}

// clearRecipe 取消待执行自动运行并清空输入 / 结果 / 错误 / 摘要 / 暂停（保留步骤）。
func (a *App) clearRecipe() {
	a.recipeAutoGen++
	a.recipeIn.Set("")
	a.setRecipeErr("")
	a.recipeSummary.Set("")
	a.recipeFailStep, a.recipeStepTotal, a.recipeElapsedMs = 0, 0, 0
	a.recipeAutoPaused.Set(false)
	a.recipeResults = nil
	a.recipeRev.Set(a.recipeRev.Peek() + 1)
}

// openWithRecipe 接收首页 / 外部文本：重置旧结果并自动运行（不写历史）。
func (a *App) openWithRecipe(text string) {
	a.recipeAutoGen++
	a.recipeAutoPaused.Set(false)
	a.recipeIn.Set(text)
	a.setRecipeErr("")
	a.recipeSummary.Set("")
	a.recipeFailStep, a.recipeStepTotal, a.recipeElapsedMs = 0, 0, 0
	a.recipeResults = nil
	a.recipeRev.Set(a.recipeRev.Peek() + 1)
	if strings.TrimSpace(text) != "" {
		a.scheduleRecipe()
	}
}

// scheduleRecipe 在输入 / 步骤 / 参数变化后 220 ms 自动运行（不写历史）；输入
// >256 KiB 清空过期结果并暂停。窗口上下文用 MyGo 引擎计时器，单测回退 timer。
func (a *App) scheduleRecipe() {
	a.recipeAutoGen++
	seq := a.recipeAutoGen
	if len(a.recipeIn.Peek()) > recipeAutoMaxBytes {
		a.setRecipeErr("")
		a.recipeSummary.Set("")
		a.recipeFailStep, a.recipeStepTotal, a.recipeElapsedMs = 0, 0, 0
		a.recipeResults = nil
		a.recipeAutoPaused.Set(true)
		a.recipeRev.Set(a.recipeRev.Peek() + 1)
		return
	}
	a.recipeAutoPaused.Set(false)
	run := func() {
		if seq != a.recipeAutoGen {
			return
		}
		if strings.TrimSpace(a.recipeIn.Peek()) == "" {
			a.setRecipeErr("")
			a.recipeSummary.Set("")
			a.recipeFailStep, a.recipeStepTotal, a.recipeElapsedMs = 0, 0, 0
			a.recipeResults = nil
			a.recipeRev.Set(a.recipeRev.Peek() + 1)
			return
		}
		a.runRecipeNow(false)
	}
	if ctx := currentUIContext(); ctx != nil {
		ctx.After(recipeAutoDelay, run)
		return
	}
	time.AfterFunc(recipeAutoDelay, func() { a.postUI(run) })
}

// runRecipe 是显式入口：取消待执行自动任务并立即运行，成功时写一次历史。
func (a *App) runRecipe(record bool) {
	a.recipeAutoGen++
	a.recipeAutoPaused.Set(false)
	a.runRecipeNow(record)
}

func (a *App) runRecipeNow(record bool) {
	a.setRecipeErr("")
	if strings.TrimSpace(a.recipeIn.Peek()) == "" {
		a.recipeResults = nil
		a.setRecipeErr("err.recipe.no_input")
		a.recipeSummary.Set("")
		a.recipeFailStep, a.recipeStepTotal, a.recipeElapsedMs = 0, 0, 0
		a.recipeRev.Set(a.recipeRev.Peek() + 1)
		return
	}
	steps := a.recipeStepsNow()
	if len(steps) == 0 {
		a.recipeResults = nil
		a.setRecipeErr("err.recipe.no_steps")
		a.recipeSummary.Set("")
		a.recipeFailStep, a.recipeStepTotal, a.recipeElapsedMs = 0, 0, 0
		a.recipeRev.Set(a.recipeRev.Peek() + 1)
		return
	}
	// 运行前校验步骤：无效步骤（如超过 4096 字节的 jq 参数）不能被 TrimSpace 当成合法
	// 表达式直接执行，也不能写历史；保留上一次有效保存快照与 st.arg 原值，清空结果 /
	// 摘要 / 计数，显示具体校验错误。自动运行与显式运行都经过这里。
	if err := recipe.Validate(steps); err != nil {
		a.recipeResults = nil
		a.recipeSummary.Set("")
		a.recipeFailStep, a.recipeStepTotal, a.recipeElapsedMs = 0, 0, 0
		a.setRecipeValidationErr(err)
		a.recipeRev.Set(a.recipeRev.Peek() + 1)
		return
	}
	start := time.Now()
	res := recipe.Run(a.recipeIn.Peek(), steps)
	elapsed := time.Since(start).Milliseconds()
	a.recipeResults = res
	a.recipeStepTotal = len(steps)
	a.recipeElapsedMs = elapsed
	a.recipeFailStep = 0
	if len(res) > 0 && res[len(res)-1].Err != nil {
		a.recipeFailStep = len(res)
	}
	a.updateRecipeSummary()
	a.recipeRev.Set(a.recipeRev.Peek() + 1)
	if record && len(res) > 0 && res[len(res)-1].Err == nil {
		a.pushHistory("recipe", a.recipeIn.Peek())
	}
}

// updateRecipeSummary 根据结构化计数 / 耗时重建本地化摘要；语言切换时调用，
// 不必重新执行整条流水线。
func (a *App) updateRecipeSummary() {
	if len(a.recipeResults) == 0 || a.recipeStepTotal == 0 {
		a.recipeSummary.Set("")
		return
	}
	if a.recipeFailStep > 0 {
		a.recipeSummary.Set(a.t("recipe.summary_fail", a.recipeFailStep, a.recipeStepTotal, a.recipeElapsedMs))
		return
	}
	a.recipeSummary.Set(a.t("recipe.summary_ok", len(a.recipeResults), a.recipeElapsedMs))
}
