//go:build !js

package ui

// init 在 ui 测试进程启动时把开机启动的系统读写替换为内存桩：任何 UI 用例（包括
// resetAllSettings、进入设置页时的登记自愈）都不会读写用户真实的 HKCU Run 项。
// 2026-12-23 实机排查：settings_ux_test 的 resetAllSettings 曾因未被替换而在运行
// `go test ./ui` 时删掉了用户真实的 TOL 开机启动项（前一个用例在共享临时偏好里留下
// autostart.enabled=true）。这里从进程级兜底；单个用例仍可自行替换并恢复来校验调用参数。
func init() {
	setAutostart = func(bool) error { return nil }
	autostartRegistered = func() (string, bool) { return "", false }
}
