package ui

import "time"

// deferAuto 统一调度防抖自动任务：窗口 / Web 内用 MyGo 引擎计时器
// （Context.After，在窗口上下文内批量执行），只有无窗口上下文的单元测试才回退
// 到 Go 定时器 + postUI。回调执行前再校验 generation，过期任务直接丢弃。
func (a *App) deferAuto(delay time.Duration, seq int, gen *int, fn func()) {
	guarded := func() {
		if seq != *gen {
			return
		}
		fn()
	}
	if ctx := currentUIContext(); ctx != nil {
		ctx.After(delay, guarded)
		return
	}
	time.AfterFunc(delay, func() { a.postUI(guarded) })
}
