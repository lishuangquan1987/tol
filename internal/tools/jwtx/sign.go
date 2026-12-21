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
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"hash"
	"math/big"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// 支持的签名算法。
const (
	AlgHS256 = "HS256"
	AlgHS384 = "HS384"
	AlgHS512 = "HS512"
	AlgRS256 = "RS256"
	AlgRS384 = "RS384"
	AlgRS512 = "RS512"
	AlgES256 = "ES256"
	AlgES384 = "ES384"
	AlgES512 = "ES512"
	AlgPS256 = "PS256"
	AlgPS384 = "PS384"
	AlgPS512 = "PS512"
)

// Algs 列出支持验签与签发的算法，界面按此顺序展示。
var Algs = []string{AlgHS256, AlgHS384, AlgHS512, AlgRS256, AlgRS384, AlgRS512, AlgES256, AlgES384, AlgES512, AlgPS256, AlgPS384, AlgPS512}

// KeyPair 是生成的密钥：HMAC 系列 Private 与 Public 为同一个共享密钥；
// 其它算法为 PEM 编码的私钥与公钥。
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

type algSpec struct {
	family string // HS / RS / ES / PS
	hash   crypto.Hash
	newH   func() hash.Hash
	curve  elliptic.Curve
	keyLen int // ES 签名分量字节数
}

func lookupAlg(alg string) (algSpec, bool) {
	// JWT 的 alg 是大小写敏感的 ASCII 字符串（RFC 7515）；lookupAlg 按精确值匹配。
	switch alg {
	case AlgHS256:
		return algSpec{family: "HS", hash: crypto.SHA256, newH: sha256.New}, true
	case AlgHS384:
		return algSpec{family: "HS", hash: crypto.SHA384, newH: sha512.New384}, true
	case AlgHS512:
		return algSpec{family: "HS", hash: crypto.SHA512, newH: sha512.New}, true
	case AlgRS256:
		return algSpec{family: "RS", hash: crypto.SHA256, newH: sha256.New}, true
	case AlgRS384:
		return algSpec{family: "RS", hash: crypto.SHA384, newH: sha512.New384}, true
	case AlgRS512:
		return algSpec{family: "RS", hash: crypto.SHA512, newH: sha512.New}, true
	case AlgPS256:
		return algSpec{family: "PS", hash: crypto.SHA256, newH: sha256.New}, true
	case AlgPS384:
		return algSpec{family: "PS", hash: crypto.SHA384, newH: sha512.New384}, true
	case AlgPS512:
		return algSpec{family: "PS", hash: crypto.SHA512, newH: sha512.New}, true
	case AlgES256:
		return algSpec{family: "ES", hash: crypto.SHA256, newH: sha256.New, curve: elliptic.P256(), keyLen: 32}, true
	case AlgES384:
		return algSpec{family: "ES", hash: crypto.SHA384, newH: sha512.New384, curve: elliptic.P384(), keyLen: 48}, true
	case AlgES512:
		return algSpec{family: "ES", hash: crypto.SHA512, newH: sha512.New, curve: elliptic.P521(), keyLen: 66}, true
	}
	return algSpec{}, false
}

func hashBytes(spec algSpec, data []byte) []byte {
	h := spec.newH()
	h.Write(data)
	return h.Sum(nil)
}

// isPEMKey 判断密钥文本是否像 PEM 公私钥 / 证书：HMAC 只能使用共享密钥，
// 防止把 RSA 公钥当 HMAC 密钥造成算法混淆。
func isPEMKey(key string) bool {
	return strings.Contains(key, "-----BEGIN ")
}

// Verify 用显式指定的期望算法校验签名：HMAC 系列使用共享密钥；
// 非对称算法使用 PEM 公钥或证书。不再信任 header 里的 alg 自动选算法，
// 且 header alg 必须与 expectedAlg 完全一致；签名不匹配返回 (false, nil)。
func Verify(token, key, expectedAlg string) (bool, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return false, i18n.E("err.jwt.empty")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false, i18n.E("err.jwt.parts", len(parts))
	}
	expected := strings.TrimSpace(expectedAlg)
	if expected == "" {
		return false, i18n.E("err.jwt.verify_alg_required")
	}
	spec, ok := lookupAlg(expected)
	if !ok {
		return false, i18n.E("err.jwt.alg_unsupported", expected)
	}
	tok, err := Decode(token)
	if err != nil {
		return false, err
	}
	// 与 header 中的 alg 精确比较（区分大小写、不做 trim）：`hs256` / `HS256 `
	// 等非规范写法一律拒绝，不能当作 HS256 接受。
	if tok.Algorithm != expected {
		return false, i18n.E("err.jwt.alg_mismatch", tok.Algorithm, expected)
	}
	if spec.family == "HS" {
		if strings.TrimSpace(key) == "" {
			return false, i18n.E("err.jwt.secret_empty")
		}
		if isPEMKey(key) {
			return false, i18n.E("err.jwt.hmac_pem")
		}
		mac := hmac.New(spec.newH, []byte(key))
		mac.Write([]byte(signedInput(parts)))
		sig, err := decodeSegment(parts[2])
		if err != nil {
			return false, nil
		}
		return hmac.Equal(mac.Sum(nil), sig), nil
	}
	if strings.TrimSpace(key) == "" {
		return false, i18n.E("err.jwt.key_empty")
	}
	pub, err := parsePublicKey(key)
	if err != nil {
		return false, i18n.E("err.jwt.key_parse", err)
	}
	sig, err := decodeSegment(parts[2])
	if err != nil {
		return false, nil
	}
	switch spec.family {
	case "RS", "PS":
		rsaPub, ok := pub.(*rsa.PublicKey)
		if !ok {
			return false, i18n.E("err.jwt.key_type", tok.Algorithm)
		}
		sum := hashBytes(spec, []byte(signedInput(parts)))
		if spec.family == "RS" {
			return rsa.VerifyPKCS1v15(rsaPub, spec.hash, sum, sig) == nil, nil
		}
		return rsa.VerifyPSS(rsaPub, spec.hash, sum, sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash}) == nil, nil
	case "ES":
		ecPub, ok := pub.(*ecdsa.PublicKey)
		if !ok {
			return false, i18n.E("err.jwt.key_type", tok.Algorithm)
		}
		if ecPub.Curve != spec.curve {
			return false, i18n.E("err.jwt.curve", tok.Algorithm)
		}
		if len(sig) != spec.keyLen*2 {
			return false, nil
		}
		r := new(big.Int).SetBytes(sig[:spec.keyLen])
		s := new(big.Int).SetBytes(sig[spec.keyLen:])
		sum := hashBytes(spec, []byte(signedInput(parts)))
		return ecdsa.Verify(ecPub, sum, r, s), nil
	}
	return false, i18n.E("err.jwt.alg_unsupported", tok.Algorithm)
}

