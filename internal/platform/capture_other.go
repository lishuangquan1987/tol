//go:build !js

package platform

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// CaptureScreen 抓取主屏（Windows 为整个虚拟桌面）并返回 PNG 字节。
func CaptureScreen() ([]byte, error) { return CaptureScreenAt(DisplayTarget{}) }

// CaptureScreenAt 抓取指定显示器（由 t 描述，坐标单位为 DIP）并返回 PNG 字节；
// t 为零值时抓取主屏 / 整个虚拟桌面。只在这一层调用系统命令 / 工具。
func CaptureScreenAt(t DisplayTarget) ([]byte, error) {
	switch runtime.GOOS {
	case "darwin":
		return captureDarwin(t)
	case "windows":
		return captureWindows(t)
	default:
		return captureLinux(t)
	}
}

func captureFile(run func(out string) error) ([]byte, error) {
	f, err := os.CreateTemp("", "tol-shot-*.png")
	if err != nil {
		return nil, err
	}
	path := f.Name()
	_ = f.Close()
	defer func() { _ = os.Remove(path) }()
	if err := run(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("capture produced an empty image")
	}
	return data, nil
}

func captureDarwin(t DisplayTarget) ([]byte, error) {
	bin := "/usr/sbin/screencapture"
	if _, err := os.Stat(bin); err != nil {
		bin = "screencapture"
	}
	if _, err := exec.LookPath(bin); err != nil {
		if _, err2 := os.Stat(bin); err2 != nil {
			return nil, fmt.Errorf("%w: screencapture not found", ErrCaptureBackend)
		}
	}
	args := []string{"-x", "-t", "png"}
	if t.Width > 0 && t.Height > 0 {
		args = append(args, "-R", fmt.Sprintf("%d,%d,%d,%d", t.X, t.Y, t.Width, t.Height))
	}
	return captureFile(func(out string) error {
		cmd := exec.Command(bin, append(args, out)...)
		b, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("screencapture failed (check Screen Recording permission in System Settings): %v: %s", err, strings.TrimSpace(string(b)))
		}
		return nil
	})
}

func captureWindows(t DisplayTarget) ([]byte, error) {
	pr := physicalRect(t)
	hasTarget := t.Width > 0 && t.Height > 0
	tx, ty, tw, th := pr.Min.X, pr.Min.Y, pr.Dx(), pr.Dy()
	if !hasTarget {
		tx, ty, tw, th = 0, 0, 0, 0
	}
	label := strings.ReplaceAll(t.Label, "'", "''")
	ps := `Add-Type -MemberDefinition '[DllImport("user32.dll")] public static extern bool SetProcessDPIAware();' -Name Native -Namespace Tol
[Tol.Native]::SetProcessDPIAware() | Out-Null
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
$label = 'LABEL'
$tx = TX; $ty = TY; $tw = TW; $th = TH
$bounds = $null
if ($label -ne '') {
  foreach ($s in [System.Windows.Forms.Screen]::AllScreens) {
    if ($s.DeviceName -eq $label) { $bounds = $s.Bounds; break }
  }
}
if ($null -eq $bounds) {
  if ($tw -gt 0 -and $th -gt 0) {
    $bounds = New-Object System.Drawing.Rectangle $tx, $ty, $tw, $th
  } else {
    $bounds = [System.Windows.Forms.SystemInformation]::VirtualScreen
  }
}
$bmp = New-Object System.Drawing.Bitmap $bounds.Width, $bounds.Height
$g = [System.Drawing.Graphics]::FromImage($bmp)
$g.CopyFromScreen($bounds.Left, $bounds.Top, 0, 0, $bmp.Size)
$bmp.Save('OUTFILE', [System.Drawing.Imaging.ImageFormat]::Png)
$g.Dispose(); $bmp.Dispose()`
	ps = strings.NewReplacer("LABEL", label, "TX", fmt.Sprint(tx), "TY", fmt.Sprint(ty), "TW", fmt.Sprint(tw), "TH", fmt.Sprint(th)).Replace(ps)
	return captureFile(func(out string) error {
		script := strings.ReplaceAll(ps, "OUTFILE", strings.ReplaceAll(filepath.ToSlash(out), "'", "''"))
		cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
		b, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("PowerShell capture failed: %v: %s", err, strings.TrimSpace(string(b)))
		}
		return nil
	})
}

func captureLinux(t DisplayTarget) ([]byte, error) {
	wayland := strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") || os.Getenv("WAYLAND_DISPLAY") != ""
	type backend struct {
		name string
		args func(out string) []string
		// native 表示该后端已按目标显示器的几何参数直接截取区域，无需再裁剪。
		native bool
	}
	var candidates []backend
	if wayland && t.Width > 0 && t.Height > 0 {
		geo := fmt.Sprintf("%d,%d %dx%d", t.X, t.Y, t.Width, t.Height)
		candidates = append(candidates, backend{"grim", func(out string) []string {
			return []string{"-g", geo, "-t", "png", out}
		}, true})
	}
	if wayland {
		candidates = append(candidates, backend{"grim", func(out string) []string { return []string{"-t", "png", out} }, false})
	}
	candidates = append(candidates,
		backend{"import", func(out string) []string { return []string{"-window", "root", "png:" + out} }, false},
		backend{"gnome-screenshot", func(out string) []string { return []string{"-f", out} }, false},
		backend{"scrot", func(out string) []string { return []string{out} }, false},
		backend{"grim", func(out string) []string { return []string{"-t", "png", out} }, false},
	)
	var lastErr error
	for _, c := range candidates {
		bin, err := exec.LookPath(c.name)
		if err != nil {
			continue
		}
		data, err := captureFile(func(out string) error {
			cmd := exec.Command(bin, c.args(out)...)
			env := os.Environ()
			if c.name == "grim" && os.Getenv("WAYLAND_DISPLAY") == "" {
				env = append(env, "WAYLAND_DISPLAY=wayland-0")
			}
			cmd.Env = env
			b, err := cmd.CombinedOutput()
			if err != nil {
				return fmt.Errorf("%s failed: %v: %s", c.name, err, strings.TrimSpace(string(b)))
			}
			return nil
		})
		if err == nil {
			if !c.native && t.Width > 0 && t.Height > 0 {
				if cropped, err2 := cropPNGPhysical(data, t); err2 == nil {
					data = cropped
				}
			}
			return data, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, fmt.Errorf("%w: %v", ErrCaptureBackend, lastErr)
	}
	return nil, ErrCaptureBackend
}

// physicalRect 把显示器 DIP 矩形换算成物理像素矩形（非整数缩放按四舍五入对齐）。
func physicalRect(t DisplayTarget) image.Rectangle {
	scale := t.Scale
	if scale <= 0 {
		scale = 1
	}
	x1 := int(math.Round(float64(t.X) * scale))
	y1 := int(math.Round(float64(t.Y) * scale))
	w := int(math.Round(float64(t.Width) * scale))
	h := int(math.Round(float64(t.Height) * scale))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return image.Rect(x1, y1, x1+w, y1+h)
}

// cropPNGPhysical 把整屏 PNG 裁剪到目标显示器的物理像素区域；坐标不匹配时退回 DIP 区域，
// 仍无法匹配则原样返回（不因裁剪失败而阻止截图）。
func cropPNGPhysical(data []byte, t DisplayTarget) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	r := physicalRect(t).Intersect(b)
	if r.Empty() {
		r = image.Rect(t.X, t.Y, t.X+t.Width, t.Y+t.Height).Intersect(b)
	}
	if r.Empty() || r == b {
		return data, nil
	}
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
