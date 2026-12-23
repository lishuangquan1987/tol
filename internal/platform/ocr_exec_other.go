//go:build !windows && !js

package platform

import "os/exec"

func configureOCRCommand(*exec.Cmd) {}
