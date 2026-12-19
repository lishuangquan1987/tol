// Package cryptox 提供 HMAC 摘要计算与 AES-256-GCM 本地加解密。
package cryptox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"hash"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// HMACAlgos 是界面可选的算法顺序（第一个为默认算法）。
var HMACAlgos = []string{"sha256", "sha512", "sha1", "md5"}

func hmacHash(algo string) func() hash.Hash {
	switch strings.ToLower(strings.TrimSpace(algo)) {
	case "sha256", "hmac-sha256":
		return sha256.New
	case "sha512", "hmac-sha512":
		return sha512.New
	case "sha1", "hmac-sha1":
		return sha1.New
	case "md5", "hmac-md5":
		return md5.New
	}
	return nil
}

// HMAC 计算 key 对 msg 的 HMAC 摘要。
func HMAC(algo, key, msg string) ([]byte, error) {
	h := hmacHash(algo)
	if h == nil {
		return nil, i18n.E("err.cryptox.algo", algo)
	}
	mac := hmac.New(h, []byte(key))
	_, _ = mac.Write([]byte(msg))
	return mac.Sum(nil), nil
}

// HMACResult 返回 HMAC 摘要的十六进制与 Base64 文本。
func HMACResult(algo, key, msg string) (hexDigest, b64Digest string, err error) {
	sum, err := HMAC(algo, key, msg)
	if err != nil {
		return "", "", err
	}
	return hex.EncodeToString(sum), base64.StdEncoding.EncodeToString(sum), nil
}

func deriveKey(pass string) []byte {
	sum := sha256.Sum256([]byte(pass))
	return sum[:]
}

// EncryptGCM 用口令（经 SHA-256 派生 AES-256 密钥）加密明文，
// 返回 Base64(nonce || 密文 || 认证标签)。每次调用使用新的随机 nonce。
func EncryptGCM(pass, plaintext string) (string, error) {
	if pass == "" {
		return "", i18n.E("err.cryptox.need_pass")
	}
	block, err := aes.NewCipher(deriveKey(pass))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

// DecryptGCM 解密 EncryptGCM 的输出；密文损坏、被篡改或口令错误统一报“解密失败”。
func DecryptGCM(pass, ciphertext string) (string, error) {
	if pass == "" {
		return "", i18n.E("err.cryptox.need_pass")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(ciphertext))
	if err != nil {
		return "", i18n.E("err.cryptox.decrypt_failed")
	}
	block, err := aes.NewCipher(deriveKey(pass))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize()+gcm.Overhead() {
		return "", i18n.E("err.cryptox.decrypt_failed")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", i18n.E("err.cryptox.decrypt_failed")
	}
	return string(plain), nil
}

// NewRandomKey 生成 32 字节随机密钥（URL-safe Base64 文本），供界面生成随机口令。
func NewRandomKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
