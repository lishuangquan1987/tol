package ui

import (
	"context"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/tools/netscan"
)

// netscanMaxRows 是结果列表的单次显示上限：存活主机 / 开放端口超过它时只渲染
// 前 1000 行并提示「其余见复制结果」，避免超大结果把页面撑爆。
const netscanMaxRows = 1000

// netscanState 是网络扫描页的全部界面状态（仅主线程读写；后台 goroutine 只通过
// postUI 回调写信号）。rev 驱动两个扫描卡的动态区域重建。
// 存活扫描与端口扫描是两个独立作业（可以一边 sweep 一边对已发现的主机扫端口），
// 各有 status：""（未开始）| "running" | "done" | "canceled"。
type netscanState struct {
	rev *mgo.Signal[int]

	targets  *mgo.Signal[string] // 存活扫描目标输入
	portIP   *mgo.Signal[string] // 端口扫描目标 IP
	portSpec *mgo.Signal[string] // 端口描述输入（留空 = 常用端口）

	// 存活扫描作业
	sweepStatus  string
	sweepGen     int
	sweepCancel  context.CancelFunc
	sweepStart   time.Time
	sweepHosts   []netscan.Host // 按完成顺序追加（渲染时按 IP 排序）
	sweepScanned int
	sweepTotal   int
	sweepStats   netscan.SweepStats
	sweepElapsed time.Duration
	sweepErrRaw  error // 输入校验 / 运行错误原文，渲染时按语言翻译

	// 端口扫描作业
	portStatus  string
	portGen     int
	portCancel  context.CancelFunc
	portTarget  string // 本次扫描的目标 IP
	portStart   time.Time
	portOpen    []netscan.Port // 开放端口（按完成顺序追加，渲染时按端口排序）
	portStats   netscan.PortStats
	portScanned int
	portTotal   int
	portElapsed time.Duration
	portErrRaw  error
}

func newNetscanState() netscanState {
	return netscanState{
		rev:      mgo.NewSignal(0),
		targets:  mgo.NewSignal(""),
		portIP:   mgo.NewSignal(""),
		portSpec: mgo.NewSignal(""),
	}
}

func (d *netscanState) touch() {
	if d.rev != nil {
		d.rev.Set(d.rev.Peek() + 1)
	}
}

// netscanFormatElapsed 把耗时渲染成语言无关的数据文本（截断到毫秒）。
func netscanFormatElapsed(d time.Duration) string {
	return d.Truncate(time.Millisecond).String()
}
