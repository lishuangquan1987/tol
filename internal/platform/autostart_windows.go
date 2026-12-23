//go:build windows

package platform

import (
	"errors"

	"golang.org/x/sys/windows/registry"

	"github.com/lishuangquan1987/tol/internal/i18n"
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
		want := windowsAutostartCommand(exe)
		if err := k.SetStringValue(autostartValueName, want); err != nil {
			return err
		}
		// 写入后立即读回校验：安全软件 / 注册表虚拟化偶尔会让写入看起来成功、值却没落下，
		// 或命令与预期不符；此时必须报失败，让设置页回滚开关，不能假装已登记。
		if got, _, err := k.GetStringValue(autostartValueName); err != nil || got != want {
			return i18n.E("err.platform.autostart_unverified")
		}
		return nil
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

func autostartRegistered() (string, bool) {
	k, err := registry.OpenKey(autostartRegistryRoot, autostartRegistryPath, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	s, _, err := k.GetStringValue(autostartValueName)
	if err != nil {
		return "", false
	}
	return s, true
}

// StartupApproved\Run 由资源管理器在登录时写入：首字节 02 为启用、03 为用户在
// 「启动应用」里禁用。没有条目视为启用（尚未经历过登录）。
var startupApprovedRunPath = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`

func autostartBlocked() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, startupApprovedRunPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	b, _, err := k.GetBinaryValue(autostartValueName)
	if err != nil || len(b) == 0 {
		return false
	}
	return b[0] == 3
}
