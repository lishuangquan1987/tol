//go:build !js

package ui

import (
	"bytes"
	"image/png"
	"testing"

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
