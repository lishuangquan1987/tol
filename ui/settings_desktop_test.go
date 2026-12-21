//go:build !js

package ui

import (
	"bytes"
	"image/png"
	"strconv"
	"testing"

	mygo "github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"
)

func TestDefaultHotkeysParse(t *testing.T) {
	shot, err := mgo.ParseKeyShortcut(defaultShotHotkey)
	if err != nil || shot.IsZero() {
		t.Fatalf("default shot hotkey invalid: %+v err=%v", shot, err)
	}
	wake, err := mgo.ParseKeyShortcut(defaultWakeHotkey)
	if err != nil || wake.IsZero() {
		t.Fatalf("default wake hotkey invalid: %+v err=%v", wake, err)
	}
	if shot == wake {
		t.Fatal("default shot and wake hotkeys must differ")
	}
	// Accelerator 输出应能再次解析回相同快捷键（录制器保存 / 读取路径）。
	for _, k := range []mgo.KeyShortcut{shot, wake} {
		acc := k.Accelerator()
		if acc == "" {
			t.Fatalf("empty accelerator for %v", k)
		}
		back, err := mgo.ParseKeyShortcut(acc)
		if err != nil || back != k {
			t.Fatalf("roundtrip %q -> %+v err=%v, want %+v", acc, back, err, k)
		}
	}
}

func TestTrayIconPNG(t *testing.T) {
	data := trayIconPNG()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode tray icon: %v", err)
	}
	if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
		t.Fatalf("tray icon size = %v, want 32x32", img.Bounds())
	}
	blue, white, transparent := 0, 0, 0
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			switch {
			case a == 0:
				transparent++
			case r > 0xf000 && g > 0xf000 && b > 0xf000:
				white++
			case b > r && b > 0x8000:
				blue++
			}
		}
	}
	if blue < 200 || white < 100 {
		t.Fatalf("tray icon pixels: blue=%d white=%d transparent=%d", blue, white, transparent)
	}
	if transparent == 0 {
		t.Fatal("tray icon corners should be transparent")
	}
}

func TestShouldHideToTray(t *testing.T) {
	cases := []struct {
		trayReady, enabled, quitting bool
		want                         bool
	}{
		{true, true, false, true},
		{true, false, false, false},
		{false, true, false, false},
		{true, true, true, false},
		{false, false, true, false},
	}
	for _, c := range cases {
		if got := shouldHideToTray(c.trayReady, c.enabled, c.quitting); got != c.want {
			t.Errorf("shouldHideToTray(%v,%v,%v) = %v, want %v", c.trayReady, c.enabled, c.quitting, got, c.want)
		}
	}
}

// fakeTrayMenu 记录托盘菜单接线调用，用于验证 Linux 持久菜单 / 其他平台
// 一次性 PopUpMenu 的行为。
type fakeTrayMenu struct {
	right  func()
	menus  []*mygo.Menu
	popups int
}

func (f *fakeTrayMenu) OnRightClick(fn func()) func() {
	f.right = fn
	return func() {}
}
func (f *fakeTrayMenu) SetMenu(m *mygo.Menu) { f.menus = append(f.menus, m) }
func (f *fakeTrayMenu) PopUpMenu()           { f.popups++ }

func TestWireTrayMenuLinuxUsesPersistentMenu(t *testing.T) {
	fake := &fakeTrayMenu{}
	n := 0
	build := func() *mygo.Menu {
		n++
		return mygo.NewMenu([]*mygo.MenuItem{{ID: "show", Label: "show-" + strconv.Itoa(n)}})
	}
	wireTrayMenu(fake, "linux", build)
	// Linux：立即挂上持久菜单，不注册一次性右键弹窗（PopUpMenu 是 no-op），
	// 也不依赖右键事件才能看到菜单（SNI 面板直接读 Menu 属性）。
	if fake.right != nil {
		t.Fatal("linux tray should not rely on one-shot OnRightClick popup")
	}
	if len(fake.menus) != 1 || fake.menus[0] == nil {
		t.Fatalf("linux tray should have a persistent menu after wiring, menus=%d", len(fake.menus))
	}
	if fake.popups != 0 {
		t.Fatalf("linux tray should not call PopUpMenu, popups=%d", fake.popups)
	}
	if items := fake.menus[0].Items(); len(items) == 0 || items[0].ID != "show" {
		t.Fatalf("persistent menu items = %+v", items)
	}
	// 语言切换：refreshTrayMenu 重新 SetMenu（用新语言重建），不抛错、不清空。
	refreshTrayMenu(fake, "linux", build)
	refreshTrayMenu(fake, "linux", build)
	if len(fake.menus) != 3 {
		t.Fatalf("linux language refresh should rebuild menu, menus=%d", len(fake.menus))
	}
	if items := fake.menus[2].Items(); len(items) == 0 || items[0].Label != "show-3" {
		t.Fatalf("refreshed menu not rebuilt: %+v", items)
	}
	if fake.popups != 0 || fake.right != nil {
		t.Fatal("linux refresh must keep using persistent menu")
	}
}

func TestWireTrayMenuWindowsMacOSOneShotPopup(t *testing.T) {
	for _, goos := range []string{"windows", "darwin"} {
		fake := &fakeTrayMenu{}
		n := 0
		build := func() *mygo.Menu {
			n++
			return mygo.NewMenu([]*mygo.MenuItem{{ID: "show", Label: "show-" + strconv.Itoa(n)}})
		}
		wireTrayMenu(fake, goos, build)
		// Windows / macOS：初始不挂菜单（左键 OnClick 才不会被菜单抢走），右键才临时挂。
		if len(fake.menus) != 0 {
			t.Fatalf("%s: menu should not be set before right click, menus=%d", goos, len(fake.menus))
		}
		if fake.right == nil {
			t.Fatalf("%s: OnRightClick handler not registered", goos)
		}
		fake.right()
		// 先 SetMenu(menu)，PopUpMenu 后 defer SetMenu(nil) 清空。
		if len(fake.menus) != 2 || fake.menus[0] == nil || fake.menus[1] != nil {
			t.Fatalf("%s: one-shot popup sequence wrong: menus=%v", goos, fake.menus)
		}
		if fake.popups != 1 {
			t.Fatalf("%s: PopUpMenu calls = %d, want 1", goos, fake.popups)
		}
		if items := fake.menus[0].Items(); len(items) == 0 || items[0].Label != "show-1" {
			t.Fatalf("%s: popup menu items = %+v", goos, items)
		}
		// 第二次右键重新构建（语言切换后即时生效）。
		fake.right()
		if len(fake.menus) != 4 || fake.menus[2] == nil || fake.menus[3] != nil || fake.popups != 2 {
			t.Fatalf("%s: second one-shot popup wrong: menus=%d popups=%d", goos, len(fake.menus), fake.popups)
		}
		if items := fake.menus[2].Items(); len(items) == 0 || items[0].Label != "show-2" {
			t.Fatalf("%s: second popup menu items = %+v", goos, items)
		}
		// 语言切换刷新对非 Linux 无操作（菜单总是右键时重建）。
		before := len(fake.menus)
		refreshTrayMenu(fake, goos, build)
		if len(fake.menus) != before {
			t.Fatalf("%s: refreshTrayMenu should be a no-op on non-Linux", goos)
		}
	}
}
