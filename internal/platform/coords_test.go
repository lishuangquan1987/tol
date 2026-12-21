//go:build !js

package platform

import "testing"

// 坐标模型纯函数测试：覆盖负原点副屏、150% 缩放、Retina 2x、以及裁剪边界。
// 真实多屏 / 混合 DPI / Retina 硬件路径未在本机验证（见最终报告）。

func TestProbeSpaceForGOOS(t *testing.T) {
	cases := []struct {
		goos string
		want probeSpace
	}{
		{"windows", probeSpaceGlobalPhysical},
		{"darwin", probeSpaceGlobalDIP},
		{"linux", probeSpaceRootPhysical},
	}
	for _, c := range cases {
		if got := probeSpaceForGOOS(c.goos); got != c.want {
			t.Errorf("probeSpaceForGOOS(%q) = %v, want %v", c.goos, got, c.want)
		}
	}
}

func TestImagePointToProbeWindowsNegativeOrigin150(t *testing.T) {
	// 副屏位于主屏左侧：DIP 原点 (-1920, 0)，150% 缩放，物理原点 (-2880, 0)。
	target := DisplayTarget{X: -1920, Y: 0, Width: 1280, Height: 720, Scale: 1.5}
	const originX, originY = -2880, 0
	// 图像内物理点 (300,150) 对应全局物理点 (-2580,150)，而不是 (-1920,0)+... 的 DIP。
	gx, gy := imagePointToProbeFor(probeSpaceGlobalPhysical, target, originX, originY, 300, 150)
	if gx != -2580 || gy != 150 {
		t.Fatalf("image->probe = (%d,%d), want (-2580,150)", gx, gy)
	}
	// 反过来，Win32 返回的全局矩形 (-2586,12,150,150) 应回到图像内 (294,12,150,150)。
	got := probeRectToImageFor(probeSpaceGlobalPhysical, target, originX, originY,
		Rect{X: -2586, Y: 12, W: 150, H: 150}, 1920, 1080)
	want := Rect{X: 294, Y: 12, W: 150, H: 150}
	if got != want {
		t.Fatalf("probe->image = %+v, want %+v", got, want)
	}
	// 负 Y 副屏：DIP (-1280,-300)，150%，物理原点 (-1920,-450)。
	target = DisplayTarget{X: -1280, Y: -300, Width: 1024, Height: 700, Scale: 1.5}
	gx, gy = imagePointToProbeFor(probeSpaceGlobalPhysical, target, -1920, -450, 100, 50)
	if gx != -1820 || gy != -400 {
		t.Fatalf("negative-y image->probe = (%d,%d), want (-1820,-400)", gx, gy)
	}
	back := probeRectToImageFor(probeSpaceGlobalPhysical, target, -1920, -450,
		Rect{X: -1920, Y: -450, W: 150, H: 75}, 1536, 1050)
	if back != (Rect{X: 0, Y: 0, W: 150, H: 75}) {
		t.Fatalf("negative-y probe->image = %+v", back)
	}
}

func TestImagePointToProbeWindowsPrimary150(t *testing.T) {
	target := DisplayTarget{X: 0, Y: 0, Width: 1280, Height: 720, Scale: 1.5}
	gx, gy := imagePointToProbeFor(probeSpaceGlobalPhysical, target, 0, 0, 300, 150)
	if gx != 300 || gy != 150 {
		t.Fatalf("primary image->probe = (%d,%d), want (300,150)", gx, gy)
	}
	back := probeRectToImageFor(probeSpaceGlobalPhysical, target, 0, 0,
		Rect{X: 0, Y: 0, W: 150, H: 75}, 1920, 1080)
	if back != (Rect{X: 0, Y: 0, W: 150, H: 75}) {
		t.Fatalf("primary probe->image = %+v", back)
	}
}

