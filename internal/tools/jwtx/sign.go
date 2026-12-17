package jwtx

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// 支持的签名算法。
const (
	AlgHS256 = "HS256"
	AlgRS256 = "RS256"
	AlgES256 = "ES256"
)

// Algs 列出支持验签与签发的算法，界面按此顺序展示。
var Algs = []string{AlgHS256, AlgRS256, AlgES256}

// KeyPair 是生成的密钥：HS256 时 Private 与 Public 为同一个共享密钥；
// RS256 / ES256 时为 PEM 编码的私钥与公钥。
type KeyPair struct {
	Algorithm string
	Private   string
	Public    string
}

func signedInput(parts []string) string {
	return parts[0] + "." + parts[1]
}

func parsePublicKey(pemText string) (any, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemText)))
	if block == nil {
		return nil, errors.New("no PEM block found")
	}
	if block.Type == "CERTIFICATE" {
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, err
		}
		return cert.PublicKey, nil
	}
	if pub, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		return pub, nil
	}
	if block.Type == "RSA PUBLIC KEY" {
		return x509.ParsePKCS1PublicKey(block.Bytes)
	}
	return nil, errors.New("unsupported public key PEM block: " + block.Type)
}

func parsePrivateKey(pemText string) (any, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemText)))
	if block == nil {
		return nil, errors.New("no PEM block found")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	if block.Type == "RSA PRIVATE KEY" {
		return x509.ParsePKCS1PrivateKey(block.Bytes)
	}
	return x509.ParseECPrivateKey(block.Bytes)
}

// Verify 按 header 中的 alg 校验签名：HS256 使用 secret；
// RS256 / ES256 使用 PEM 公钥或证书。签名不匹配返回 (false, nil)。
func Verify(token, key string) (bool, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return false, i18n.E("err.jwt.empty")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false, i18n.E("err.jwt.parts", len(parts))
	}
	tok, err := Decode(token)
	if err != nil {
		return false, err
	}
	switch tok.Algorithm {
	case AlgHS256:
		if strings.TrimSpace(key) == "" {
			return false, i18n.E("err.jwt.secret_empty")
		}
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte(signedInput(parts)))
		sig, err := decodeSegment(parts[2])
		if err != nil {
			return false, nil
		}
		return hmac.Equal(mac.Sum(nil), sig), nil
	case AlgRS256:
		if strings.TrimSpace(key) == "" {
			return false, i18n.E("err.jwt.key_empty")
		}
		pub, err := parsePublicKey(key)
		if err != nil {
			return false, i18n.E("err.jwt.key_parse", err)
		}
		rsaPub, ok := pub.(*rsa.PublicKey)
		if !ok {
			return false, i18n.E("err.jwt.key_type", AlgRS256)
		}
		sig, err := decodeSegment(parts[2])
		if err != nil {
			return false, nil
		}
		sum := sha256.Sum256([]byte(signedInput(parts)))
		return rsa.VerifyPKCS1v15(rsaPub, crypto.SHA256, sum[:], sig) == nil, nil
	case AlgES256:
		if strings.TrimSpace(key) == "" {
			return false, i18n.E("err.jwt.key_empty")
		}
		pub, err := parsePublicKey(key)
		if err != nil {
			return false, i18n.E("err.jwt.key_parse", err)
		}
		ecPub, ok := pub.(*ecdsa.PublicKey)
		if !ok {
			return false, i18n.E("err.jwt.key_type", AlgES256)
		}
		if ecPub.Curve != elliptic.P256() {
			return false, i18n.E("err.jwt.curve")
		}
		sig, err := decodeSegment(parts[2])
		if err != nil || len(sig) != 64 {
			return false, nil
		}
		r := new(big.Int).SetBytes(sig[:32])
		s := new(big.Int).SetBytes(sig[32:])
		sum := sha256.Sum256([]byte(signedInput(parts)))
		return ecdsa.Verify(ecPub, sum[:], r, s), nil
	default:
		return false, i18n.E("err.jwt.alg_unsupported", tok.Algorithm)
	}
}

