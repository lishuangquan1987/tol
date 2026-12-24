//go:build !windows && !js

package platform

import (
	"errors"
	"net/netip"
	"time"
)

// errICMPUnavailable 表示当前平台没有原生 ICMP 实现。
// Windows 以外的平台由 pingOneHost 直接走系统 ping，这个桩只用于满足编译。
var errICMPUnavailable = errors.New("platform: native ICMP unavailable")

// icmpPing 在非 Windows 平台不可用；pingOneHost 通过 runtime.GOOS 分支只会走
// 系统 ping。保留同签名桩，避免 netscan_ping.go 的通用实现无法在 Linux / macOS 编译。
func icmpPing(netip.Addr, int) (time.Duration, bool, error) {
	return 0, false, errICMPUnavailable
}
