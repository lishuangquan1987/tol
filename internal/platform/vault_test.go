//go:build !js

package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/tools/cryptox"
	"github.com/lishuangquan1987/tol/internal/tools/vaultx"
)

func setupTempVaultConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	return dir
}

func TestVaultFileRoundTripPermissionsAndTamper(t *testing.T) {
	dir := setupTempVaultConfig(t)
	p, err := VaultFilePath()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(filepath.Clean(p), filepath.Clean(dir)+string(filepath.Separator)) {
		t.Fatalf("vault path %q is outside temp dir %q", p, dir)
	}
	if !strings.HasSuffix(p, filepath.Join("tol", "vault.enc")) {
		t.Fatalf("unexpected vault path %q", p)
	}
	if VaultExists() {
		t.Fatal("vault should not exist before first save")
	}
	entries := []vaultx.Entry{{ID: "1", Title: "GitHub", Username: "me", Password: "super-secret", Note: "note"}}
	if err := VaultSave("master-pass", entries); err != nil {
		t.Fatalf("save: %v", err)
	}
	if !VaultExists() {
		t.Fatal("vault should exist after save")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"super-secret", "master-pass", "GitHub"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("encrypted file leaked plaintext %q", leak)
		}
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
	got, err := VaultLoad("master-pass")
	if err != nil || !reflect.DeepEqual(got, entries) {
		t.Fatalf("roundtrip = %+v, %v", got, err)
	}
	if _, err := VaultLoad("wrong-pass"); err != vaultx.ErrLocked {
		t.Fatalf("wrong pass err = %v, want ErrLocked", err)
	}
	still, _ := os.ReadFile(p)
	if string(still) != string(raw) {
		t.Fatal("failed unlock must not rewrite the file")
	}
	// 篡改密文后失败，且原文件内容不因解码失败被覆盖。
	var env map[string]any
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	env["ciphertext"] = "AAAA"
	tampered, _ := json.Marshal(env)
	if err := os.WriteFile(p, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VaultLoad("master-pass"); err != vaultx.ErrLocked {
		t.Fatalf("tampered err = %v, want ErrLocked", err)
	}
	if after, _ := os.ReadFile(p); string(after) != string(tampered) {
		t.Fatal("failed tamper unlock must leave file untouched")
	}
}

func TestVaultFileMigratesLegacyEnvelope(t *testing.T) {
	setupTempVaultConfig(t)
	entries := []vaultx.Entry{{ID: "legacy-1", Title: "Legacy", Username: "u", Password: "p"}}
	// 旧版密文是 cryptox.EncryptGCM(pass, JSON{vaultFile})，明文含固定 sentinel。
	plain := `{"sentinel":"tol-vault-ok-v1","entries":[{"id":"legacy-1","title":"Legacy","username":"u","password":"p","url":"","note":"","updatedAt":""}]}`
	legacy, err := cryptox.EncryptGCM("legacy-pass", plain)
	if err != nil {
		t.Fatal(err)
	}
	p, err := VaultFilePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VaultLoad("wrong-pass"); err != vaultx.ErrLocked {
		t.Fatalf("wrong legacy pass err = %v, want ErrLocked", err)
	}
	if still, _ := os.ReadFile(p); string(still) != legacy {
		t.Fatal("failed legacy unlock must not rewrite the file")
	}
	got, err := VaultLoad("legacy-pass")
	if err != nil || !reflect.DeepEqual(got, entries) {
		t.Fatalf("legacy load = %+v, %v", got, err)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if m, l, err := vaultx.Decode("legacy-pass", after); err != nil || l || !reflect.DeepEqual(m, entries) {
		t.Fatalf("legacy vault was not migrated to v2: legacy=%v err=%v entries=%+v", l, err, m)
	}
	if strings.Contains(string(after), "Legacy") || strings.Contains(string(after), "legacy-pass") {
		t.Fatalf("migrated v2 file leaked plaintext: %s", after)
	}
}

func TestVaultLoadMissingAndEmptyPass(t *testing.T) {
	setupTempVaultConfig(t)
	if got, err := VaultLoad("master-pass"); err != nil || len(got) != 0 {
		t.Fatalf("missing vault = %+v, %v; want empty vault", got, err)
	}
	if _, err := VaultLoad(""); err == nil {
		t.Fatal("empty master pass should return a localized error")
	}
}
