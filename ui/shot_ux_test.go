package ui

import (
	"testing"

	mgo "github.com/egoist/mygo/ui"
)

func TestShotHotkeyStatusKey(t *testing.T) {
	a := &App{
		shotKeySig: mgo.NewSignal(mgo.KeyShortcut{}),
		shotKeyErr: mgo.NewSignal(""),
	}
	if got := a.shotHotkeyStatusKey(); got != "shot.status_none" {
		t.Fatalf("zero shortcut status = %q", got)
	}
	shortcut, err := mgo.ParseKeyShortcut(defaultShotHotkey)
	if err != nil || shortcut.IsZero() {
		t.Fatalf("parse default shortcut: %+v err=%v", shortcut, err)
	}
	a.shotKeySig.Set(shortcut)
	if got := a.shotHotkeyStatusKey(); got != "shot.status_ready" {
		t.Fatalf("active shortcut status = %q", got)
	}
	a.shotKeyErr.Set("register failed")
	if got := a.shotHotkeyStatusKey(); got != "shot.status_failed" {
		t.Fatalf("failed shortcut status = %q", got)
	}
	// 未绑定优先于旧错误：清除绑定后不再显示「注册失败」。
	a.shotKeySig.Set(mgo.KeyShortcut{})
	if got := a.shotHotkeyStatusKey(); got != "shot.status_none" {
		t.Fatalf("cleared shortcut with stale error status = %q", got)
	}
}
