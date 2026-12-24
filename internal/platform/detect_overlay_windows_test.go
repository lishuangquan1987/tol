//go:build windows

package platform

import (
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

var procReviewSetWindowTextW = user32.NewProc("SetWindowTextW")
var procReviewSetDwmAttr = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
var procReviewFindWindowW = user32.NewProc("FindWindowW")

// TestWindowProbeSkipsOwnOverlayChild reproduces the real screenshot overlay
// path: WindowFromPoint returns the overlay's own child surface (MyGoSurface),
// not a top-level window. The probe must climb to the overlay root and then
// find the topmost foreign window underneath; otherwise every hover over a
// real screenshot overlay returns false and no application is highlighted.
func TestWindowProbeSkipsOwnOverlayChild(t *testing.T) {
	allowVisibleProbeWindows(t)
	target, cleanupTarget := launchExternalUIAProbeWindow(t)
	defer cleanupTarget()
	own, cleanupOwn, err := startUIAProbeWindow()
	if err != nil {
		t.Skipf("cannot create own topmost overlay fixture: %v", err)
	}
	defer cleanupOwn()
	// Make the own fixture distinguishable from the external target if the
	// probe accidentally returns the overlay itself instead of skipping it.
	if title, err := syscall.UTF16PtrFromString("TOL Own Overlay"); err == nil {
		procReviewSetWindowTextW.Call(own.hwnd, uintptr(unsafe.Pointer(title)))
	}
	if text, err := syscall.UTF16PtrFromString("OWN OVERLAY BUTTON"); err == nil {
		procReviewSetWindowTextW.Call(own.button, uintptr(unsafe.Pointer(text)))
	}
	time.Sleep(250 * time.Millisecond)

	bx := target.buttonRect.X + target.buttonRect.W/2
	by := target.buttonRect.Y + target.buttonRect.H/2
	pt := winPoint{X: int32(bx), Y: int32(by)}
	hit := windowFromPoint(pt)
	if hit == 0 || !isOwnWindow(hit) {
		t.Skipf("own overlay fixture is not on top at (%d,%d): WindowFromPoint=%x", bx, by, hit)
	}
	root, _, _ := procGetAncestor.Call(hit, gaRoot)
	if root != own.hwnd {
		t.Skipf("own overlay fixture root=%x, want own=%x (hit=%x)", root, own.hwnd, hit)
	}
	// Establish that the hit is a child (the real failure mode) rather than the
	// top-level root. If Windows changes to return the root directly, the root
	// fix is still exercised elsewhere, but this guard keeps the fixture honest.
	if hit == root {
		t.Skip("WindowFromPoint returned the top-level own window; child-surface fixture unavailable")
	}

	rect, title, ok := WindowRectAtPoint(bx, by)
	if !ok {
		t.Fatalf("WindowRectAtPoint missed the app under own child-surface overlay (hit=%x title=%q)", hit, windowTitle(hit))
	}
	assertRectNear(t, "WindowRectAtPoint under overlay", rect, target.buttonRect)
	if title != "TOL UIA Probe" {
		t.Fatalf("WindowRectAtPoint returned overlay/own title %q, want external target button title; rect=%+v", title, rect)
	}
	if strings.Contains(strings.ToUpper(title), "OWN OVERLAY") {
		t.Fatalf("WindowRectAtPoint returned the overlay itself: %q", title)
	}

	ctrlRect, label, ctrlOK := ControlRectAtPoint(bx, by)
	if !ctrlOK {
		t.Fatal("ControlRectAtPoint returned false under own child-surface overlay")
	}
	assertRectNear(t, "ControlRectAtPoint under overlay", ctrlRect, target.buttonRect)
	if !strings.Contains(label, "TOL UIA Probe") || strings.Contains(strings.ToUpper(label), "OWN OVERLAY") {
		t.Fatalf("ControlRectAtPoint label = %q, want external target control name (rect=%+v)", label, ctrlRect)
	}
}

func assertRectNear(t *testing.T, label string, got, want Rect) {
	t.Helper()
	if absInt(got.X-want.X) > 2 || absInt(got.Y-want.Y) > 2 ||
		absInt(got.W-want.W) > 2 || absInt(got.H-want.H) > 2 {
		t.Fatalf("%s = %+v, want %+v (±2px)", label, got, want)
	}
}

func TestWindowCloakedReadsDwmCloakAttribute(t *testing.T) {
	allowVisibleProbeWindows(t)
	fixture, cleanup, err := startUIAProbeWindow()
	if err != nil {
		t.Skipf("cannot create native fixture: %v", err)
	}
	defer cleanup()
	var cloak int32 = 1
	hr, _, _ := procReviewSetDwmAttr.Call(fixture.hwnd, 13, uintptr(unsafe.Pointer(&cloak)), unsafe.Sizeof(cloak))
	if hr != 0 {
		t.Skipf("DwmSetWindowAttribute(DWMWA_CLOAK) unavailable: hr=%x", hr)
	}
	if !windowCloaked(fixture.hwnd) {
		t.Fatal("windowCloaked returned false for a DWM-cloaked window (would select invisible UWP windows)")
	}
	var zero int32
	procReviewSetDwmAttr.Call(fixture.hwnd, 13, uintptr(unsafe.Pointer(&zero)), unsafe.Sizeof(zero))
	if windowCloaked(fixture.hwnd) {
		t.Fatal("windowCloaked stayed true after uncloaking")
	}
}

func TestDesktopShellWindowIsNotProbeTarget(t *testing.T) {
	cls, err := syscall.UTF16PtrFromString("Progman")
	if err != nil {
		t.Fatal(err)
	}
	progman, _, _ := procReviewFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0)
	if progman == 0 {
		t.Skip("no Progman desktop window in this session")
	}
	if !isDesktopShellWindow(progman) {
		t.Fatalf("isDesktopShellWindow(Progman=%x) = false; empty desktop would be highlighted as an app window", progman)
	}
}

