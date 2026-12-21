package cli

import (
	"errors"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestParseArgsRejectsInvalidBoolValue(t *testing.T) {
	for _, args := range [][]string{
		{"--online=garbage"},
		{"--sort=garbage"},
		{"--favicon=maybe"},
		{"--hidden=2"},
	} {
		p := parseArgs(args)
		var ie *i18n.Error
		if !errors.As(p.err, &ie) || ie.Key != "cli.bad_bool" {
			t.Fatalf("parseArgs(%v) err = %v, want cli.bad_bool", args, p.err)
		}
	}
	// 命令入口在读取输入 / 网络前返回参数错误，不能静默当作 false 继续。
	got, err := captureCLIStdout(t, func() error {
		return cmdHash([]string{"crack", "--online=garbage", "5d41402abc4b2a76b9719d911017c592"})
	})
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "cli.bad_bool" || got != "" {
		t.Fatalf("cmdHash invalid online bool: output=%q err=%v, want cli.bad_bool and no output", got, err)
	}
	// 合法布尔值仍正常解析。
	for _, raw := range []string{"true", "false", "1", "0", "TRUE", "False"} {
		if p := parseArgs([]string{"--online=" + raw}); p.err != nil {
			t.Fatalf("valid bool %q rejected: %v", raw, p.err)
		}
	}
}

func TestQRTemplateExplicitContentSkipsRequiredFields(t *testing.T) {
	got, err := captureCLIStdout(t, func() error {
		return cmdQR([]string{"template", "wifi", "EXPLICIT-CONTENT"})
	})
	if err != nil {
		t.Fatalf("explicit template content should not require wifi fields: %v", err)
	}
	if got != "EXPLICIT-CONTENT\n" {
		t.Fatalf("explicit template output = %q", got)
	}
	// 没有覆盖内容时仍校验必填字段。
	if _, err := captureCLIStdout(t, func() error { return cmdQR([]string{"template", "wifi"}) }); err == nil {
		t.Fatal("empty wifi template without fields should error")
	}
	// 覆盖内容也不能绕过模板类型校验。
	got, err = captureCLIStdout(t, func() error { return cmdQR([]string{"template", "bogus", "raw"}) })
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.qr.template" || got != "" {
		t.Fatalf("invalid template kind: output=%q err=%v, want err.qr.template", got, err)
	}
}
