//go:build windows && !js

package platform

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows 原生 ICMP：起 256 个 ping.exe 子进程在企业安全软件下会退化到 5–10 秒，
// IcmpSendEcho 无需管理员权限、不起进程，/24 实测亚秒级完成。

var (
	modiphlpapi         = windows.NewLazySystemDLL("iphlpapi.dll")
	procIcmpCreateFile  = modiphlpapi.NewProc("IcmpCreateFile")
	procIcmpCloseHandle = modiphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSendEcho    = modiphlpapi.NewProc("IcmpSendEcho")
)

const (
	icmpRequestSize  = 32
	icmpReplyBufSize = 4096
)

// errICMPUnavailable 表示原生 ICMP 基础设施不可用（DLL 缺失 / 句柄创建失败），
// 调用方应回退系统 ping。主机不回复不是错误。
var errICMPUnavailable = errors.New("platform: native ICMP unavailable")

// icmpPing 用 iphlpapi 的 IcmpSendEcho 发一次 ICMP echo 并等待回复（阻塞至多
// timeoutMS 毫秒，无法中途取消）。返回往返耗时与是否存活。仅支持 IPv4。
func icmpPing(ip netip.Addr, timeoutMS int) (time.Duration, bool, error) {
	if !ip.Is4() {
		return 0, false, errICMPUnavailable
	}
	handle, _, _ := procIcmpCreateFile.Call()
	if handle == 0 || handle == ^uintptr(0) { // NULL / INVALID_HANDLE_VALUE
		return 0, false, errICMPUnavailable
	}
	defer procIcmpCloseHandle.Call(handle)

	var request [icmpRequestSize]byte
	for i := range request {
		request[i] = 'a'
	}
	b := ip.As4()
	dest := binary.LittleEndian.Uint32(b[:]) // IPAddr 是主机序的 IPv4 数值
	reply := make([]byte, icmpReplyBufSize)
	ret, _, _ := procIcmpSendEcho.Call(
		handle,
		uintptr(dest),
		uintptr(unsafe.Pointer(&request[0])),
		uintptr(icmpRequestSize),
		0, // RequestOptions：默认 TTL
		uintptr(unsafe.Pointer(&reply[0])),
		uintptr(len(reply)),
		uintptr(timeoutMS),
	)
	if ret == 0 {
		// 无回复：超时 / 目标不可达（不是基础设施错误）。
		return 0, false, nil
	}
	if len(reply) < 12 {
		return 0, false, nil
	}
	// ICMP_ECHO_REPLY 布局只读前 12 字节即可：Address(4) Status(4) RoundTripTime(4)。
	status := binary.LittleEndian.Uint32(reply[4:8])
	rtt := time.Duration(binary.LittleEndian.Uint32(reply[8:12])) * time.Millisecond
	return rtt, status == 0, nil // status 0 = IP_SUCCESS
}
