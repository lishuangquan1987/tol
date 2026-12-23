package ui

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/jsonx"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

func TestAuditJSONErrorContextLeadingWhitespaceAndIndentedNDJSON(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.history = nil
	a.jsonIn.Set("\n\n{\"a\": }")
	a.runJSON("format")
	ctx := a.jsonErrCtx.Peek()
	if ctx == nil || ctx.Line != 3 || !strings.HasPrefix(ctx.Snippet, "{\"a\": }") {
		t.Fatalf("leading blank lines should be reflected in excerpt: %+v err=%q", ctx, a.jsonErr.Peek())
	}

	indented := "{\"a\":1}\n  {\"b\": }"
	a.jsonIn.Set(indented)
	a.runJSON("ndjson")
	ctx = a.jsonErrCtx.Peek()
	if ctx == nil || ctx.Line != 2 || !strings.HasPrefix(ctx.Snippet, "  {\"b\": }") {
		t.Fatalf("indented NDJSON excerpt: %+v err=%q", ctx, a.jsonErr.Peek())
	}
	se := &jsonx.SyntaxError{}
	if err := jsonx.Validate(`{"b": }`); !errors.As(err, &se) {
		t.Fatalf("unindented NDJSON line should be invalid: %v", err)
	}
	want := jsonErrorExcerpt("  {\"b\": }", 1, se.Col+2)
	if ctx.Snippet != want {
		t.Fatalf("indented NDJSON caret misaligned:\n got=%q\nwant=%q", ctx.Snippet, want)
	}
}

func TestAuditQRStaleExportTemplateSkipAndDecodeCancel(t *testing.T) {
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	a := newQRTestApp()
	a.qrIn.Set("https://example.com/old")
	a.runQRNow(false)
	if a.qrOut.Peek() == "" || len(a.qrPNG) == 0 {
		t.Fatal("QR seed failed")
	}
	// 修改输入后防抖未完成前，旧 SVG / PNG 必须立即失效，保存不能导出旧内容。
	a.qrIn.Set("https://example.com/new")
	a.scheduleQR()
	if a.qrOut.Peek() != "" || len(a.qrPNG) != 0 || a.qrPNGFor != "" {
		t.Fatalf("scheduleQR kept stale exportable output: svg=%d png=%d for=%q", len(a.qrOut.Peek()), len(a.qrPNG), a.qrPNGFor)
	}
	waitAudit(t, "QR regenerate new content", func() bool {
		return a.qrOut.Peek() != "" && a.qrPNGFor == "https://example.com/new"
	})

	// 主二维码待生成时，模板因必填为空而跳过：不能取消主内容的自动生成。
	a.qrTplName.Set("wifi")
	a.qrSSID.Set("")
	a.qrIn.Set("https://example.com/main-still-pending")
	a.scheduleQR()
	a.scheduleQRTemplate()
	waitAudit(t, "main QR survives empty template skip", func() bool {
		return a.qrOut.Peek() != "" && a.qrPNGFor == "https://example.com/main-still-pending"
	})

	// 文件选择取消：不能取消粘贴 Base64 后正在等待的自动解码。
	a.qrIn.Set("hello")
	a.runQRNow(false)
	if len(a.qrPNG) == 0 {
		t.Fatal("QR PNG for decode test missing")
	}
	b64 := base64.StdEncoding.EncodeToString(a.qrPNG)
	a.qrDecB64.Set(b64)
	a.scheduleQRDecode()
	oldPick := qrPickFile
	defer func() { qrPickFile = oldPick }()
	qrPickFile = func(title string, filters []platform.FileFilter, cb func(string, []byte, error)) {
		cb("", nil, nil)
	}
	a.decodeQRFromFile()
	waitAudit(t, "pending QR decode after cancelled file picker", func() bool {
		return a.qrDecOut.Peek() == "hello"
	})
	if a.qrDecErr.Peek() != "" {
		t.Fatalf("QR decode after cancelled picker: err=%q", a.qrDecErr.Peek())
	}
}

