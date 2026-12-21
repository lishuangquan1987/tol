package certx

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func fixBCertKey(t *testing.T, err error, key string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with key %s, got nil", key)
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != key {
		t.Fatalf("error = %v (%T), want key %s", err, err, key)
	}
}

func fixBNewKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// fixBNewCertDER 生成一张 ECDSA P-256 证书；parent 为 nil 时自签。
func fixBNewCertDER(t *testing.T, serial int64, subjectCN string, pub *ecdsa.PrivateKey, isCA bool, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) []byte {
	t.Helper()
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(serial),
		Subject:               pkix.Name{CommonName: subjectCN},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  isCA,
	}
	if isCA {
		tmpl.KeyUsage |= x509.KeyUsageCertSign
	}
	if parent == nil {
		parent = tmpl
		parentKey = pub
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &pub.PublicKey, parentKey)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func fixBPEMBlock(typ string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}))
}

func TestFixBParseSkipsCSRAndKeysInMixedPEM(t *testing.T) {
	keyA := fixBNewKey(t)
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject:  pkix.Name{CommonName: "csr.example"},
		DNSNames: []string{"csr.example"},
	}, keyA)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(keyA)
	if err != nil {
		t.Fatal(err)
	}
	ecDER, err := x509.MarshalECPrivateKey(keyA)
	if err != nil {
		t.Fatal(err)
	}
	// 生成一张与示例不同的证书，确认混合 PEM 的计数与序号正确。
	otherDER := fixBNewCertDER(t, 42, "mixed.example", fixBNewKey(t), false, nil, nil)
	mixed := fixBPEMBlock("CERTIFICATE REQUEST", csrDER) +
		fixBPEMBlock("NEW CERTIFICATE REQUEST", csrDER) +
		fixBPEMBlock("PRIVATE KEY", pkcs8) +
		fixBPEMBlock("EC PRIVATE KEY", ecDER) +
		Sample() +
		fixBPEMBlock("CERTIFICATE", otherDER) +
		fixBPEMBlock("CERTIFICATE REQUEST", csrDER)
	infos, err := Parse([]byte(mixed))
	if err != nil {
		t.Fatalf("mixed PEM with CSR / keys should not fail: %v", err)
	}
	if len(infos) != 2 {
		t.Fatalf("cert count = %d, want 2: %+v", len(infos), infos)
	}
	if infos[0].Index != 1 || !strings.Contains(infos[0].Subject, "CN=TOL Sample") {
		t.Fatalf("first cert = %+v", infos[0])
	}
	if infos[1].Index != 2 || !strings.Contains(infos[1].Subject, "CN=mixed.example") {
		t.Fatalf("second cert = %+v", infos[1])
	}
	if infos[0].SHA256 != samplePEMFingerprint {
		t.Fatalf("sample fingerprint changed by skipping CSR: %s", infos[0].SHA256)
	}

	// 只有 CSR / 私钥时不能产生“成功但零证书”的结果。
	onlyNonCerts := fixBPEMBlock("CERTIFICATE REQUEST", csrDER) + fixBPEMBlock("PRIVATE KEY", pkcs8)
	_, err = Parse([]byte(onlyNonCerts))
	fixBCertKey(t, err, "err.cert.no_cert")
}

const samplePEMFingerprint = "EC:B4:03:FA:40:AF:D4:DD:27:E8:66:28:DE:7E:A8:B0:7A:0B:75:C7:E4:16:15:63:57:43:EA:59:A6:4D:02:01"

