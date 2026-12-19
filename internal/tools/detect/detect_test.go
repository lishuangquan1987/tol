package detect

import (
	"encoding/base64"
	"testing"
)

func TestDetect(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want Kind
	}{
		{"json", `{"a":1}`, KindJSON},
		{"array", `[1,2,3]`, KindJSON},
		{"jwt", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.abc", KindJWT},
		{"url", "https://example.com/a?b=1", KindURL},
		{"ts10", "1700000000", KindTimestamp},
		{"ts13", "1700000000123", KindTimestamp},
		{"base64", base64.StdEncoding.EncodeToString([]byte("hello world, this is tol")), KindBase64},
		{"escaped", `"a\nb"`, KindEscaped},
		{"text", "hello world", KindText},
		{"empty", "  ", KindText},
	}
	for _, c := range cases {
		got := Detect(c.in)
		if got.Kind != c.want {
			t.Errorf("%s: got %s (%s) want %s", c.name, got.Kind, got.HintKey, c.want)
		}
	}
}

func TestDetectBase64OfJSON(t *testing.T) {
	in := base64.StdEncoding.EncodeToString([]byte(`{"a":1}`))
	res := Detect(in)
	if res.Kind != KindBase64 {
		t.Fatalf("kind=%s", res.Kind)
	}
	if res.HintKey == "" || res.Actions[0].ToolID != "escape" {
		t.Fatalf("res=%+v", res)
	}
}

func TestDetectPlainTextActionsIncludeText(t *testing.T) {
	res := Detect("some plain text")
	if res.Kind != KindText {
		t.Fatalf("kind = %s", res.Kind)
	}
	found := false
	for _, act := range res.Actions {
		if act.ToolID == "text" && act.LabelKey == "detect.text.action_text" {
			found = true
		}
	}
	if !found {
		t.Fatalf("plain text actions should include text tool: %+v", res.Actions)
	}
}