func TestAuditRecipePendingAutoDoesNotEraseActionErrors(t *testing.T) {
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	a := newRecipeTestApp()
	a.recipeIn.Set(recipe.SampleInput())
	a.scheduleRecipe()
	a.importRecipeShare("not-a-valid-share")
	importErr := a.recipeErr.Peek()
	if importErr == "" {
		t.Fatal("invalid share should show an import error")
	}
	time.Sleep(360 * time.Millisecond)
	if a.recipeErr.Peek() != importErr || len(a.recipeResults) != 0 {
		t.Fatalf("pending auto-run erased import error: err=%q want=%q results=%d", a.recipeErr.Peek(), importErr, len(a.recipeResults))
	}

	steps := make([]recipeStepState, 0, recipe.MaxSteps)
	for i := 0; i < recipe.MaxSteps; i++ {
		steps = append(steps, recipeStepState{op: mgo.NewSignal("json_format"), arg: mgo.NewSignal("")})
	}
	a.recipeSteps = steps
	a.recipeIn.Set(`{"a":1}`)
	a.scheduleRecipe()
	a.addRecipeStep("json_format")
	limitErr := a.recipeErr.Peek()
	if limitErr == "" {
		t.Fatal("adding beyond max steps should show an error")
	}
	time.Sleep(360 * time.Millisecond)
	if a.recipeErr.Peek() != limitErr {
		t.Fatalf("pending auto-run erased max-steps error: err=%q want=%q", a.recipeErr.Peek(), limitErr)
	}
	// 步骤过多错误保留 key + MaxSteps 参数，切英文后随页面重建重译。
	a.lang.Set(i18n.En)
	a.selected.Set("recipe")
	func() {
		tt := mgo.NewTester(a.View, 1440, 1000)
		defer tt.Close()
		tt.Frame()
		texts := strings.Join(tt.Texts(), " | ")
		want := i18n.T(i18n.En, "err.recipe.too_many_steps", recipe.MaxSteps)
		if !strings.Contains(texts, want) || texts == "" {
			t.Fatalf("max-steps error was not re-localized: want %q in %s", want, texts)
		}
	}()
}

func TestAuditRecipeBinaryOutputHidesAndGuardsApply(t *testing.T) {
	a := newRecipeTestApp()
	a.recipeSteps = []recipeStepState{{op: mgo.NewSignal("base64_decode"), arg: mgo.NewSignal("")}}
	a.recipeIn.Set("AAECAwQ=")
	a.runRecipe(false)
	if len(a.recipeResults) == 0 || a.recipeResults[len(a.recipeResults)-1].Err != nil {
		t.Fatalf("binary recipe setup failed: %+v", a.recipeResults)
	}
	last := a.recipeResults[len(a.recipeResults)-1]
	if !recipe.IsBinary(last.Output) {
		t.Fatalf("expected binary output, got %q", last.Output)
	}
	before := a.recipeIn.Peek()
	a.applyRecipeFinalResult()
	if a.recipeIn.Peek() != before {
		t.Fatalf("binary final output must not be written into text input: len=%d->%d", len(before), len(a.recipeIn.Peek()))
	}

	a.selected.Set("recipe")
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tt.Frame()
	texts := strings.Join(tt.Texts(), " | ")
	if strings.Contains(texts, i18n.T(i18n.ZhHans, "recipe.apply_input")) {
		t.Fatalf("binary final output still offers Use as input: %s", texts)
	}
}

func TestAuditEscapeSmartCandidatesHideImmediatelyOnOptionChange(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.selected.Set("escape")
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	a.escIn.Set("a%20b")
	a.refreshEscapeSmartNow()
	tt.Frame()
	// 智能识别候选现在收在结果区的「智能识别」tab 里：先切到该 tab。
	if err := tt.Click(i18n.T(i18n.ZhHans, "escape.smart_title")); err != nil {
		t.Fatalf("open smart tab: %v", err)
	}
	tt.Frame()
	hint := i18n.T(i18n.ZhHans, "escape.smart_hint")
	if !strings.Contains(strings.Join(tt.Texts(), " | "), hint) {
		t.Fatal("smart candidates should be visible for the current option state")
	}
	// 切换 URL 组件口径但 180 ms 防抖尚未完成：旧口径候选必须立即隐藏，
	// 不能继续用旧选项的结果顶在新选项下展示。
	a.escURLComp.Set(true)
	tt.Frame()
	if strings.Contains(strings.Join(tt.Texts(), " | "), hint) {
		t.Fatal("stale smart candidates stayed visible after URL component option changed")
	}
	a.refreshEscapeSmartNow()
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), " | "), hint) {
		t.Fatal("smart candidates should reappear for the new option state")
	}
}
