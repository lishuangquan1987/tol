package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/certx"
)

func TestFormatCertReport(t *testing.T) {
	infos, err := certx.Parse([]byte(certx.Sample()))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, lang := range i18n.Langs() {
		tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
		out := formatCertReport(infos, now, tr)
		for _, want := range []string{"TOL Sample", "5EED1234", "ECDSA P-256", "tol.local", "127.0.0.1", "dev@tol.local", "SHA-256"} {
			if !strings.Contains(out, want) {
				t.Fatalf("%s 报告缺少 %q:\n%s", lang, want, out)
			}
		}
		statusKey, days := certx.Status(infos[0], now)
		if !strings.Contains(out, tr(statusKey, days)) {
			t.Fatalf("%s 报告缺少有效期状态:\n%s", lang, out)
		}
		for _, labelKey := range []string{"cert.subject", "cert.issuer", "cert.serial", "cert.san", "cert.key", "cert.fingerprint_sha256"} {
			if !strings.Contains(out, tr(labelKey)+":") {
				t.Fatalf("%s 报告缺少标签 %s:\n%s", lang, labelKey, out)
			}
		}
	}
	// 去掉 SAN 时应展示占位文案。
	one := infos
	one[0].DNSNames, one[0].IPAddresses, one[0].Emails = nil, nil, nil
	trZh := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	out := formatCertReport(one, now, trZh)
	if !strings.Contains(out, trZh("cert.san_none")) {
		t.Fatalf("空 SAN 应显示占位文案:\n%s", out)
	}
}
