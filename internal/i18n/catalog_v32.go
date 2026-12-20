package i18n

// catalog_v32 收录流水线防抖自动运行、暂停、最终结果摘要与用作输入文案。
var extraV32Zh = map[string]string{
	"recipe.desc":              "把工具串成一条流水线：上一步输出自动成为下一步输入，逐步保留中间结果，遇到失败立即停止。输入或步骤变化后 220 ms 自动运行（不写历史），顶部显示最终结果、成功 / 失败摘要与耗时。",
	"recipe.live_hint":         "输入、步骤或参数变化后 220 ms 自动运行（不写历史）；输入超过 %d KiB 时清空过期结果并暂停自动运行，点「运行」仍可立即执行。示例与显式运行会写历史。",
	"recipe.live_paused_title": "已暂停自动运行",
	"recipe.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅已清空过期结果并暂停自动运行；点「运行」仍可立即执行。",
	"recipe.result_title":      "最终结果",
	"recipe.summary_ok":        "%d 步全部成功 · 耗时 %d ms",
	"recipe.summary_fail":      "第 %d / %d 步失败 · 耗时 %d ms",
	"recipe.apply_input":       "用作输入",
}

var extraV32En = map[string]string{
	"recipe.desc":              "Chain tools into one pipeline: each step feeds the next, every intermediate result stays visible, and the run stops at the first failure. After 220 ms, input or step changes run automatically (not saved to history), with the final result, success / failure summary and elapsed time shown at the top.",
	"recipe.live_hint":         "After 220 ms, input, step or argument changes run automatically (automatic runs are not saved to history). Input above %d KiB clears stale results and pauses automatic runs; Run still executes immediately. Samples and explicit runs are saved to history.",
	"recipe.live_paused_title": "Automatic runs paused",
	"recipe.live_paused_desc":  "The input exceeds %d KiB, so stale results were cleared and automatic runs are paused to keep the UI responsive; Run still executes immediately.",
	"recipe.result_title":      "Final result",
	"recipe.summary_ok":        "%d steps succeeded · %d ms",
	"recipe.summary_fail":      "Step %d of %d failed · %d ms",
	"recipe.apply_input":       "Use as input",
}

func init() {
	for k, v := range extraV32Zh {
		zhHans[k] = v
	}
	for k, v := range extraV32En {
		english[k] = v
	}
}