func TestImagePointToProbeDarwinRetina2x(t *testing.T) {
	// Retina 2x 副屏在主屏左侧：DIP 原点 (1440,-300)，尺寸 800x600；图像 1600x1200。
	target := DisplayTarget{X: 1440, Y: -300, Width: 800, Height: 600, Scale: 2}
	gx, gy := imagePointToProbeFor(probeSpaceGlobalDIP, target, 0, 0, 300, 100)
	if gx != 1590 || gy != -250 {
		t.Fatalf("retina image->probe = (%d,%d), want (1590,-250)", gx, gy)
	}
	// DIP 坐标必须是图像物理坐标的一半；非整数 DIP 点向下取整到包含该像素的点。
	gx, gy = imagePointToProbeFor(probeSpaceGlobalDIP, target, 0, 0, 301, 100)
	if gx != 1590 || gy != -250 {
		t.Fatalf("retina odd pixel = (%d,%d), want (1590,-250)", gx, gy)
	}
	// osascript 返回的全局 DIP 矩形 (1540,-250,200,150) → 图像物理 (200,100,400,300)。
	back := probeRectToImageFor(probeSpaceGlobalDIP, target, 0, 0,
		Rect{X: 1540, Y: -250, W: 200, H: 150}, 1600, 1200)
	want := Rect{X: 200, Y: 100, W: 400, H: 300}
	if back != want {
		t.Fatalf("retina probe->image = %+v, want %+v", back, want)
	}
	// 另一端：窗口左上角就是屏幕原点时回到 (0,0)。
	back = probeRectToImageFor(probeSpaceGlobalDIP, target, 0, 0,
		Rect{X: 1440, Y: -300, W: 100, H: 50}, 1600, 1200)
	if back != (Rect{X: 0, Y: 0, W: 200, H: 100}) {
		t.Fatalf("retina origin rect = %+v", back)
	}
}

func TestImagePointToProbeX11RootPhysical150(t *testing.T) {
	// X11：root 物理像素 = DIP × 缩放比。副屏 DIP 原点 (-1920,0)、150% → root (-2880,0)。
	target := DisplayTarget{X: -1920, Y: 0, Width: 1280, Height: 720, Scale: 1.5}
	const originX, originY = -2880, 0
	gx, gy := imagePointToProbeFor(probeSpaceRootPhysical, target, originX, originY, 300, 150)
	if gx != -2580 || gy != 150 {
		t.Fatalf("x11 image->probe = (%d,%d), want (-2580,150)", gx, gy)
	}
	back := probeRectToImageFor(probeSpaceRootPhysical, target, originX, originY,
		Rect{X: -2580, Y: 150, W: 150, H: 75}, 1920, 1080)
	if back != (Rect{X: 300, Y: 150, W: 150, H: 75}) {
		t.Fatalf("x11 probe->image = %+v", back)
	}
	// 1x X11：原点就是 DIP 原点，窗口 (100,50,200,100) 回到图像内 (100,50,...)。
	target = DisplayTarget{X: 0, Y: 0, Width: 1920, Height: 1080, Scale: 1}
	back = probeRectToImageFor(probeSpaceRootPhysical, target, 0, 0,
		Rect{X: 100, Y: 50, W: 200, H: 100}, 1920, 1080)
	if back != (Rect{X: 100, Y: 50, W: 200, H: 100}) {
		t.Fatalf("x11 1x probe->image = %+v", back)
	}
}

func TestProbeRectToImageClampsToImage(t *testing.T) {
	target := DisplayTarget{X: -1920, Y: 0, Width: 1280, Height: 720, Scale: 1}
	// 跨出图像右下边缘的窗口：夹到图像范围。
	r := probeRectToImageFor(probeSpaceGlobalPhysical, target, -1920, 0,
		Rect{X: -1920 + 1200, Y: 1000, W: 200, H: 200}, 1280, 720)
	if r != (Rect{}) {
		t.Fatalf("out-of-image rect = %+v, want empty", r)
	}
	// 部分重叠：左上角落在图像内，右下越界。
	r = probeRectToImageFor(probeSpaceGlobalPhysical, target, -1920, 0,
		Rect{X: -1920 + 1200, Y: 600, W: 200, H: 200}, 1280, 720)
	if r != (Rect{X: 1200, Y: 600, W: 80, H: 120}) {
		t.Fatalf("partially clipped rect = %+v, want {1200 600 80 120}", r)
	}
	// 完全在图像之外（负原点副屏上的点错送到主屏坐标空间后也不应选中）。
	r = probeRectToImageFor(probeSpaceGlobalPhysical, target, -1920, 0,
		Rect{X: 100, Y: 100, W: 200, H: 200}, 1280, 720)
	if r != (Rect{}) {
		t.Fatalf("wrong-space rect = %+v, want empty (not a bogus selection)", r)
	}
}
