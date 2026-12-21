//go:build windows

package platform

import (
	"testing"
	"unsafe"
)

func TestResolveDisplayTargetHonorsTarget(t *testing.T) {
	ds := listWindowsDisplays()
	if len(ds) == 0 {
		t.Skip("no displays enumerated (headless session)")
	}
	for _, d := range ds {
		target := DisplayTarget{X: d.dipX, Y: d.dipY, Width: d.dipW, Height: d.dipH, Scale: d.scale}
		got, err := resolveDisplayTarget(target)
		if err != nil {
			t.Fatalf("resolveDisplayTarget(%+v): %v", target, err)
		}
		if got != d.pixel {
			t.Errorf("display DIP (%d,%d %dx%d @%.2f): resolved %+v, want %+v", d.dipX, d.dipY, d.dipW, d.dipH, d.scale, got, d.pixel)
		}
	}
	// 多屏时：非空目标必须按目标显示器解析，而不是回退到光标所在显示器。
	if len(ds) > 1 {
		var pt winPoint
		if r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r != 0 {
			cursorRect, _ := cursorMonitorRect()
			for _, d := range ds {
				if d.pixel == cursorRect {
					continue
				}
				target := DisplayTarget{X: d.dipX, Y: d.dipY, Width: d.dipW, Height: d.dipH, Scale: d.scale}
				got, err := resolveDisplayTarget(target)
				if err != nil {
					t.Fatal(err)
				}
				if got != d.pixel {
					t.Errorf("non-cursor display resolved to %+v (cursor monitor %+v), want %+v", got, cursorRect, d.pixel)
				}
				break
			}
		}
	}
}

func TestCaptureRGBAAtHonorsDisplayTarget(t *testing.T) {
	ds := listWindowsDisplays()
	if len(ds) == 0 {
		t.Skip("no displays enumerated (headless session)")
	}
	for _, d := range ds {
		wantW := int(d.pixel.Right - d.pixel.Left)
		wantH := int(d.pixel.Bottom - d.pixel.Top)
		target := DisplayTarget{X: d.dipX, Y: d.dipY, Width: d.dipW, Height: d.dipH, Scale: d.scale}
		img, err := CaptureScreenRGBAAt(target)
		if err != nil {
			t.Skipf("screen capture unavailable in this session: %v", err)
		}
		if b := img.Bounds(); b.Dx() != wantW || b.Dy() != wantH {
			t.Errorf("capture target DIP (%d,%d %dx%d @%.2f): image %dx%d, want physical %dx%d",
				d.dipX, d.dipY, d.dipW, d.dipH, d.scale, b.Dx(), b.Dy(), wantW, wantH)
		}
	}
}
