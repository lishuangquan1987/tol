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

// 工作区目标（截图用）：必须解析到该显示器的 rcWork 物理矩形，而不是整块显示器；
// Windows 任务栏所在的那一条像素不能进入全屏截图。
func TestResolveAndCaptureDisplayWorkArea(t *testing.T) {
	ds := listWindowsDisplays()
	if len(ds) == 0 {
		t.Skip("no displays enumerated (headless session)")
	}
	for _, d := range ds {
		target := DisplayTarget{
			X: d.workDipX, Y: d.workDipY, Width: d.workDipW, Height: d.workDipH,
			Scale: d.scale, WorkArea: true,
		}
		t.Logf("display monitor px %+v work px %+v | monitor DIP (%d,%d %dx%d) work DIP (%d,%d %dx%d)",
			d.pixel, d.work, d.dipX, d.dipY, d.dipW, d.dipH, d.workDipX, d.workDipY, d.workDipW, d.workDipH)
		got, err := resolveDisplayTarget(target)
		if err != nil {
			t.Fatalf("resolveDisplayTarget(work %+v): %v", target, err)
		}
		if got != d.work {
			t.Errorf("work DIP (%d,%d %dx%d @%.2f): resolved %+v, want rcWork %+v (monitor %+v)",
				d.workDipX, d.workDipY, d.workDipW, d.workDipH, d.scale, got, d.work, d.pixel)
		}
		if d.work.Left < d.pixel.Left || d.work.Top < d.pixel.Top || d.work.Right > d.pixel.Right || d.work.Bottom > d.pixel.Bottom {
			t.Errorf("rcWork %+v must lie inside monitor %+v", d.work, d.pixel)
		}
		wantW := int(d.work.Right - d.work.Left)
		wantH := int(d.work.Bottom - d.work.Top)
		img, err := CaptureScreenRGBAAt(target)
		if err != nil {
			t.Skipf("screen capture unavailable in this session: %v", err)
		}
		if b := img.Bounds(); b.Dx() != wantW || b.Dy() != wantH {
			t.Errorf("work-area capture: image %dx%d, want physical work area %dx%d (monitor %dx%d)",
				b.Dx(), b.Dy(), wantW, wantH, int(d.pixel.Right-d.pixel.Left), int(d.pixel.Bottom-d.pixel.Top))
		}
	}
}
