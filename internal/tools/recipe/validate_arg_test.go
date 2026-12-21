package recipe

import (
	"strings"
	"testing"
)

func TestFixBRecipeValidateArgOnlyForNeedsArg(t *testing.T) {
	tooLong := strings.Repeat("x", MaxStepArgBytes+1)

	// 空步骤仍返回 err.recipe.share。
	fixBRecipeKey(t, Validate(nil), "err.recipe.share")
	fixBRecipeKey(t, Validate([]Step{}), "err.recipe.share")

	// jq 需要 Arg：超过上限拒绝，恰好等于上限通过。
	fixBRecipeKey(t, Validate([]Step{{Op: "json_jq", Arg: tooLong}}), "err.recipe.arg_too_long")
	if err := Validate([]Step{{Op: "json_jq", Arg: strings.Repeat("a", MaxStepArgBytes)}}); err != nil {
		t.Fatalf("jq arg at limit should pass: %v", err)
	}

	// 非 jq 操作不使用 Arg：隐藏的超长 Arg 应被忽略并校验通过（全部非 jq op）。
	for _, op := range Ops {
		if NeedsArg(op) {
			continue
		}
		if err := Validate([]Step{{Op: op, Arg: tooLong}}); err != nil {
			t.Errorf("non-jq op %s with hidden overlong arg should pass Validate: %v", op, err)
		}
	}

	// 其余校验保持不变：未知 op 仍报 err.recipe.op；步骤数上限仍生效。
	fixBRecipeKey(t, Validate([]Step{{Op: "nope", Arg: tooLong}}), "err.recipe.op")
	steps := make([]Step, MaxSteps+1)
	for i := range steps {
		steps[i] = Step{Op: "text_trim", Arg: tooLong}
	}
	fixBRecipeKey(t, Validate(steps), "err.recipe.too_many_steps")
}
