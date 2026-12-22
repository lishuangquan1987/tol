//go:build linux

package platform

import (
	"errors"
	"os"
)

// SetAutostart 写 / 删除 $XDG_CONFIG_HOME/autostart/tol.desktop；不存在时禁用视为成功。
func SetAutostart(enabled bool) error {
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dest := linuxAutostartPath(dir)
	if !enabled {
		if err := os.Remove(dest); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := autostartExecutable()
	if err != nil {
		return err
	}
	return writeAutostartFileAtomic(dest, []byte(linuxAutostartEntry(exe)))
}

func autostartRegistered() (string, bool) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", false
	}
	dest := linuxAutostartPath(dir)
	if _, err := os.Stat(dest); err != nil {
		return "", false
	}
	return dest, true
}
