// Package certx 解析 PEM 证书（支持多张证书组成的链），提取主题、颁发者、
// 序列号、有效期、SAN、公钥算法与 SHA-1 / SHA-256 指纹。
package certx

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// CertInfo 是一张证书的解析结果（只含数据，展示文案由 UI 层按语言渲染）。
type CertInfo struct {
	Index       int
	Subject     string
	Issuer      string
	Serial      string
	NotBefore   time.Time
	NotAfter    time.Time
	DNSNames    []string
	IPAddresses []string
	Emails      []string
	KeyType     string
	SigAlg      string
	IsCA        bool
	SelfSigned  bool
	SHA1        string
	SHA256      string
}

// Parse 解析 PEM 中的全部证书（CERTIFICATE / X509 CERTIFICATE / TRUSTED CERTIFICATE）；
// CSR、私钥、公钥等非证书块会被忽略。也接受单张 DER 证书。
func Parse(data []byte) ([]CertInfo, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, i18n.E("err.cert.empty")
	}
	var out []CertInfo
	rest := trimmed
	for {
		block, next := pem.Decode(rest)
		if block == nil {
			break
		}
		rest = next
		der, isCert := certBlockDER(block)
		if !isCert {
			continue
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, i18n.E("err.cert.invalid", len(out)+1, err)
		}
		out = append(out, toInfo(len(out)+1, cert, der))
	}
	if len(out) == 0 {
		// 没有 PEM 证书块时尝试按 DER 解析。
		if cert, err := x509.ParseCertificate(trimmed); err == nil {
			out = append(out, toInfo(1, cert, trimmed))
		} else {
			return nil, i18n.E("err.cert.no_cert")
		}
	}
	return out, nil
}

// certBlockDER 按块类型识别证书（精确匹配，避免把 "CERTIFICATE REQUEST" 当作
// 证书）。TRUSTED CERTIFICATE 在证书 DER 后附加信任设置，需截取第一个 ASN.1 对象。
func certBlockDER(block *pem.Block) ([]byte, bool) {
	switch block.Type {
	case "CERTIFICATE", "X509 CERTIFICATE":
		return block.Bytes, true
	case "TRUSTED CERTIFICATE":
		var raw asn1.RawValue
		rest, err := asn1.Unmarshal(block.Bytes, &raw)
		if err != nil {
			return block.Bytes, true
		}
		return block.Bytes[:len(block.Bytes)-len(rest)], true
	default:
		return nil, false
	}
}

// isSelfSigned 要求 Issuer 与 Subject 完全一致，并真正验证证书用自身公钥对
// TBS 的签名：同名但换钥（rekey）的证书不会被误报为自签。
func isSelfSigned(cert *x509.Certificate) bool {
	if !bytes.Equal(cert.RawIssuer, cert.RawSubject) {
		return false
	}
	if err := cert.CheckSignatureFrom(cert); err == nil {
		return true
	} else {
		var cv x509.ConstraintViolationError
		if errors.As(err, &cv) {
			// 非 CA 的自签叶子证书会被 CheckSignatureFrom 的 CA / KeyUsage 约束拒绝；
			// 此时直接验证自签名本身（证书公钥对 TBS 的签名）。
			return cert.CheckSignature(cert.SignatureAlgorithm, cert.RawTBSCertificate, cert.Signature) == nil
		}
	}
	return false
}

func toInfo(index int, cert *x509.Certificate, der []byte) CertInfo {
	s1 := sha1.Sum(der)
	s256 := sha256.Sum256(der)
	ips := make([]string, 0, len(cert.IPAddresses))
	for _, ip := range cert.IPAddresses {
		ips = append(ips, ip.String())
	}
	return CertInfo{
		Index:       index,
		Subject:     cert.Subject.String(),
		Issuer:      cert.Issuer.String(),
		Serial:      fmt.Sprintf("%X", cert.SerialNumber),
		NotBefore:   cert.NotBefore,
		NotAfter:    cert.NotAfter,
		DNSNames:    append([]string(nil), cert.DNSNames...),
		IPAddresses: ips,
		Emails:      append([]string(nil), cert.EmailAddresses...),
		KeyType:     keyType(cert),
		SigAlg:      cert.SignatureAlgorithm.String(),
		IsCA:        cert.IsCA,
		SelfSigned:  isSelfSigned(cert),
		SHA1:        colonHex(s1[:]),
		SHA256:      colonHex(s256[:]),
	}
}

