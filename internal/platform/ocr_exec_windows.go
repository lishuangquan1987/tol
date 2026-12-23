//go:build windows && !js

package platform

import (
	"os/exec"
	"syscall"
)

// configureOCRCommand 隐藏 tesseract / 安装器的控制台窗口；不改变权限或提权行为。
func configureOCRCommand(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
}
