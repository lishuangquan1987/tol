package cryptox

import (
	"crypto/hmac"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestHMACVectors(t *testing.T) {
	// RFC 4231 Test Case 1（key = 0x0b × 20，data = "Hi There"）
	key := strings.Repeat("\x0b", 20)
	vectors := []struct {
		algo string
		want string
	}{
		{"sha256", "b0344c61d8db38535ca8afceaf0bf12b881dc200c9833da726e9376c2e32cff7"},
		{"sha512", "87aa7cdea5ef619d4ff0b4241a1d6cb02379f4e2ce4ec2787ad0b30545e17cdedaa833b7d6b8a702038b274eaea3f4e4be9d914eeb61f1702e696c203a126854"},
		{"sha1", "b617318655057264e28bc0b6fb378c8ef146be00"},
	}
	for _, v := range vectors {
		hexDigest, _, err := HMACResult(v.algo, key, "Hi There")
		if err != nil {
			t.Fatalf("%s: %v", v.algo, err)
		}
		if hexDigest != v.want {
			t.Errorf("%s = %s, want %s", v.algo, hexDigest, v.want)
		}
	}
	// RFC 2202 MD5 test case 1
	mac := hmac.New(md5.New, []byte(strings.Repeat("\x0b", 16)))
	_, _ = mac.Write([]byte("Hi There"))
	if got := hex.EncodeToString(mac.Sum(nil)); got != "9294727a3638bb1c13f48ef8158bfc9d" {
		t.Errorf("md5 vector = %s", got)
	}
	if hexDigest, b64, err := HMACResult("HMAC-SHA256", "k", "中文消息"); err != nil || hexDigest == "" || b64 == "" {
		t.Fatalf("HMACResult = %q %q %v", hexDigest, b64, err)
	}
	if _, _, err := HMACResult("sha3", "k", "m"); err == nil {
		t.Fatal("unknown algo should fail")
	} else {
		var ie *i18n.Error
		if !errors.As(err, &ie) || ie.Key != "err.cryptox.algo" {
			t.Fatalf("unknown algo err = %v", err)
		}
	}
	// 空密钥是合法 HMAC 输入
	if _, _, err := HMACResult("sha256", "", "msg"); err != nil {
		t.Fatalf("empty key: %v", err)
	}
}

func TestAESGCMRoundTripAndTamper(t *testing.T) {
	msg := "hello 世界 🔐\n第二行"
	ct1, err := EncryptGCM("correct horse battery staple", msg)
	if err != nil {
		t.Fatal(err)
	}
	ct2, err := EncryptGCM("correct horse battery staple", msg)
	if err != nil {
		t.Fatal(err)
	}
	if ct1 == ct2 {
		t.Fatal("random nonce should produce different ciphertexts")
	}
	plain, err := DecryptGCM("correct horse battery staple", ct1)
	if err != nil || plain != msg {
		t.Fatalf("decrypt = %q, %v", plain, err)
	}
	if _, err := DecryptGCM("wrong pass", ct1); err == nil || !hasKey(err, "err.cryptox.decrypt_failed") {
		t.Fatalf("wrong pass err = %v", err)
	}
	// 篡改密文最后一个字节应认证失败
	raw, err := base64.StdEncoding.DecodeString(ct1)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 0x01
	if _, err := DecryptGCM("correct horse battery staple", base64.StdEncoding.EncodeToString(raw)); err == nil {
		t.Fatal("tampered ciphertext should fail")
	}
	if _, err := DecryptGCM("p", "not-base64!!!"); err == nil || !hasKey(err, "err.cryptox.decrypt_failed") {
		t.Fatalf("bad base64 err = %v", err)
	}
	if _, err := DecryptGCM("p", "AAAA"); err == nil || !hasKey(err, "err.cryptox.decrypt_failed") {
		t.Fatalf("short ciphertext err = %v", err)
	}
	if _, err := EncryptGCM("", "x"); err == nil || !hasKey(err, "err.cryptox.need_pass") {
		t.Fatalf("empty pass err = %v", err)
	}
	if _, err := DecryptGCM("", ct1); err == nil || !hasKey(err, "err.cryptox.need_pass") {
		t.Fatalf("empty pass decrypt err = %v", err)
	}
	// 空明文往返
	ctEmpty, err := EncryptGCM("p", "")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := DecryptGCM("p", ctEmpty); err != nil || out != "" {
		t.Fatalf("empty plain = %q, %v", out, err)
	}
}

func hasKey(err error, key string) bool {
	var ie *i18n.Error
	return errors.As(err, &ie) && ie.Key == key
}

func TestNewRandomKey(t *testing.T) {
	k1, err := NewRandomKey()
	if err != nil {
		t.Fatal(err)
	}
	k2, err := NewRandomKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(k1) < 40 || k1 == k2 {
		t.Fatalf("keys = %q / %q", k1, k2)
	}
}