func TestFixBParseAcceptsX509AndTrustedCertificateBlockTypes(t *testing.T) {
	block, _ := pem.Decode([]byte(Sample()))
	if block == nil {
		t.Fatal("sample PEM should decode")
	}
	// TRUSTED CERTIFICATE：证书 DER 后附加一个空的 X509_CERT_AUX（SEQUENCE）。
	trusted := append(append([]byte(nil), block.Bytes...), 0x30, 0x00)
	// 先验证附加的 ASN.1 对象确实让原始 x509.ParseCertificate 无法直接解析整段
	// （说明 TRUSTED CERTIFICATE 必须截取证书本身）。
	if _, err := x509.ParseCertificate(trusted); err == nil {
		t.Log("note: x509.ParseCertificate tolerates trailing trusted aux; prefix extraction still yields same cert")
	}
	input := fixBPEMBlock("X509 CERTIFICATE", block.Bytes) + fixBPEMBlock("TRUSTED CERTIFICATE", trusted)
	infos, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("X509 / TRUSTED CERTIFICATE blocks should parse: %v", err)
	}
	if len(infos) != 2 {
		t.Fatalf("cert count = %d, want 2", len(infos))
	}
	for i, info := range infos {
		if info.Index != i+1 || info.SHA256 != samplePEMFingerprint || !info.SelfSigned {
			t.Fatalf("cert %d = %+v", i+1, info)
		}
	}
}

func TestFixBSelfSignedVerifiesSignature(t *testing.T) {
	keyA := fixBNewKey(t)
	keyB := fixBNewKey(t)

	// 1) 自签 CA：应为自签。
	caDER := fixBNewCertDER(t, 100, "ca.example", keyA, true, nil, nil)
	// 2) 自签非 CA 叶子：同名同钥且签名有效，应为自签（不应被 CA 约束误判）。
	leafDER := fixBNewCertDER(t, 101, "leaf.example", keyA, false, nil, nil)
	// 3) 同名换钥：issuer 与 subject 完全相同（CN=same.example），但签名由 keyB 的
	//    CA 生成、证书公钥却是 keyA —— 不是真正的自签，旧实现仅比较 RawIssuer ==
	//    RawSubject 会误报为自签。
	parentBDER := fixBNewCertDER(t, 200, "same.example", keyB, true, nil, nil)
	parentB, err := x509.ParseCertificate(parentBDER)
	if err != nil {
		t.Fatal(err)
	}
	rekeyCADER := fixBNewCertDER(t, 201, "same.example", keyA, true, parentB, keyB)
	rekeyLeafDER := fixBNewCertDER(t, 202, "same.example", keyA, false, parentB, keyB)
	rekeyLeaf, err := x509.ParseCertificate(rekeyLeafDER)
	if err != nil {
		t.Fatal(err)
	}
	// 确认构造出的同名换钥证书确实 RawIssuer == RawSubject（旧判断会误报）。
	if string(rekeyLeaf.RawIssuer) != string(rekeyLeaf.RawSubject) {
		t.Fatalf("rekey cert issuer/subject differ: %x vs %x", rekeyLeaf.RawIssuer, rekeyLeaf.RawSubject)
	}

	input := fixBPEMBlock("CERTIFICATE", caDER) +
		fixBPEMBlock("CERTIFICATE", leafDER) +
		fixBPEMBlock("CERTIFICATE", parentBDER) +
		fixBPEMBlock("CERTIFICATE", rekeyCADER) +
		fixBPEMBlock("CERTIFICATE", rekeyLeafDER)
	infos, err := Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 5 {
		t.Fatalf("cert count = %d, want 5", len(infos))
	}
	want := []struct {
		name       string
		selfSigned bool
	}{
		{"self-signed CA", true},
		{"self-signed non-CA leaf", true},
		{"parent CA", true},
		{"same-name rekey CA", false},
		{"same-name rekey leaf", false},
	}
	for i, w := range want {
		if infos[i].SelfSigned != w.selfSigned {
			t.Errorf("%s: SelfSigned = %v, want %v (subject=%q issuer=%q)", w.name, infos[i].SelfSigned, w.selfSigned, infos[i].Subject, infos[i].Issuer)
		}
	}
	// 原有示例证书仍为自签。
	sample, err := Parse([]byte(Sample()))
	if err != nil || len(sample) != 1 || !sample[0].SelfSigned {
		t.Fatalf("sample SelfSigned: %+v err=%v", sample, err)
	}
}
