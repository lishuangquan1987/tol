//go:build js && wasm

package main

// setupUpdater 在 Web 端不做任何事：浏览器版由 Pages 随每次 Release 自动
// 更新，没有可替换的本地安装，MyGo 的自我更新在 Web 上不可用。
func setupUpdater() {}
