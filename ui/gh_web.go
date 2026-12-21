//go:build js && wasm

package ui

// gh_desktop 的 Web 降级桩：Web 构建不做网络代理桥，测速与 hosts 拉取
// 按钮在 UI 层已被 platform.IsDesktop() 分流隐藏，这里只提供占位实现。
func (a *App) runGhSpeed() {}

func (a *App) runGhHosts() {}

// ghSpeedResult 在 Web 构建中也被 App 的结构体字段引用，保留与桌面端相同的
// 形状；Web 不会实际产生测速数据（按钮隐藏，结果为 nil）。
type ghSpeedResult struct {
	Name   string
	MS     int
	Failed bool
}

// refreshGhActionTexts 在 Web 构建为占位：共享 gh.go 的 refreshGhTexts 会调用
// 它，但 Web 不展示桌面端测速 / hosts 结果。
func (a *App) refreshGhActionTexts() {}