// Sign 签发 JWT。claims 必须是 JSON 对象（保留原始键顺序与数字写法）；
// alg 支持 HS/RS/ES/PS 系列（256/384/512），key 为共享密钥或 PEM 私钥。
func Sign(claims, alg, key string) (string, error) {
	alg = strings.ToUpper(strings.TrimSpace(alg))
	spec, ok := lookupAlg(alg)
	if !ok {
		return "", i18n.E("err.jwt.alg_unsupported", alg)
	}
	raw := strings.TrimSpace(claims)
	if raw == "" {
		return "", i18n.E("err.jwt.claims_empty")
	}
	// claims 必须是 JSON 对象：null / 数组 / 标量都拒绝（json.Unmarshal 到 map 时
	// null 会静默成功，因此用 decodeObject 显式检查顶层为 '{'）。
	if _, err := decodeObject([]byte(raw)); err != nil {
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
	if spec.family == "HS" {
		if strings.TrimSpace(key) == "" {
			return "", i18n.E("err.jwt.secret_empty")
		}
		if isPEMKey(key) {
			return "", i18n.E("err.jwt.hmac_pem")
		}
		mac := hmac.New(spec.newH, []byte(key))
		mac.Write([]byte(input))
		sig = mac.Sum(nil)
	} else {
		if strings.TrimSpace(key) == "" {
			return "", i18n.E("err.jwt.private_empty")
		}
		pk, err := parsePrivateKey(key)
		if err != nil {
			return "", i18n.E("err.jwt.key_parse", err)
		}
		sum := hashBytes(spec, []byte(input))
		switch spec.family {
		case "RS":
			rsaKey, ok := pk.(*rsa.PrivateKey)
			if !ok {
				return "", i18n.E("err.jwt.key_type_sign", alg)
			}
			s, err := rsa.SignPKCS1v15(rand.Reader, rsaKey, spec.hash, sum)
			if err != nil {
				return "", i18n.E("err.jwt.sign_failed", err)
			}
			sig = s
		case "PS":
			rsaKey, ok := pk.(*rsa.PrivateKey)
			if !ok {
				return "", i18n.E("err.jwt.key_type_sign", alg)
			}
			s, err := rsa.SignPSS(rand.Reader, rsaKey, spec.hash, sum, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
			if err != nil {
				return "", i18n.E("err.jwt.sign_failed", err)
			}
			sig = s
		case "ES":
			ecKey, ok := pk.(*ecdsa.PrivateKey)
			if !ok {
				return "", i18n.E("err.jwt.key_type_sign", alg)
			}
			if ecKey.Curve != spec.curve {
				return "", i18n.E("err.jwt.curve", alg)
			}
			r, s, err := ecdsa.Sign(rand.Reader, ecKey, sum)
			if err != nil {
				return "", i18n.E("err.jwt.sign_failed", err)
			}
			sig = make([]byte, spec.keyLen*2)
			r.FillBytes(sig[:spec.keyLen])
			s.FillBytes(sig[spec.keyLen:])
		}
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func pemBlock(typ string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}))
}

// GenerateKey 生成算法对应的密钥：HMAC 系列为 32/48/64 字节随机共享密钥
// （Base64URL），RS/PS 系列为 2048 位 RSA 密钥对，ES 系列为对应曲线密钥对。
func GenerateKey(alg string) (KeyPair, error) {
	alg = strings.ToUpper(strings.TrimSpace(alg))
	spec, ok := lookupAlg(alg)
	if !ok {
		return KeyPair{}, i18n.E("err.jwt.alg_unsupported", alg)
	}
	if spec.family == "HS" {
		size := 32
		switch alg {
		case AlgHS384:
			size = 48
		case AlgHS512:
			size = 64
		}
		buf := make([]byte, size)
		if _, err := rand.Read(buf); err != nil {
			return KeyPair{}, i18n.E("err.jwt.keygen_failed", err)
		}
		secret := base64.RawURLEncoding.EncodeToString(buf)
		return KeyPair{Algorithm: alg, Private: secret, Public: secret}, nil
	}
	if spec.family == "RS" || spec.family == "PS" {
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
		return KeyPair{Algorithm: alg, Private: pemBlock("PRIVATE KEY", privDER), Public: pemBlock("PUBLIC KEY", pubDER)}, nil
	}
	k, err := ecdsa.GenerateKey(spec.curve, rand.Reader)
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
	return KeyPair{Algorithm: alg, Private: pemBlock("PRIVATE KEY", privDER), Public: pemBlock("PUBLIC KEY", pubDER)}, nil
}
