//go:build darwin

package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

var autostartLaunchctl = func(args ...string) error {
	out, err := exec.Command("launchctl", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl %s: %s: %w", strings.Join(args, " "), strings.TrimSpace(string(out)), err)
	}
	return nil
}

// SetAutostart 写当前用户 LaunchAgent；启用时只写文件，不立即 bootstrap，
// 避免用户刚打开开关就被 launchd 再启动一个 TOL。禁用时移除前尽力 bootout。
func SetAutostart(enabled bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dest := darwinAutostartPath(home)
	if !enabled {
		if _, err := os.Stat(dest); err == nil {
			_ = autostartLaunchctl("bootout", fmt.Sprintf("gui/%d", os.Getuid()), dest)
		}
		if err := os.Remove(dest); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := autostartExecutable()
	if err != nil {
		return err
	}
	plist := darwinAutostartPlist(darwinAutostartProgramArgs(exe))
	return writeAutostartFileAtomic(dest, []byte(plist))
}

func autostartRegistered() (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	dest := darwinAutostartPath(home)
	if _, err := os.Stat(dest); err != nil {
		return "", false
	}
	return dest, true
}
