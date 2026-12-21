package vaultx

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/tools/cryptox"
)

// withTempConfig 把 os.UserConfigDir 指向当前测试的临时目录。
func withTempConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	return dir
}

func TestVaultV2EnvelopeRoundTripAndTamper(t *testing.T) {
	withTempConfig(t)
	entries := []Entry{{ID: "1", Title: "GitHub", Username: "me", Password: "super-secret", Note: "note"}}
	if err := Save("master-pass", entries); err != nil {
		t.Fatalf("save: %v", err)
	}
	p, err := FilePath()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"super-secret", "master-pass", "GitHub"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("encrypted file leaked plaintext %q: %s", leak, raw)
		}
	}
	var env vaultEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("envelope is not JSON: %v (%s)", err, raw)
	}
	if env.Magic != vaultMagic || env.Version != vaultVersion || env.KDF != vaultKDF || env.Iterations != vaultKDFIterations {
		t.Fatalf("unexpected envelope header: %+v", env)
	}
	salt, err := base64.StdEncoding.DecodeString(env.Salt)
	if err != nil || len(salt) != vaultSaltLen {
		t.Fatalf("salt len=%d err=%v", len(salt), err)
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm()&0o077 != 0 {
			t.Fatalf("vault file mode = %o, want no group/other bits", st.Mode().Perm())
		}
	}

	got, err := Load("master-pass")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !reflect.DeepEqual(got, entries) {
		t.Fatalf("roundtrip mismatch: %+v", got)
	}
	if _, err := Load("wrong-pass"); err != ErrLocked {
		t.Fatalf("wrong pass err = %v, want ErrLocked", err)
	}

	// 两次保存必须用不同随机盐 / nonce / 密文。
	if err := Save("master-pass", entries); err != nil {
		t.Fatal(err)
	}
	raw2, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var env2 vaultEnvelope
	if err := json.Unmarshal(raw2, &env2); err != nil {
		t.Fatal(err)
	}
	if env2.Salt == env.Salt || env2.Ciphertext == env.Ciphertext {
		t.Fatal("two saves reused salt or ciphertext")
	}

	// 篡改密文 / KDF 参数 / 版本都统一 ErrLocked，且不会写坏文件。
	tampered := env2
	tampered.Ciphertext = base64.StdEncoding.EncodeToString([]byte("tampered-ciphertext"))
	tb, _ := json.Marshal(tampered)
	if err := os.WriteFile(p, tb, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load("master-pass"); err != ErrLocked {
		t.Fatalf("tampered ciphertext err = %v, want ErrLocked", err)
	}
	tampered = env2
	tampered.Iterations = 1
	tb, _ = json.Marshal(tampered)
	if err := os.WriteFile(p, tb, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load("master-pass"); err != ErrLocked {
		t.Fatalf("tampered iterations err = %v, want ErrLocked", err)
	}
	tampered = env2
	tampered.Version = 99
	tb, _ = json.Marshal(tampered)
	if err := os.WriteFile(p, tb, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load("master-pass"); err != ErrLocked {
		t.Fatalf("tampered version err = %v, want ErrLocked", err)
	}
	// 清除非法头后正确密文仍可加载。
	if err := os.WriteFile(p, raw2, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load("master-pass"); err != nil {
		t.Fatalf("reload after restoring valid envelope: %v", err)
	}
}

func TestVaultLegacyEnvelopeMigratesOnLoad(t *testing.T) {
	withTempConfig(t)
	entries := []Entry{{ID: "legacy-1", Title: "Legacy", Username: "u", Password: "p"}}
	vf := vaultFile{Sentinel: sentinel, Entries: entries}
	legacy, err := cryptox.EncryptGCM("legacy-pass", mustJSON(vf))
	if err != nil {
		t.Fatal(err)
	}
	p, err := FilePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load("wrong-pass"); err != ErrLocked {
		t.Fatalf("wrong legacy pass err = %v, want ErrLocked", err)
	}
	still, _ := os.ReadFile(p)
	if string(still) != legacy {
		t.Fatal("failed legacy unlock must not rewrite the file")
	}
	got, err := Load("legacy-pass")
	if err != nil {
		t.Fatalf("legacy load: %v", err)
	}
	if !reflect.DeepEqual(got, entries) {
		t.Fatalf("legacy entries = %+v", got)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var env vaultEnvelope
	if err := json.Unmarshal(after, &env); err != nil || env.Magic != vaultMagic || env.Version != vaultVersion {
		t.Fatalf("legacy vault was not migrated to v2: err=%v %s", err, after)
	}
	if strings.Contains(string(after), "Legacy") || strings.Contains(string(after), "legacy-pass") {
		t.Fatalf("migrated v2 file leaked plaintext: %s", after)
	}
	got2, err := Load("legacy-pass")
	if err != nil || !reflect.DeepEqual(got2, entries) {
		t.Fatalf("reload migrated vault: entries=%+v err=%v", got2, err)
	}
}

// withTempVault 把密码箱文件重定向到临时目录（FilePath 依赖 UserConfigDir，
// 测试里不能动真实配置，改为直接测 Save/Load + 独立路径函数）。
func TestUpsertAddAndUpdate(t *testing.T) {
	var entries []Entry
	entries, err := Upsert(entries, Entry{Title: "GitHub", Username: "me", Password: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ID == "" || entries[0].UpdatedAt == "" {
		t.Fatalf("entries=%+v", entries)
	}
	id := entries[0].ID
	entries, err = Upsert(entries, Entry{ID: id, Title: "GitHub", Username: "me2", Password: "p2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Username != "me2" {
		t.Fatalf("update failed: %+v", entries)
	}
}

func TestRemove(t *testing.T) {
	entries := []Entry{{ID: "a", Title: "x"}, {ID: "b", Title: "y"}}
	got, ok := Remove(entries, "a")
	if !ok || len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
	if _, ok := Remove(entries, "zzz"); ok {
		t.Error("删除不存在的 ID 应返回 false")
	}
}

func TestSearch(t *testing.T) {
	entries := []Entry{
		{ID: "1", Title: "GitHub", Username: "me", URL: "https://github.com"},
		{ID: "2", Title: "淘宝", Username: "user@taobao.com"},
		{ID: "3", Title: "Note", Note: "contains SECRET"},
	}
	if got := Search(entries, "git"); len(got) != 1 || got[0].ID != "1" {
		t.Errorf("git: %+v", got)
	}
	if got := Search(entries, "SECRET"); len(got) != 1 || got[0].ID != "3" {
		t.Errorf("SECRET(note): %+v", got)
	}
	if got := Search(entries, "TAOBAO"); len(got) != 1 || got[0].ID != "2" {
		t.Errorf("大小写不敏感: %+v", got)
	}
	if got := Search(entries, ""); len(got) != 3 {
		t.Errorf("空关键字应返回全部: %+v", got)
	}
}

func TestValidateEntry(t *testing.T) {
	if err := validateEntry(Entry{Title: ""}); err == nil {
		t.Error("无标题应报错")
	}
	long := strings.Repeat("x", MaxFieldLen+1)
	if err := validateEntry(Entry{Title: "t", Password: long}); err == nil {
		t.Error("超长字段应报错")
	}
}

func TestRoundTrip(t *testing.T) {
	// 加密 → 解密往返（不经文件，直接验证 cryptox 层 + sentinel 结构）
	entries := []Entry{{ID: "1", Title: "GitHub", Password: "p"}}
	vf := vaultFile{Sentinel: sentinel, Entries: entries}
	enc, err := cryptox.EncryptGCM("pass", mustJSON(vf))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := cryptox.DecryptGCM("pass", enc)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if !strings.Contains(plain, sentinel) {
		t.Error("sentinel missing")
	}
	// 错误口令解密必须失败
	if _, err := cryptox.DecryptGCM("wrong", enc); err == nil {
		t.Error("错误口令应解密失败")
	}
}

func TestFilePath(t *testing.T) {
	p, err := FilePath()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(p, filepath.Join("tol", "vault.enc")) {
		t.Errorf("path=%q", p)
	}
	if _, err := os.Stat(filepath.Dir(p)); err == nil {
		_ = os.Remove(p) // 不主动建目录，只验证路径拼接
	}
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}
