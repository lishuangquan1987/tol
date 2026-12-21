//go:build !js

package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMD5KeyFromPreferences(t *testing.T) {
	cases := []struct {
		name string
		data string
		want string
	}{
		{"normal", `{"store.theme":"dark","store.md5decrypt.key":"abc-123"}`, "abc-123"},
		{"trimmed", `{"store.md5decrypt.key":"  key-9  "}`, "key-9"},
		{"empty", `{"store.md5decrypt.key":""}`, ""},
		{"blank", `{"store.md5decrypt.key":"   "}`, ""},
		{"missing", `{"store.theme":"dark"}`, ""},
		{"non-string", `{"store.md5decrypt.key":123}`, ""},
		{"invalid-json", `{"store.md5decrypt.key":`, ""},
		{"empty-file", ``, ""},
		{"unrelated-store-key", `{"md5decrypt.key":"no-prefix"}`, ""},
	}
	for _, c := range cases {
		if got := md5KeyFromPreferences([]byte(c.data)); got != c.want {
			t.Errorf("%s: md5KeyFromPreferences = %q, want %q", c.name, got, c.want)
		}
	}
}

func writePrefs(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "preferences.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadMD5KeyFromConfigDir(t *testing.T) {
	// 桌面安装版使用 TOL 目录、CLI / 便携版使用 tol 目录，两者都要能读到。
	t.Run("TOL dir (installed app)", func(t *testing.T) {
		cfg := t.TempDir()
		writePrefs(t, filepath.Join(cfg, "TOL"), `{"store.md5decrypt.key":"from-TOL"}`)
		if got := readMD5KeyFromConfigDir(cfg); got != "from-TOL" {
			t.Fatalf("got %q, want from-TOL", got)
		}
	})
	t.Run("tol dir", func(t *testing.T) {
		cfg := t.TempDir()
		writePrefs(t, filepath.Join(cfg, "tol"), `{"store.md5decrypt.key":"from-tol"}`)
		if got := readMD5KeyFromConfigDir(cfg); got != "from-tol" {
			t.Fatalf("got %q, want from-tol", got)
		}
	})
	t.Run("identifier dir", func(t *testing.T) {
		cfg := t.TempDir()
		writePrefs(t, filepath.Join(cfg, "io.github.lishuangquan1987.tol"), `{"store.md5decrypt.key":"from-id"}`)
		if got := readMD5KeyFromConfigDir(cfg); got != "from-id" {
			t.Fatalf("got %q, want from-id", got)
		}
	})
	t.Run("tol without key falls through to TOL", func(t *testing.T) {
		cfg := t.TempDir()
		writePrefs(t, filepath.Join(cfg, "tol"), `{"store.theme":"dark"}`)
		writePrefs(t, filepath.Join(cfg, "TOL"), `{"store.md5decrypt.key":"from-TOL"}`)
		if got := readMD5KeyFromConfigDir(cfg); got != "from-TOL" {
			t.Fatalf("got %q, want from-TOL", got)
		}
	})
	t.Run("empty key falls through", func(t *testing.T) {
		cfg := t.TempDir()
		writePrefs(t, filepath.Join(cfg, "tol"), `{"store.md5decrypt.key":""}`)
		writePrefs(t, filepath.Join(cfg, "TOL"), `{"store.md5decrypt.key":"real-key"}`)
		if got := readMD5KeyFromConfigDir(cfg); got != "real-key" {
			t.Fatalf("got %q, want real-key", got)
		}
	})
	t.Run("missing dirs and corrupt files", func(t *testing.T) {
		cfg := t.TempDir()
		if got := readMD5KeyFromConfigDir(cfg); got != "" {
			t.Fatalf("empty config dir got %q", got)
		}
		writePrefs(t, filepath.Join(cfg, "tol"), `not json`)
		if got := readMD5KeyFromConfigDir(cfg); got != "" {
			t.Fatalf("corrupt prefs got %q", got)
		}
	})
}

// TestReadMD5DecryptKeyFromEnvConfigDir 通过各平台真实的用户配置目录环境变量
// （Windows APPDATA / macOS HOME / Linux XDG_CONFIG_HOME）写入 preferences.json，
// 验证 ReadMD5DecryptKey 入口在 CI runner（含 macOS / Windows）上可稳定读取，
// 且不依赖真实用户目录里的既有偏好。
func TestReadMD5DecryptKeyFromEnvConfigDir(t *testing.T) {
	base := t.TempDir()
	var dir string
	switch runtime.GOOS {
	case "windows":
		t.Setenv("APPDATA", base)
		t.Setenv("LOCALAPPDATA", base)
		dir = filepath.Join(base, "TOL")
	case "darwin":
		t.Setenv("HOME", base)
		dir = filepath.Join(base, "Library", "Application Support", "TOL")
	default:
		t.Setenv("XDG_CONFIG_HOME", base)
		t.Setenv("HOME", base)
		dir = filepath.Join(base, "TOL")
	}
	writePrefs(t, dir, `{"store.theme":"dark","store.md5decrypt.key":"env-key"}`)
	if got := ReadMD5DecryptKey(); got != "env-key" {
		t.Fatalf("ReadMD5DecryptKey under env config dir = %q, want env-key", got)
	}
}