// Sign 签发 JWT。claims 必须是 JSON 对象（保留原始键顺序与数字写法）；
// alg 支持 HS256 / RS256 / ES256，key 为共享密钥或 PEM 私钥。
func Sign(claims, alg, key string) (string, error) {
	alg = strings.TrimSpace(alg)
	switch alg {
	case AlgHS256, AlgRS256, AlgES256:
	default:
		return "", i18n.E("err.jwt.alg_unsupported", alg)
	}
	raw := strings.TrimSpace(claims)
	if raw == "" {
		return "", i18n.E("err.jwt.claims_empty")
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return "", i18n.E("err.jwt.claims_invalid", err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(raw)); err != nil {
		return "", i18n.E("err.jwt.claims_invalid", err)
	}
	header := `{"alg":"` + alg + `","typ":"JWT"}`
	input := base64.RawURLEncoding.EncodeToString([]byte(header)) + "." +
		base64.RawURLEncoding.EncodeToString(compact.Bytes())

	var sig []byte
	switch alg {
	case AlgHS256:
		if strings.TrimSpace(key) == "" {
			return "", i18n.E("err.jwt.secret_empty")
		}
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte(input))
		sig = mac.Sum(nil)
	case AlgRS256:
		if strings.TrimSpace(key) == "" {
			return "", i18n.E("err.jwt.private_empty")
		}
		pk, err := parsePrivateKey(key)
		if err != nil {
			return "", i18n.E("err.jwt.key_parse", err)
		}
		rsaKey, ok := pk.(*rsa.PrivateKey)
		if !ok {
			return "", i18n.E("err.jwt.key_type_sign", AlgRS256)
		}
		sum := sha256.Sum256([]byte(input))
		s, err := rsa.SignPKCS1v15(rand.Reader, rsaKey, crypto.SHA256, sum[:])
		if err != nil {
			return "", i18n.E("err.jwt.sign_failed", err)
		}
		sig = s
	case AlgES256:
		if strings.TrimSpace(key) == "" {
			return "", i18n.E("err.jwt.private_empty")
		}
		pk, err := parsePrivateKey(key)
		if err != nil {
			return "", i18n.E("err.jwt.key_parse", err)
		}
		ecKey, ok := pk.(*ecdsa.PrivateKey)
		if !ok {
			return "", i18n.E("err.jwt.key_type_sign", AlgES256)
		}
		if ecKey.Curve != elliptic.P256() {
			return "", i18n.E("err.jwt.curve")
		}
		sum := sha256.Sum256([]byte(input))
		r, s, err := ecdsa.Sign(rand.Reader, ecKey, sum[:])
		if err != nil {
			return "", i18n.E("err.jwt.sign_failed", err)
		}
		sig = make([]byte, 64)
		r.FillBytes(sig[:32])
		s.FillBytes(sig[32:])
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func pemBlock(typ string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}))
}

// GenerateKey 生成算法对应的密钥：HS256 为 32 字节随机共享密钥（Base64URL），
// RS256 为 2048 位 RSA 密钥对，ES256 为 P-256 密钥对，均输出 PEM。
func GenerateKey(alg string) (KeyPair, error) {
	switch strings.TrimSpace(alg) {
	case AlgHS256:
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return KeyPair{}, i18n.E("err.jwt.keygen_failed", err)
		}
		secret := base64.RawURLEncoding.EncodeToString(buf)
		return KeyPair{Algorithm: AlgHS256, Private: secret, Public: secret}, nil
	case AlgRS256:
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return KeyPair{}, i18n.E("err.jwt.keygen_failed", err)
		}
		privDER, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			return KeyPair{}, i18n.E("err.jwt.keygen_failed", err)
		}
		pubDER, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
		if err != nil {
			return KeyPair{}, i18n.E("err.jwt.keygen_failed", err)
		}
		return KeyPair{Algorithm: AlgRS256, Private: pemBlock("PRIVATE KEY", privDER), Public: pemBlock("PUBLIC KEY", pubDER)}, nil
	case AlgES256:
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return KeyPair{}, i18n.E("err.jwt.keygen_failed", err)
		}
		privDER, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			return KeyPair{}, i18n.E("err.jwt.keygen_failed", err)
		}
		pubDER, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
		if err != nil {
			return KeyPair{}, i18n.E("err.jwt.keygen_failed", err)
		}
		return KeyPair{Algorithm: AlgES256, Private: pemBlock("PRIVATE KEY", privDER), Public: pemBlock("PUBLIC KEY", pubDER)}, nil
	default:
		return KeyPair{}, i18n.E("err.jwt.alg_unsupported", alg)
	}
}
