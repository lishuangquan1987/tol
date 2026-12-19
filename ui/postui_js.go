//go:build js && wasm

package ui

// Web 构建没有独立主线程 UI 图（交互都在浏览器事件循环里，信号写入本身
// 就在主线程语义下），postUI 直接同步执行。
func (a *App) postUI(fn func()) { fn() }
