//go:build linux

package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetAutostartLinuxXDGFile(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	oldExe := autostartExecutable
	defer func() { autostartExecutable = oldExe }()
	autostartExecutable = func() (string, error) { return "/opt/TOL App/tol", nil }

	if err := SetAutostart(true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	dest := filepath.Join(cfg, "autostart", "tol.desktop")
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read entry: %v", err)
	}
	if !strings.Contains(string(data), `Exec="/opt/TOL App/tol"`) || !strings.Contains(string(data), "Type=Application") {
		t.Fatalf("desktop entry = %q", data)
	}
	if st, err := os.Stat(dest); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("desktop entry mode = %v, %v; want 0600", st, err)
	}
	// 重复启用会覆盖旧文件（幂等）；禁用删除文件，重复禁用成功。
	if err := SetAutostart(true); err != nil {
		t.Fatalf("second enable: %v", err)
	}
	if err := SetAutostart(false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("desktop file still exists after disable: %v", err)
	}
	if err := SetAutostart(false); err != nil {
		t.Fatalf("disabling an absent file must succeed: %v", err)
	}
}