// TestWindowProbeSkipsCloakedWindow uses two real external topmost windows: a
// visible target and a cloaked one above it. The probe must skip the DWM-cloaked
// window (invisible UWP windows are WS_VISIBLE and often cover the whole screen)
// and find the visible target underneath.
func TestWindowProbeSkipsCloakedWindow(t *testing.T) {
	allowVisibleProbeWindows(t)
	target, cleanupTarget := launchExternalUIAProbeWindow(t)
	defer cleanupTarget()
	cloaked, cleanupCloaked := launchExternalUIAProbeWindow(t, "TOL_UIA_PROBE_CLOAK=1")
	defer cleanupCloaked()
	if title, err := syscall.UTF16PtrFromString("TOL Cloaked Probe Window"); err == nil {
		procReviewSetWindowTextW.Call(cloaked.hwnd, uintptr(unsafe.Pointer(title)))
	}
	if text, err := syscall.UTF16PtrFromString("CLOAKED BUTTON"); err == nil {
		procReviewSetWindowTextW.Call(cloaked.button, uintptr(unsafe.Pointer(text)))
	}
	if !windowCloaked(cloaked.hwnd) {
		t.Skip("external fixture was not cloaked by DWM")
	}
	own, cleanupOwn, err := startUIAProbeWindow()
	if err != nil {
		t.Skipf("cannot create own overlay fixture: %v", err)
	}
	defer cleanupOwn()
	if title, err := syscall.UTF16PtrFromString("TOL Own Overlay"); err == nil {
		procReviewSetWindowTextW.Call(own.hwnd, uintptr(unsafe.Pointer(title)))
	}
	if text, err := syscall.UTF16PtrFromString("OWN OVERLAY BUTTON"); err == nil {
		procReviewSetWindowTextW.Call(own.button, uintptr(unsafe.Pointer(text)))
	}
	time.Sleep(250 * time.Millisecond)

	bx := target.buttonRect.X + target.buttonRect.W/2
	by := target.buttonRect.Y + target.buttonRect.H/2
	pt := winPoint{X: int32(bx), Y: int32(by)}
	hit := windowFromPoint(pt)
	if hit == 0 || !isOwnWindow(hit) {
		t.Skipf("own overlay fixture is not on top at (%d,%d): WindowFromPoint=%x", bx, by, hit)
	}
	root, _, _ := procGetAncestor.Call(hit, gaRoot)
	if root != own.hwnd {
		t.Skipf("own overlay fixture root=%x, want own=%x (hit=%x)", root, own.hwnd, hit)
	}
	// Without the cloak filter, the next visible non-own candidate containing the
	// point must be the cloaked external fixture (otherwise the fixture cannot
	// prove the filter is doing anything).
	rawNext := uintptr(0)
	for h, _, _ := procGetWindow.Call(root, gwHwndNext); h != 0; h, _, _ = procGetWindow.Call(h, gwHwndNext) {
		if v, _, _ := procIsWindowVisible.Call(h); v == 0 || isOwnWindow(h) {
			continue
		}
		r := windowVisibleRect(h)
		if pt.X >= int32(r.X) && pt.X < int32(r.X+r.W) && pt.Y >= int32(r.Y) && pt.Y < int32(r.Y+r.H) {
			rawNext = h
			break
		}
	}
	if rawNext != cloaked.hwnd {
		t.Skipf("z-order fixture not established: raw next=%x, want cloaked=%x (target=%x)", rawNext, cloaked.hwnd, target.hwnd)
	}

	rect, title, ok := WindowRectAtPoint(bx, by)
	if !ok {
		t.Fatal("WindowRectAtPoint returned false with a real visible target below the cloaked fixture")
	}
	assertRectNear(t, "WindowRectAtPoint below cloaked fixture", rect, target.buttonRect)
	if title != "TOL UIA Probe" {
		t.Fatalf("WindowRectAtPoint returned %q (rect=%+v), want visible target button title", title, rect)
	}
	if _, label, ctrlOK := ControlRectAtPoint(bx, by); !ctrlOK || !strings.Contains(label, "TOL UIA Probe") {
		t.Fatalf("ControlRectAtPoint under cloaked fixture: ok=%v label=%q", ctrlOK, label)
	}
}
