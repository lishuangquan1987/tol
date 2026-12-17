//go:build !js

package main

import (
	"os"

	"github.com/lishuangquan1987/tol/internal/cli"
)

// tryCLI 在带参数运行时走命令行子命令；无参数返回 false 打开桌面窗口。
func tryCLI(version string) bool {
	if len(os.Args) <= 1 {
		return false
	}
	code := cli.Run(os.Args[1:], version)
	os.Exit(code)
	return true
}
