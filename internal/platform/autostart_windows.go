//go:build windows

package platform

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// 注册表根与路径是变量，便于单测重定向到临时键；生产值固定为当前用户 Run 键。
var (
	autostartRegistryRoot = registry.CURRENT_USER
	autostartRegistryPath = `Software\Microsoft\Windows\CurrentVersion\Run`
)

// SetAutostart 在 HKCU Run 写入 / 删除 TOL 登录项；只动当前用户、无需管理员权限。
func SetAutostart(enabled bool) error {
	exe, err := autostartExecutable()
	if err != nil {
		return err
	}
	if enabled {
		k, _, err := registry.CreateKey(autostartRegistryRoot, autostartRegistryPath, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		return k.SetStringValue(autostartValueName, windowsAutostartCommand(exe))
	}
	k, err := registry.OpenKey(autostartRegistryRoot, autostartRegistryPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(autostartValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
