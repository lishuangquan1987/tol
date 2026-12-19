package certx

import (
	"strings"
	"testing"
	"time"
)

func TestParseSample(t *testing.T) {
	infos, err := Parse([]byte(Sample()))
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 1 {
		t.Fatalf("证书数量 = %d, want 1", len(infos))
	}
	info := infos[0]
	if !strings.Contains(info.Subject, "CN=TOL Sample") || !strings.Contains(info.Subject, "O=TOL") {
		t.Fatalf("主题异常: %q", info.Subject)
	}
	if info.Issuer != info.Subject || !info.SelfSigned {
		t.Fatalf("应为自签证书: issuer=%q self=%v", info.Issuer, info.SelfSigned)
	}
	if info.Serial != "5EED1234" {
		t.Fatalf("序列号 = %q", info.Serial)
	}
	if info.KeyType != "ECDSA P-256" {
		t.Fatalf("公钥算法 = %q", info.KeyType)
	}
	if !info.IsCA {
		t.Fatal("示例证书应为 CA")
	}
	if info.SHA256 != "EC:B4:03:FA:40:AF:D4:DD:27:E8:66:28:DE:7E:A8:B0:7A:0B:75:C7:E4:16:15:63:57:43:EA:59:A6:4D:02:01" {
		t.Fatalf("SHA256 指纹异常: %s", info.SHA256)
	}
	if info.SHA1 != "E7:6A:C6:42:27:0B:E7:8F:19:02:80:DC:17:A5:3F:EC:5E:BB:58:A6" {
		t.Fatalf("SHA1 指纹异常: %s", info.SHA1)
	}
	if len(info.DNSNames) != 2 || info.DNSNames[0] != "tol.local" || info.DNSNames[1] != "cert.tol.local" {
		t.Fatalf("DNS SAN 异常: %v", info.DNSNames)
	}
	if len(info.IPAddresses) != 1 || info.IPAddresses[0] != "127.0.0.1" {
		t.Fatalf("IP SAN 异常: %v", info.IPAddresses)
	}
	if len(info.Emails) != 1 || info.Emails[0] != "dev@tol.local" {
		t.Fatalf("Email SAN 异常: %v", info.Emails)
	}
	if !info.NotBefore.Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("NotBefore = %v", info.NotBefore)
	}
	if !info.NotAfter.Equal(time.Date(2124, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("NotAfter = %v", info.NotAfter)
	}
}

func TestParseChainAndSkipKeys(t *testing.T) {
	input := "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n" + Sample() + Sample()
	infos, err := Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 2 || infos[0].Index != 1 || infos[1].Index != 2 {
		t.Fatalf("链解析异常: %+v", infos)
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := Parse([]byte("   \n")); err == nil {
		t.Fatal("空输入应报错")
	}
	if _, err := Parse([]byte("not a certificate")); err == nil {
		t.Fatal("非证书文本应报错")
	}
	bad := "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"
	if _, err := Parse([]byte(bad)); err == nil {
		t.Fatal("损坏证书应报错")
	}
}

func TestStatus(t *testing.T) {
	infos, err := Parse([]byte(Sample()))
	if err != nil {
		t.Fatal(err)
	}
	info := infos[0]
	if key, days := Status(info, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)); key != "cert.status_valid" || days < 36000 {
		t.Fatalf("有效状态异常: key=%s days=%d", key, days)
	}
	if key, days := Status(info, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)); key != "cert.status_not_yet" || days != 1461 {
		t.Fatalf("未生效状态异常: key=%s days=%d", key, days)
	}
	if key, days := Status(info, time.Date(2125, 1, 1, 0, 0, 0, 0, time.UTC)); key != "cert.status_expired" || days != 366 {
		t.Fatalf("过期状态异常: key=%s days=%d", key, days)
	}
	// 无效期最后 1 小时内返回 0 天。
	if key, days := Status(info, time.Date(2123, 12, 31, 12, 0, 0, 0, time.UTC)); key != "cert.status_valid" || days != 0 {
		t.Fatalf("剩余不足一天异常: key=%s days=%d", key, days)
	}
}