func keyType(cert *x509.Certificate) string {
	switch pub := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA %d", pub.N.BitLen())
	case *ecdsa.PublicKey:
		bits := pub.Curve.Params().BitSize
		switch bits {
		case 256:
			return "ECDSA P-256"
		case 384:
			return "ECDSA P-384"
		case 521:
			return "ECDSA P-521"
		default:
			return fmt.Sprintf("ECDSA %d", bits)
		}
	case ed25519.PublicKey:
		return "Ed25519"
	default:
		return cert.PublicKeyAlgorithm.String()
	}
}

func colonHex(b []byte) string {
	h := hex.EncodeToString(b)
	parts := make([]string, 0, len(b))
	for i := 0; i < len(h); i += 2 {
		parts = append(parts, strings.ToUpper(h[i:i+2]))
	}
	return strings.Join(parts, ":")
}

// Status 返回有效期状态文案 key 与天数：未生效 / 已过期返回距离生效 / 过期天数，
// 有效时返回剩余整天数。
func Status(info CertInfo, now time.Time) (string, int) {
	switch {
	case now.Before(info.NotBefore):
		return "cert.status_not_yet", int(math.Ceil(info.NotBefore.Sub(now).Hours() / 24))
	case now.After(info.NotAfter):
		return "cert.status_expired", int(math.Ceil(now.Sub(info.NotAfter).Hours() / 24))
	default:
		return "cert.status_valid", int(math.Floor(info.NotAfter.Sub(now).Hours() / 24))
	}
}

// Sample 返回一张 2124 年到期的 ECDSA P-256 自签示例证书（CN=TOL Sample）。
func Sample() string {
	return samplePEM
}

const samplePEM = `-----BEGIN CERTIFICATE-----
MIIB9TCCAZqgAwIBAgIEXu0SNDAKBggqhkjOPQQDAjA2MQwwCgYDVQQKEwNUT0wx
ETAPBgNVBAsTCERldlRvb2xzMRMwEQYDVQQDEwpUT0wgU2FtcGxlMCAXDTI0MDEw
MTAwMDAwMFoYDzIxMjQwMTAxMDAwMDAwWjA2MQwwCgYDVQQKEwNUT0wxETAPBgNV
BAsTCERldlRvb2xzMRMwEQYDVQQDEwpUT0wgU2FtcGxlMFkwEwYHKoZIzj0CAQYI
KoZIzj0DAQcDQgAEp8KdQVJ4qQ9FmQC1yDVuF81t3C5N30gGqPhOttZHKMebdtA4
f1Y4MZPJsO3LOSwBdBc6ztCXwS5912ztQaUjpKOBkzCBkDAOBgNVHQ8BAf8EBAMC
AoQwEwYDVR0lBAwwCgYIKwYBBQUHAwEwDwYDVR0TAQH/BAUwAwEB/zAdBgNVHQ4E
FgQUDggsiKJ2vbFJw3Dno1lLozxXltUwOQYDVR0RBDIwMIIJdG9sLmxvY2Fsgg5j
ZXJ0LnRvbC5sb2NhbIENZGV2QHRvbC5sb2NhbIcEfwAAATAKBggqhkjOPQQDAgNJ
ADBGAiEA4GDWqMDKLWpElnEkyvqMIigHnf2Wpb1B+2LNr2o6yaMCIQCUXMWQGNUp
lAVv9pqIPZYXfswj+A+BPwsO1JFSUahMsg==
-----END CERTIFICATE-----
`
