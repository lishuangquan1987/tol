package recipe

import (
	"strings"
	"testing"
)

func TestFixBRecipeRunArgBudgetGuard(t *testing.T) {
	huge := strings.Repeat("a", MaxStepArgBytes+1)

	// 直接调用 Run（未先 Validate）：jq 超长参数在 apply 前被拦截；Output 为空，后续步骤不执行。
	res := Run(`{"a":1}`, []Step{
		{Op: "text_trim"},
		{Op: "json_jq", Arg: huge},
		{Op: "text_upper"},
	})
	if len(res) != 2 {
		t.Fatalf("expected text_trim ok then jq rejected (later steps not run), got %d results", len(res))
	}
	if res[0].Err != nil || res[0].Output != `{"a":1}` {
		t.Fatalf("first step: output=%q err=%v", res[0].Output, res[0].Err)
	}
	fixBRecipeKey(t, res[1].Err, "err.recipe.arg_too_long")
	if res[1].Output != "" {
		t.Fatalf("rejected step Output = %q, want empty", res[1].Output)
	}
	if res[1].Op != "json_jq" || res[1].Arg != huge {
		t.Fatalf("rejected step metadata = op %q arg len %d", res[1].Op, len(res[1].Arg))
	}

	// 校验发生在 apply 之前：即使输入不是合法 JSON，也先报 arg_too_long 而不是 jq 解析错误。
	res = Run("not-json", []Step{{Op: "json_jq", Arg: huge}})
	if len(res) != 1 {
		t.Fatalf("got %d results, want 1", len(res))
	}
	fixBRecipeKey(t, res[0].Err, "err.recipe.arg_too_long")
	if res[0].Output != "" {
		t.Fatalf("rejected jq Output = %q, want empty", res[0].Output)
	}

	// 非 NeedsArg 操作忽略超长隐藏 Arg，正常执行。
	res = Run("b\na\n", []Step{{Op: "text_sort", Arg: huge}})
	if len(res) != 1 || res[0].Err != nil || res[0].Output != "a\nb\n" {
		t.Fatalf("non-jq hidden arg: %+v", res)
	}
	res = Run("Hello", []Step{
		{Op: "text_upper", Arg: huge},
		{Op: "text_lower", Arg: strings.Repeat("z", MaxStepArgBytes+100)},
	})
	if len(res) != 2 || res[1].Err != nil || res[1].Output != "hello" {
		t.Fatalf("non-jq hidden args: %+v", res)
	}

	// 正常 jq 参数与既有累计输出预算不受影响。
	res = Run(`{"a":{"b":5}}`, []Step{{Op: "json_jq", Arg: ".a.b"}})
	if len(res) != 1 || res[0].Err != nil || res[0].Output != "5" {
		t.Fatalf("normal jq: %+v", res)
	}
	if got := Run("ok", []Step{{Op: "text_upper", Arg: huge}, {Op: "json_jq", Arg: huge}}); len(got) != 2 || got[0].Err != nil {
		t.Fatalf("guard should stop only at the offending jq step: %+v", got)
	} else {
		fixBRecipeKey(t, got[1].Err, "err.recipe.arg_too_long")
	}
}
