//go:build !js

package ui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	mygo "github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/shotx"
)

var shotColors = []string{"#ff3b30", "#ffcc00", "#2f80ed", "#34c759", "#ffffff", "#000000"}

var shotColorLabelKeys = []string{
	"shot.color.red", "shot.color.yellow", "shot.color.blue",
	"shot.color.green", "shot.color.white", "shot.color.black",
}

// shotDisplay 是覆盖层所在显示器的屏幕几何（DIP）。
type shotDisplay struct {
	Label         string
	X, Y          int
	Width, Height int
	Scale         float64
	// WorkArea 为 true 表示上面的矩形是显示器工作区（不含任务栏 / Dock / 菜单栏），
	// 覆盖层与抓取范围都只占工作区；false 时退回整块显示器。
	WorkArea bool
}

type shotEditor struct {
	app         *App
	win         *mygo.Window
	img         image.Image
	bm          *mgo.Bitmap
	imgW        int
	imgH        int
	dispW       int
	dispH       int
	scaleX      float64 // 物理像素 / DIP（水平方向，由抓取图像实际尺寸反推）
	scaleY      float64 // 物理像素 / DIP（垂直方向）
	sel         [4]float64
	hasSel      bool
	hoverX      float64
	hoverY      float64
	tool        string
	color       string
	width       float64
	anns        []shotx.Annotation
	redo        []shotx.Annotation
	active      *shotx.Annotation
	dragging    int        // 0 无 / 1 框选 / 2 标注 / 3 移动选区 / 4 调整选区大小 / 5 拖动标注
	annDragIdx  int        // dragging=5 时被拖动的标注索引
	annDragFrom [2]float64 // 拖动起始点（换算按下时标注原坐标基准）
	moveFrom    [4]float64
	dragX       float64
	dragY       float64
	resizeMode  string
	resizeStart [4]float64
	restoreMain bool // 触发前主窗口可见：关闭覆盖层后恢复显示
	rev         *mgo.Signal[int]
	optRev      *mgo.Signal[int] // 工具 / 颜色 / 线宽变化，驱动工具栏刷新选中态
	selRev      *mgo.Signal[int] // 选区确定 / 移动后更新浮动工具栏的位置与显隐
	status      *mgo.Signal[string]
	text        *mgo.Signal[string]
	textEditing *mgo.Signal[bool] // 文字工具就地输入中：画布上显示行内输入框
	editRev     *mgo.Signal[int]  // 就地输入框位置变化（已打开时再次点击新位置）
	// 浮动工具栏（微信式：紧贴选区下方，放不下时放上方；框选 / 拖动期间隐藏）
	barShow bool
	barX    float64
	barY    float64
	barW    float64
	// 本次框选是否从“无选区”开始：用于实现单击空白处直接退出截图
	pressFresh bool
	// 窗口选择：按下时所在探测窗口的位置；松开未拖动则选中该窗口（微信式）。
	pressWindowAt [2]float64
	// 微信式窗口探测：未框选时悬停高亮光标下的应用窗口（物理像素矩形），
	// 点击即把该窗口选为截图区域；鼠标移开自动取消。
	detectRect       platform.Rect
	detectTitle      string
	detectAt         [2]int           // detectRect 对应的探测点（图像物理像素）；点击时校验是否过期
	detectRev        *mgo.Signal[int] // 探测结果变化，驱动画布重绘高亮
	detectBusy       bool             // UIA 探测进行中（异步，只记录待测位置）
	detectPending    [2]int           // 探测进行中记录的最后位置（完成后补测）
	detectHasPending bool             // detectPending 是否有效（(0,0) 也是合法位置）
	detectWarmed     bool             // UIA 已预热（首次 CoCreateInstance 较慢，提前后台完成）
	detectMu         sync.Mutex       // 保护探测状态与 Signal 更新的跨线程互斥
	detectClosed     bool             // 覆盖层已关闭：在途结果与补测都不再写入界面
	// Windows 快速吸附：每次指针移动先同步 GDI 窗口级预览（<1ms），
	// 停顿后再异步 UIA 细化控件；detectGen 丢弃指针已移走后的迟到结果。
	fastProbe        bool
	detectGen        uint64
	detectPendingGen uint64
	detectRootRect   platform.Rect
	detectRootTitle  string
	controlGen       uint64
	controlTimer     *time.Timer
	// 测试注入：真实实现分别是 ed.probeControlAt 与 platform.WarmupUIA。
	detectProbe  func(px, py int) (platform.Rect, string, bool)
	detectWarmup func()
	// detectWindowProbe 是 probeWindowAt 的测试注入（点击时同步窗口级探测）。
	detectWindowProbe func(px, py int) (platform.Rect, string, bool)
	// 微信式光标：边缘 / 角变缩放形状，选区内变移动，其余十字。
	cursorSig *mgo.Signal[s.CursorShape]
	hoverSig  *mgo.Signal[[2]float64] // 指针位置变化：驱动 Cursor 函数式绑定重算
	// 文字工具就地输入状态：textEditing 为 true 时在 textEditPos 处弹输入框
	textEditPos [2]float64
	// 覆盖层所在显示器的屏幕原点（DIP），用于把截图钉在原来的桌面位置
	dispX int
	dispY int
	// 本次截图的目标显示器（DIP 坐标 + 缩放比）；窗口探测时用它把图像内物理
	// 坐标换算成平台全局探测坐标，再把结果换算回图像内物理坐标。
	target platform.DisplayTarget
}

func (a *App) startShot() {
	a.setShotErr(nil)
	a.setShotMsg("")
	if a.shotOpen {
		return
	}
	a.shotOpen = true
	// 抓取光标所在显示器；Bounds 为 DIP 屏幕坐标，可含负坐标（多屏虚拟桌面）。
	cursor := mygo.Screen.CursorScreenPoint()
	disp := mygo.Screen.DisplayNearestPoint(cursor)
	sd := shotDisplayFor(disp)
	// 隐藏自身主窗口避免把 TOL 截进画面（微信式默认行为）；
	// 用户可在设置里关闭"截图时隐藏主窗口"，关闭后直接抓屏不隐藏。
	restoreMain := false
	waitForFade := false
	if a.shotHideMain.Peek() && a.mainWin != nil && a.mainWin.IsVisible() && !a.mainWin.IsMinimized() {
		restoreMain = true
		if runtime.GOOS == "windows" && a.cloakMainForCapture() {
			a.mainWin.Hide()
			// DWM 合成一帧即已无主窗口；不等 220ms 淡出动画，截图唤起更快。
			platform.FlushWindowComposition()
		} else {
			a.mainWin.Hide()
			waitForFade = true
		}
	}
	target := platform.DisplayTarget{
		Label:    disp.Label,
		X:        sd.X,
		Y:        sd.Y,
		Width:    sd.Width,
		Height:   sd.Height,
		Scale:    sd.Scale,
		WorkArea: sd.WorkArea,
	}
	go func() {
		if waitForFade {
			// 等主窗口真正从屏幕上消失再抓屏：Hide() 有 DWM 淡出动画，
			// 固定 60ms 会抓到半透明残影（微信截图里出现半透明 TOL 的根因）。
			// IsVisible 在淡出动画开始时就变 false，像素还要再合成约 200ms；
			// 固定再等 220ms 确保 DWM 动画走完（微信同款等待量级）。
			time.Sleep(220 * time.Millisecond)
		}
		var img image.Image
		var err error
		if runtime.GOOS == "windows" {
			// RGBA 快速路径：免 PNG 编解码往返（1920×1080 约 60–100ms），毫秒级唤起。
			img, err = platform.CaptureScreenRGBAAt(target)
			if err != nil {
				// RGBA 路径不可用时退回 PNG 管线（同样严格按 target 抓取）。
				var data []byte
				var decoded image.Image
				if data, err = platform.CaptureScreenAt(target); err == nil {
					if decoded, err = png.Decode(bytes.NewReader(data)); err == nil {
						rgba := image.NewRGBA(decoded.Bounds())
						draw.Draw(rgba, rgba.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
						img = rgba
					}
				}
			}
		} else {
			// 非 Windows 的 CaptureScreenRGBAAt 本身就是 CaptureScreenAt + 解码；
			// 失败时不能再次调用 CaptureScreenAt，否则外部抓屏命令的 8s 超时会翻倍。
			data, capErr := platform.CaptureScreenAt(target)
			switch {
			case capErr != nil:
				err = capErr
			default:
				decoded, decErr := png.Decode(bytes.NewReader(data))
				if decErr != nil {
					err = decErr
				} else {
					rgba := image.NewRGBA(decoded.Bounds())
					draw.Draw(rgba, rgba.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
					img = rgba
				}
			}
		}
		if err != nil {
			mygo.RunOnMain(func() {
				a.shotOpen = false
				a.restoreMainAfterShot(restoreMain)
				var rawErr error
				switch {
				case errors.Is(err, platform.ErrCapturePermission):
					rawErr = i18n.E("shot.macos_perm")
				case errors.Is(err, platform.ErrCaptureBackend):
					rawErr = i18n.E("shot.wayland")
				case errors.Is(err, platform.ErrCaptureTimeout):
					rawErr = i18n.E("shot.capture_timeout")
				default:
					rawErr = i18n.E("shot.capture_failed", err)
				}
				a.setShotErr(rawErr)
			})
			return
		}
		mygo.RunOnMain(func() { a.openShotWindow(img, sd, restoreMain) })
	}()
}

// shotDisplayFor 选择截图抓取与覆盖层使用的显示器几何：优先 MyGo 报告的可用工作区
// （Windows 为 rcWork，不含任务栏 / appbar；其他桌面不含 Dock / 菜单栏），这样全屏
// 截图不会截进任务栏，覆盖层与浮动工具栏也只在任务栏上方布局，不会被任务栏挡住。
// 工作区无效（零尺寸）时退回整块显示器。
func shotDisplayFor(disp mygo.Display) shotDisplay {
	sd := shotDisplay{Label: disp.Label, Scale: disp.ScaleFactor}
	area := disp.Bounds
	if wa := disp.WorkArea; wa.Width > 0 && wa.Height > 0 {
		area = wa
		sd.WorkArea = true
	}
	if area.Width > 0 && area.Height > 0 {
		sd.X, sd.Y = area.X, area.Y
		sd.Width, sd.Height = area.Width, area.Height
	}
	return sd
}

// setShotErr 保存原始错误并渲染当前语言；语言切换后 refreshOutputs 只重译，
// 不重复截图。nil 表示清除错误。
func (a *App) setShotErr(err error) {
	a.shotErrRaw = err
	if err == nil {
		a.shotErr.Set("")
		return
	}
	a.shotErr.Set(a.errText(err))
}

// setShotMsg 保存成功提示的文案 key 并渲染当前语言；空 key 清除提示。
func (a *App) setShotMsg(key string) {
	a.shotMsgKey = key
	if key == "" {
		a.shotMsg.Set("")
		return
	}
	a.shotMsg.Set(a.t(key))
}

// restoreMainAfterShot 在截屏失败时把主窗口带回前台，让用户看到错误提示。
func (a *App) restoreMainAfterShot(restore bool) {
	a.uncloakMainAfterCapture()
	if restore && a.mainWin != nil {
		a.mainWin.Show()
		a.mainWin.Focus()
	}
}

// cloakMainForCapture 在 Windows 把主窗口从 DWM 合成中立即隐藏（不播放淡出），
// 保留 cloaked 状态直到覆盖层关闭，避免抓屏后再淡入淡出干扰界面。
func (a *App) cloakMainForCapture() bool {
	if runtime.GOOS != "windows" || a.mainWin == nil {
		return false
	}
	hwnd := a.mainWin.NativeHandle()
	if hwnd == 0 || platform.SetWindowCloaked(hwnd, true) != nil {
		return false
	}
	a.cloakedMain = hwnd
	return true
}

// uncloakMainAfterCapture 恢复主窗口的 DWM 合成状态；必须先于 Show / ShowInactive。
func (a *App) uncloakMainAfterCapture() {
	if a.cloakedMain == 0 {
		return
	}
	hwnd := a.cloakedMain
	a.cloakedMain = 0
	_ = platform.SetWindowCloaked(hwnd, false)
}

func (a *App) openShotWindow(img image.Image, sd shotDisplay, restoreMain bool) {
	imgW, imgH := img.Bounds().Dx(), img.Bounds().Dy()
	if sd.Width <= 0 || sd.Height <= 0 {
		sd.X, sd.Y = 0, 0
		sd.Width, sd.Height = imgW, imgH
	}
	if sd.Scale <= 0 {
		sd.Scale = 1
	}
	// 由实际抓取图像的像素尺寸反推缩放系数，非整数缩放（125% / 150%）也能 1:1 对齐。
	scaleX := float64(imgW) / float64(sd.Width)
	scaleY := float64(imgH) / float64(sd.Height)
	if scaleX <= 0 {
		scaleX = 1
	}
	if scaleY <= 0 {
		scaleY = 1
	}
	ed := &shotEditor{
		app:         a,
		img:         img,
		imgW:        imgW,
		imgH:        imgH,
		dispW:       sd.Width,
		dispH:       sd.Height,
		scaleX:      scaleX,
		scaleY:      scaleY,
		hoverX:      -1,
		hoverY:      -1,
		tool:        "select",
		color:       shotColors[0],
		width:       3,
		restoreMain: restoreMain,
		rev:         mgo.NewSignal(0),
		optRev:      mgo.NewSignal(0),
		selRev:      mgo.NewSignal(0),
		fastProbe:   platform.FastWindowProbe(),
		status:      mgo.NewSignal(a.t("shot.overlay_hint")),
		text:        mgo.NewSignal(""),
		textEditing: mgo.NewSignal(false),
		editRev:     mgo.NewSignal(0),
		detectRev:   mgo.NewSignal(0),
		cursorSig:   mgo.NewSignal(s.CursorCrosshair),
		hoverSig:    mgo.NewSignal([2]float64{-1, -1}),
		dispX:       sd.X,
		dispY:       sd.Y,
		target: platform.DisplayTarget{
			Label:    sd.Label,
			X:        sd.X,
			Y:        sd.Y,
			Width:    sd.Width,
			Height:   sd.Height,
			Scale:    sd.Scale,
			WorkArea: sd.WorkArea,
		},
	}
	// 覆盖层刚出现时还没有指针移动事件：用当前光标位置初始化悬停点，
	// 让放大镜和窗口探测高亮立即出现在鼠标处（微信式体验）。
	if cursor := mygo.Screen.CursorScreenPoint(); cursor.X >= sd.X && cursor.Y >= sd.Y {
		relX := float64(cursor.X - sd.X)
		relY := float64(cursor.Y - sd.Y)
		if relX >= 0 && relY >= 0 && relX <= float64(sd.Width) && relY <= float64(sd.Height) {
			ed.hoverX = relX * scaleX
			ed.hoverY = relY * scaleY
		}
		// 初始窗口探测：覆盖层出现即高亮光标下的应用窗口。
		// 光标是全局 DIP 坐标，先减去显示器 DIP 原点再换算成图像内物理像素。
		px, py := int(float64(cursor.X-sd.X)*scaleX), int(float64(cursor.Y-sd.Y)*scaleY)
		if ed.fastProbe {
			ed.previewWindowAt(px, py)
			ed.scheduleControlDetect(px, py)
		} else {
			ed.detectWindowAt(px, py)
		}
	}
	ed.bm = mgo.NewBitmap(img)
	pos := mygo.Point{X: sd.X, Y: sd.Y}
	// 用无边框、置顶、精确覆盖目标显示器矩形的位置窗口，而不是 FullScreen：
	// FullScreen 在 macOS 会触发原生全屏动画 / 独立 Space，在 Linux 多屏下也常被
	// 窗口管理器送到主屏；无边框定位窗口在各平台都能立即出现且落在正确显示器上。
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:                  "TOL Screenshot",
		Width:                  sd.Width,
		Height:                 sd.Height,
		Position:               &pos,
		Frameless:              true,
		AlwaysOnTop:            true,
		SkipTaskbar:            true,
		DisableResize:          true,
		DisableMove:            true,
		DisableShadow:          true,
		BackgroundColor:        "#101010",
		ConsumeActivationClick: false,
		Content:                mgo.View(ed.view),
	})
	ed.win = win
	// OS 级关闭（Alt+F4 / Cmd+W / WM close）不走 ed.close()；必须同样复位
	// shotOpen 并恢复截图前隐藏的主窗口，否则截图入口之后永久失效。
	win.OnClosed(func() { ed.afterWindowClosed() })
	a.shotOpen = true
	mygo.App.Focus()
	win.Focus()
}

func (ed *shotEditor) redraw() {
	if ed.rev != nil {
		ed.rev.Set(ed.rev.Get() + 1)
	}
}

// setTool 微信式 toggle：点击已激活的标注工具再次取消（回到平移）；
// 点击新工具则切换并保持激活，直到再次点击它取消。
func (ed *shotEditor) setTool(id string) {
	if ed.tool == id {
		// 再次点击已选中的工具：取消激活回到平移（文字工具先落草稿）。
		if id == "text" {
			ed.commitPendingText()
		}
		ed.tool = "select"
		ed.optRev.Set(ed.optRev.Get() + 1)
		ed.redraw()
		return
	}
	ed.tool = id
	if id != "text" {
		ed.commitPendingText()
	}
	ed.optRev.Set(ed.optRev.Get() + 1)
	ed.redraw()
}

func (ed *shotEditor) setColor(col string) {
	if ed.color == col {
		return
	}
	ed.commitPendingText()
	ed.color = col
	ed.optRev.Set(ed.optRev.Get() + 1)
	ed.redraw()
}

func (ed *shotEditor) setWidth(w float64) {
	if ed.width == w {
		return
	}
	ed.commitPendingText()
	ed.width = w
	ed.optRev.Set(ed.optRev.Get() + 1)
	ed.redraw()
}

// setTextEditing 更新就地输入状态；信号未初始化（无窗口测试环境）时忽略。
func (ed *shotEditor) setTextEditing(v bool) {
	if ed.textEditing != nil {
		ed.textEditing.Set(v)
	}
}

// commitText 把就地输入中的文字作为文字标注落到点击处（对齐到整数像素）；空文本只关闭输入框。
func (ed *shotEditor) commitText() {
	txt := strings.TrimSpace(ed.text.Get())
	ed.setTextEditing(false)
	if txt == "" {
		return
	}
	x := clamp64(math.Round(ed.textEditPos[0]), 0, float64(ed.imgW))
	y := clamp64(math.Round(ed.textEditPos[1]), 0, float64(ed.imgH))
	ed.anns = append(ed.anns, shotx.Annotation{
		Tool: "text", X1: x, Y1: y,
		Text: txt, Color: ed.color, Width: ed.width,
	})
	ed.text.Set("")
	ed.redo = nil
	ed.refreshBar()
	ed.redraw()
}

// openTextEditor 在点击处打开就地输入框；已有草稿先落字，再在新位置继续输入。
func (ed *shotEditor) openTextEditor(x, y float64) {
	if ed.textEditing != nil && ed.textEditing.Get() {
		ed.commitText()
	}
	ed.textEditPos = [2]float64{x, y}
	ed.text.Set("")
	if ed.editRev != nil {
		ed.editRev.Set(ed.editRev.Get() + 1)
	}
	ed.setTextEditing(true)
}

// commitPendingText 在复制 / 保存 / 贴图等完成动作前把正在输入的文字落字，避免草稿丢失。
func (ed *shotEditor) commitPendingText() {
	if ed.textEditing != nil && ed.textEditing.Get() {
		ed.commitText()
	}
}

// shotControlDetectDelay 是指针停顿后做 UIA 控件级细化的等待时间。期间每次
// 移动都同步走 GDI 窗口级预览，因此高亮即时跟手，又不会对每个移动事件发起
// 跨进程 UIA 探测。
var shotControlDetectDelay = 85 * time.Millisecond

// cancelControlDetect 取消尚未触发的控件级细化，并使在途结果失效。
func (ed *shotEditor) cancelControlDetect() {
	ed.controlGen++
	if ed.controlTimer != nil {
		ed.controlTimer.Stop()
		ed.controlTimer = nil
	}
}

// previewWindowAt 在每次指针移动时同步做一次轻量 GDI 窗口级预览，让高亮
// 不必等待 UIA 往返。同一窗口内指针仍在上一控件矩形内时保留控件级高亮，
// 离开该控件才退回窗口矩形；停顿后的 scheduleControlDetect 再细化到新控件。
func (ed *shotEditor) previewWindowAt(px, py int) {
	if ed.detectRev == nil {
		return
	}
	ed.detectMu.Lock()
	closed := ed.detectClosed
	ed.detectMu.Unlock()
	if closed {
		return
	}
	ed.detectGen++
	rect, title, ok := ed.probeWindowAt(px, py)
	if !ok {
		had := ed.detectRootRect.W != 0 || ed.detectRootRect.H != 0 || ed.detectRootTitle != "" ||
			ed.detectRect.W != 0 || ed.detectRect.H != 0 || ed.detectTitle != "" || ed.detectAt != [2]int{}
		ed.detectRootRect, ed.detectRootTitle = platform.Rect{}, ""
		ed.detectRect, ed.detectTitle, ed.detectAt = platform.Rect{}, "", [2]int{}
		if had {
			ed.detectRev.Set(ed.detectRev.Get() + 1)
		}
		return
	}
	rootChanged := rect != ed.detectRootRect || title != ed.detectRootTitle
	ed.detectRootRect, ed.detectRootTitle = rect, title
	r := ed.detectRect
	inside := r.W > 0 && r.H > 0 && px >= r.X && py >= r.Y && px < r.X+r.W && py < r.Y+r.H
	changed := false
	if rootChanged || !inside {
		if ed.detectRect != rect || ed.detectTitle != title {
			ed.detectRect, ed.detectTitle = rect, title
			changed = true
		}
	}
	ed.detectAt = [2]int{px, py}
	if changed {
		ed.detectRev.Set(ed.detectRev.Get() + 1)
	}
}

// scheduleControlDetect 在指针停顿 shotControlDetectDelay 后发起 UIA 控件级
// 细化。快速移动只重置计时器并刷新最后的 GDI 预览，不排队大量跨进程探测。
func (ed *shotEditor) scheduleControlDetect(px, py int) {
	if !ed.fastProbe || ed.detectRev == nil || ed.app == nil {
		return
	}
	ed.cancelControlDetect()
	gen := ed.controlGen
	ed.controlTimer = time.AfterFunc(shotControlDetectDelay, func() {
		ed.app.postUI(func() {
			if gen != ed.controlGen {
				return
			}
			ed.controlTimer = nil
			ed.detectMu.Lock()
			closed := ed.detectClosed
			ed.detectMu.Unlock()
			if closed || ed.hasSel || ed.dragging != 0 {
				return
			}
			ed.detectWindowAt(px, py)
		})
	})
}

// detectWindowAt 在屏幕物理坐标点探测应用窗口，结果变化时更新高亮。
// 未框选状态下才生效（微信式：一旦开始框选就不再跟随窗口）。
// UIA 探测是跨进程 COM 调用（单次 20–150ms），必须异步；Windows 每次移动的
// 即时反馈由 previewWindowAt 的 GDI 预览提供，移动期间只保留最后一次待测位置。
func (ed *shotEditor) detectWindowAt(px, py int) {
	if ed.detectRev == nil {
		return
	}
	ed.detectMu.Lock()
	if ed.detectClosed {
		ed.detectMu.Unlock()
		return
	}
	// 只保留最后一次指针位置：探测中到达的新位置先记下，当前探测完成后立即
	// 用最新位置再测，保证用户停下时高亮必然与光标下窗口一致。旧实现按
	// 90ms 节流把位置存进 pending 却不安排重试，快速移动后停下会永久停留在
	// 旧窗口高亮上。
	reqGen := ed.detectGen
	ed.detectPending = [2]int{px, py}
	ed.detectPendingGen = reqGen
	ed.detectHasPending = true
	if ed.detectBusy {
		ed.detectMu.Unlock()
		return
	}
	px, py = ed.detectPending[0], ed.detectPending[1]
	reqGen = ed.detectPendingGen
	ed.detectHasPending = false
	ed.detectBusy = true
	warm := !ed.detectWarmed
	ed.detectWarmed = true
	ed.detectMu.Unlock()
	ed.launchDetect(px, py, warm, reqGen)
}

// launchDetect 启动一次后台探测。调用方已设置 detectBusy 并清掉本次位置。
// 首次探测前先预热 UIA；完成后经 postUI 回主线程提交结果并补测最新位置。
func (ed *shotEditor) launchDetect(px, py int, warm bool, gen uint64) {
	go func(px, py int, warm bool, gen uint64) {
		if warm {
			if ed.detectWarmup != nil {
				ed.detectWarmup()
			} else {
				platform.WarmupUIA()
			}
		}
		var rect platform.Rect
		var title string
		var ok bool
		if ed.detectProbe != nil {
			rect, title, ok = ed.detectProbe(px, py)
		} else {
			rect, title, ok = ed.probeControlAt(px, py)
		}
		// 信号只能在主线程写（mygo vet）：统一 postUI 回主线程提交结果 /
		// 清 busy / 消费 pending，补测也在主线程侧发起。
		ed.app.postUI(func() { ed.finishDetect(px, py, rect, title, ok, gen) })
	}(px, py, warm, gen)
}

// finishDetect 在主线程提交一次探测结果；无论结果命中还是空白桌面，
// 都要继续消费期间积累的最后位置，不能提前 return 丢掉待测点。
func (ed *shotEditor) finishDetect(px, py int, rect platform.Rect, title string, ok bool, gen uint64) {
	ed.detectMu.Lock()
	ed.detectBusy = false
	if ed.detectClosed {
		ed.detectHasPending = false
		ed.detectMu.Unlock()
		return
	}
	changed := false
	// 指针已在本结果返回前继续移动：即时 GDI 预览已更新到新位置，旧 UIA
	// 结果不能覆盖它（否则高亮会跳回上一个窗口并产生回弹）。
	if gen == ed.detectGen {
		if ok {
			// 即使矩形与旧结果相同，也要记录它对应的最新探测点；点击时据此判断
			// 异步高亮是否确实属于指针位置。
			ed.detectAt = [2]int{px, py}
			if rect != ed.detectRect || title != ed.detectTitle {
				ed.detectRect, ed.detectTitle = rect, title
				changed = true
			}
		} else if ed.detectRect.W != 0 || ed.detectRect.H != 0 || ed.detectTitle != "" {
			ed.detectRect, ed.detectTitle = platform.Rect{}, ""
			ed.detectAt = [2]int{}
			changed = true
		}
	}
	if !ed.detectHasPending {
		ed.detectMu.Unlock()
		if changed {
			ed.detectRev.Set(ed.detectRev.Get() + 1)
		}
		return
	}
	npx, npy := ed.detectPending[0], ed.detectPending[1]
	ngen := ed.detectPendingGen
	ed.detectHasPending = false
	ed.detectBusy = true
	ed.detectMu.Unlock()
	if changed {
		ed.detectRev.Set(ed.detectRev.Get() + 1)
	}
	ed.launchDetect(npx, npy, false, ngen)
}

// probeControlAt 在图像内物理像素点 (px, py) 做 UIA 控件级探测，返回同样
// 处于图像内物理像素空间的矩形。坐标换算（含多屏原点 / 混合 DPI / Retina）
// 统一由 platform 的坐标模型完成；绝不可把图像内坐标直接交给平台探测 API。
func (ed *shotEditor) probeControlAt(px, py int) (platform.Rect, string, bool) {
	if ed.target.Width > 0 && ed.target.Height > 0 {
		return platform.ProbeControlAtImagePoint(ed.target, ed.imgW, ed.imgH, px, py)
	}
	return platform.ControlRectAtPoint(px, py)
}

// probeWindowAt 是只走窗口级（GDI）的探测，坐标口径同 probeControlAt。
func (ed *shotEditor) probeWindowAt(px, py int) (platform.Rect, string, bool) {
	if ed.detectWindowProbe != nil {
		return ed.detectWindowProbe(px, py)
	}
	if ed.target.Width > 0 && ed.target.Height > 0 {
		return platform.ProbeWindowAtImagePoint(ed.target, ed.imgW, ed.imgH, px, py)
	}
	return platform.WindowRectAtPoint(px, py)
}

// selectDetectedWindow 把当前探测到的窗口矩形选为截图区域（微信式：悬停高亮 + 点击即选）。
func (ed *shotEditor) selectDetectedWindow() {
	if ed.detectRect.W <= 0 {
		return
	}
	r := ed.detectRect
	ed.sel = [4]float64{float64(r.X), float64(r.Y), float64(r.X + r.W), float64(r.Y + r.H)}
	ed.snapSel()
	if !ed.hasSel {
		// 探测矩形换算 / 夹取后为空或过小（窗口完全在图像外、坐标空间错位、
		// 或只剩 <4px 碎片）时不能留下空选区：回退为整屏选区。
		if ed.imgW >= 4 && ed.imgH >= 4 {
			ed.sel = [4]float64{0, 0, float64(ed.imgW), float64(ed.imgH)}
			ed.hasSel = true
		} else {
			ed.sel = [4]float64{}
			ed.hasSel = false
		}
	}
	ed.detectRect, ed.detectTitle = platform.Rect{}, ""
	ed.detectAt = [2]int{}
	ed.detectRev.Set(ed.detectRev.Get() + 1)
	ed.refreshBar()
	ed.redraw()
}

// cancelText 关闭就地输入框，丢弃未落下的草稿。
func (ed *shotEditor) cancelText() {
	ed.setTextEditing(false)
	ed.text.Set("")
}

func (ed *shotEditor) close() {
	if ed.win != nil {
		w := ed.win
		ed.win = nil
		w.Close()
	}
	ed.afterWindowClosed()
}

// afterWindowClosed 幂等清理窗口生命周期状态；系统关闭与 ed.close 都走这里。
func (ed *shotEditor) afterWindowClosed() {
	ed.win = nil
	ed.cancelControlDetect()
	ed.detectMu.Lock()
	ed.detectClosed = true
	ed.detectHasPending = false
	ed.detectMu.Unlock()
	ed.app.shotOpen = false
	ed.app.uncloakMainAfterCapture()
	if ed.restoreMain {
		ed.restoreMain = false
		if ed.app.mainWin != nil {
			ed.app.mainWin.ShowInactive()
		}
	}
}

// refreshBar 重新计算浮动工具栏的显隐与位置。只在选区确定 / 移动结束时调用，
// 避免拖动过程中每帧重建工具栏控件。
func (ed *shotEditor) refreshBar() {
	show := ed.hasSel && ed.dragging == 0
	if show && ed.dispW > 0 && ed.dispH > 0 {
		ed.barW = math.Min(shotBarWidth, float64(ed.dispW)-16)
		if ed.barW < 200 {
			ed.barW = math.Max(120, float64(ed.dispW)-16)
		}
		x1, y1, x2, y2 := ed.selRect()
		topInset := 8.0
		if runtime.GOOS == "darwin" {
			topInset = 32
		}
		ed.barX, ed.barY = shotBarLayout(x1, y1, x2, y2, ed.scaleX, ed.scaleY,
			ed.dispW, ed.dispH, ed.barW, shotBarHeight, topInset)
	}
	ed.barShow = show
	if ed.selRev != nil {
		ed.selRev.Set(ed.selRev.Get() + 1)
	}
}

// shotBarWidth / shotBarHeight 是单行浮动工具栏的宽度与估计高度（DIP），
// 宽度覆盖工具、色板、线宽与带标签的主次操作；高度用于决定贴选区下方还是上方。
const (
	shotBarWidth  = 880
	shotBarHeight = 48
)

// shotBarLayout 计算浮动工具栏的左上角位置：优先贴在选区下方居中，
// 下方空间不足时放到选区上方；上下都放不下则贴到屏幕底部；水平方向夹在屏幕内。
func shotBarLayout(x1, y1, x2, y2, scaleX, scaleY float64, dispW, dispH int, barW, barH, topInset float64) (float64, float64) {
	if scaleX <= 0 {
		scaleX = 1
	}
	if scaleY <= 0 {
		scaleY = 1
	}
	left, right := x1/scaleX, x2/scaleX
	if right < left {
		left, right = right, left
	}
	top, bottom := y1/scaleY, y2/scaleY
	if bottom < top {
		top, bottom = bottom, top
	}
	const gap = 8.0
	const margin = 8.0
	yMin := math.Max(topInset, margin)
	maxY := float64(dispH) - margin - barH
	y := bottom + gap
	if y > maxY {
		if above := top - gap - barH; above >= yMin {
			y = above
		} else {
			y = maxY
		}
	}
	if y < yMin {
		y = yMin
	}
	hiX := float64(dispW) - margin - barW
	if hiX < margin {
		hiX = margin
	}
	x := clamp64((left+right)/2-barW/2, margin, hiX)
	return x, y
}

// toImg 把画布内指针坐标（DIP）换算成源图像像素坐标，并限制在图像范围内。
func (ed *shotEditor) toImg(x, y float32) (float64, float64) {
	ix := float64(x) * ed.scaleX
	iy := float64(y) * ed.scaleY
	ix = clamp64(ix, 0, float64(ed.imgW))
	iy = clamp64(iy, 0, float64(ed.imgH))
	return ix, iy
}

func (ed *shotEditor) selRect() (float64, float64, float64, float64) {
	x1, x2 := minf64(ed.sel[0], ed.sel[2]), maxf64(ed.sel[0], ed.sel[2])
	y1, y2 := minf64(ed.sel[1], ed.sel[3]), maxf64(ed.sel[1], ed.sel[3])
	return x1, y1, x2, y2
}

func (ed *shotEditor) beginSelect(x, y float64) {
	// 开始框选 / 点选窗口后不再需要停顿细化；同时丢弃在途 UIA 的迟到结果。
	ed.cancelControlDetect()
	ed.detectGen++
	ed.hasSel = false
	ed.dragging = 1
	ed.anns = nil
	ed.redo = nil
	ed.active = nil
	ed.setTextEditing(false)
	ed.sel = [4]float64{x, y, x, y}
	ed.status.Set("")
	ed.refreshBar()
	ed.redraw()
}

// snapSel 把选区对齐到整数物理像素并规范顺序；过小的选区视为无效。
func (ed *shotEditor) snapSel() {
	x1, y1, x2, y2 := ed.selRect()
	x1 = clamp64(math.Round(x1), 0, float64(ed.imgW))
	x2 = clamp64(math.Round(x2), 0, float64(ed.imgW))
	y1 = clamp64(math.Round(y1), 0, float64(ed.imgH))
	y2 = clamp64(math.Round(y2), 0, float64(ed.imgH))
	if x2 < x1 {
		x1, x2 = x2, x1
	}
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	ed.sel = [4]float64{x1, y1, x2, y2}
	ed.hasSel = (x2-x1) >= 4 && (y2-y1) >= 4
}

// squareEnd 让 (x,y) 相对于 (ax,ay) 构成正方形（Shift 等比）；自动限制在图像范围内保持正方形。
func (ed *shotEditor) squareEnd(ax, ay, x, y float64) (float64, float64) {
	dx, dy := x-ax, y-ay
	d := math.Max(math.Abs(dx), math.Abs(dy))
	sx, sy := 1.0, 1.0
	if dx < 0 || (dx == 0 && dy < 0) {
		sx = -1
	}
	if dy < 0 || (dy == 0 && dx < 0) {
		sy = -1
	}
	maxDx := float64(ed.imgW) - ax
	if sx < 0 {
		maxDx = ax
	}
	maxDy := float64(ed.imgH) - ay
	if sy < 0 {
		maxDy = ay
	}
	d = math.Min(d, math.Min(maxDx, maxDy))
	return ax + d*sx, ay + d*sy
}

// snapAngle45 把箭头方向吸附到 45° 的整数倍。
func snapAngle45(ax, ay, x, y float64) (float64, float64) {
	dx, dy := x-ax, y-ay
	d := math.Hypot(dx, dy)
	step := math.Pi / 4
	ang := math.Round(math.Atan2(dy, dx)/step) * step
	return ax + d*math.Cos(ang), ay + d*math.Sin(ang)
}

// nextNumber 返回下一个序号：取现有最大序号 + 1，撤销中间某条后也不会出现重号。
func nextNumber(anns []shotx.Annotation) int {
	maxN := 0
	for _, an := range anns {
		if an.Tool == "number" && an.Number > maxN {
			maxN = an.Number
		}
	}
	return maxN + 1
}

func (ed *shotEditor) nudge(dx, dy float64) {
	if !ed.hasSel || ed.dragging != 0 {
		return
	}
	x1, y1, x2, y2 := ed.selRect()
	w, h := x2-x1, y2-y1
	maxX := math.Max(0, float64(ed.imgW)-w)
	maxY := math.Max(0, float64(ed.imgH)-h)
	nx := clamp64(x1+dx, 0, maxX)
	ny := clamp64(y1+dy, 0, maxY)
	ed.sel = [4]float64{nx, ny, nx + w, ny + h}
	ed.refreshBar()
	ed.redraw()
}

// cursorShape 按悬停位置返回光标形状（微信式）。
// 选区边缘 / 角点 → 对应缩放形状；选区内部（移动工具或未选标注工具）→ 移动；
// 其他 → 十字。canvas 的 Cursor 绑定了本函数，读取 hoverSig 建立响应依赖：
// 位置变化 → 引擎重算样式 → 系统光标同步。
func (ed *shotEditor) cursorShape() s.CursorShape {
	px, py := ed.hoverX, ed.hoverY
	if ed.hoverSig != nil {
		pos := ed.hoverSig.Get() // 响应依赖：位置变化触发光标重算
		px, py = pos[0], pos[1]
	}
	if ed.hasSel && ed.dragging == 0 {
		if mode := ed.resizeModeAt(px, py); mode != "" {
			return resizeCursor(mode)
		}
		x1, y1, x2, y2 := ed.selRect()
		if px > x1 && px < x2 && py > y1 && py < y2 && ed.tool == "select" {
			return s.CursorMove
		}
	}
	return s.CursorCrosshair
}

// updateCursor 在指针移动时同步 Win32 光标（覆盖层是自绘窗口，
// 系统不会发 WM_SETCURSOR），与样式层 cursorShape 双保险。
func (ed *shotEditor) updateCursor(x, y float64) {
	if ed.hoverSig != nil {
		ed.hoverSig.Set([2]float64{x, y}) // 同步位置供响应式求值
	}
	shape := ed.cursorShape()
	if ed.cursorSig != nil && ed.cursorSig.Peek() != shape {
		ed.cursorSig.Set(shape) // 样式层 Signal 绑定：引擎下一帧同步系统光标
	}
	switch shape {
	case s.CursorMove:
		platform.SetCursorShape("move")
	case s.CursorResizeNWSE:
		platform.SetCursorShape("nwse")
	case s.CursorResizeNESW:
		platform.SetCursorShape("nesw")
	case s.CursorResizeNS:
		platform.SetCursorShape("ns")
	case s.CursorResizeEW:
		platform.SetCursorShape("ew")
	default:
		platform.SetCursorShape("cross")
	}
}

// resizeCursor 把缩放方向映射成系统光标形状（对角 / 边缘）。
func resizeCursor(mode string) s.CursorShape {
	switch mode {
	case "nw", "se":
		return s.CursorResizeNWSE
	case "ne", "sw":
		return s.CursorResizeNESW
	case "n", "s":
		return s.CursorResizeNS
	case "e", "w":
		return s.CursorResizeEW
	}
	return s.CursorCrosshair
}

// annotationBounds 估算标注的包围盒（源图像像素坐标），用于命中检测与拖动。
// text / number 无第二端点，按字号与内容估算；pen 取轨迹包围盒。
func (ed *shotEditor) annotationBounds(an *shotx.Annotation) (float64, float64, float64, float64) {
	switch an.Tool {
	case "text":
		size := shotx.TextFontSize(an.Width)
		// 渲染宽度估算：CJK 占 1 个字号宽，其余按 0.6。
		w := 0.0
		for _, r := range an.Text {
			if r > 0x2E80 { // CJK 及以上区段
				w += size
			} else {
				w += size * 0.6
			}
		}
		return an.X1, an.Y1, an.X1 + w + size*0.3, an.Y1 + size*1.2
	case "number":
		r := math.Max(10, an.Width*4)
		return an.X1 - r, an.Y1 - r, an.X1 + r, an.Y1 + r
	case "pen":
		if len(an.Points) == 0 {
			return an.X1, an.Y1, an.X1, an.Y1
		}
		x1, y1 := an.Points[0][0], an.Points[0][1]
		x2, y2 := x1, y1
		for _, p := range an.Points {
			x1 = math.Min(x1, p[0])
			y1 = math.Min(y1, p[1])
			x2 = math.Max(x2, p[0])
			y2 = math.Max(y2, p[1])
		}
		return x1, y1, x2, y2
	default: // rect / ellipse / arrow / mosaic
		return math.Min(an.X1, an.X2), math.Min(an.Y1, an.Y2),
			math.Max(an.X1, an.X2), math.Max(an.Y1, an.Y2)
	}
}

// annotationAt 返回命中的标注索引（后画的优先，倒序遍历），未命中返回 -1。
// 命中容差 8 物理像素 + 线宽。
func (ed *shotEditor) annotationAt(x, y float64) int {
	tol := math.Max(8, 8*ed.scaleX)
	for i := len(ed.anns) - 1; i >= 0; i-- {
		an := &ed.anns[i]
		bx1, by1, bx2, by2 := ed.annotationBounds(an)
		w := math.Max(an.Width, 3)
		hx1, hy1 := bx1-tol-w, by1-tol-w
		hx2, hy2 := bx2+tol+w, by2+tol+w
		if x >= hx1 && x <= hx2 && y >= hy1 && y <= hy2 {
			return i
		}
	}
	return -1
}

// resizeModeAt 命中选区边缘 / 角点时返回缩放方向（n/s/e/w/ne/nw/se/sw），否则返回空串。
func (ed *shotEditor) resizeModeAt(x, y float64) string {
	if !ed.hasSel {
		return ""
	}
	x1, y1, x2, y2 := ed.selRect()
	// 微信式命中宽度：8 物理像素（太小会让转角几乎无法命中）。
	tolX := math.Max(8, 8*ed.scaleX)
	tolY := math.Max(8, 8*ed.scaleY)
	if x < x1-tolX || x > x2+tolX || y < y1-tolY || y > y2+tolY {
		return ""
	}
	nearL := math.Abs(x-x1) <= tolX
	nearR := math.Abs(x-x2) <= tolX
	nearT := math.Abs(y-y1) <= tolY
	nearB := math.Abs(y-y2) <= tolY
	switch {
	case nearL && nearT:
		return "nw"
	case nearR && nearT:
		return "ne"
	case nearL && nearB:
		return "sw"
	case nearR && nearB:
		return "se"
	case nearL:
		return "w"
	case nearR:
		return "e"
	case nearT:
		return "n"
	case nearB:
		return "s"
	}
	return ""
}

func (ed *shotEditor) applyResize(x, y float64) {
	x = clamp64(x, 0, float64(ed.imgW))
	y = clamp64(y, 0, float64(ed.imgH))
	x1, y1 := ed.resizeStart[0], ed.resizeStart[1]
	x2, y2 := ed.resizeStart[2], ed.resizeStart[3]
	if strings.Contains(ed.resizeMode, "w") {
		x1 = x
	}
	if strings.Contains(ed.resizeMode, "e") {
		x2 = x
	}
	if strings.Contains(ed.resizeMode, "n") {
		y1 = y
	}
	if strings.Contains(ed.resizeMode, "s") {
		y2 = y
	}
	ed.sel = [4]float64{x1, y1, x2, y2}
}

func (ed *shotEditor) press(x, y float64, clicks int) {
	// 画布上任何新的按下都先处理正在输入的文字：原本点选区内部续写由
	// openTextEditor 负责，点别处（缩放边缘 / 新框选 / 双击复制）也不能让草稿悬空。
	ed.commitPendingText()
	if clicks >= 2 && ed.hasSel {
		ed.confirm(false)
		return
	}
	if ed.hasSel {
		// 微信式层级：已画标注在上层，命中标注优先于选区缩放边缘（标注
		// 常贴着选区边画，若边缘优先将永远拖不到标注）。
		if ed.tool == "select" {
			if idx := ed.annotationAt(x, y); idx >= 0 {
				ed.dragging = 5
				ed.annDragIdx = idx
				ed.annDragFrom = [2]float64{x, y}
				ed.redraw()
				return
			}
		}
		if mode := ed.resizeModeAt(x, y); mode != "" {
			ed.dragging = 4
			ed.resizeMode = mode
			x1, y1, x2, y2 := ed.selRect()
			ed.resizeStart = [4]float64{x1, y1, x2, y2}
			ed.status.Set("")
			ed.refreshBar()
			return
		}
		x1, y1, x2, y2 := ed.selRect()
		inside := x > x1 && x < x2 && y > y1 && y < y2
		if !inside {
			ed.beginSelect(x, y)
			return
		}
		ed.status.Set("")
		switch ed.tool {
		case "select":
			ed.dragging = 3
			ed.moveFrom = [4]float64{x1, y1, x2, y2}
			ed.dragX, ed.dragY = x, y
			ed.refreshBar()
		case "number":
			ed.anns = append(ed.anns, shotx.Annotation{
				Tool: "number", X1: x, Y1: y, Number: nextNumber(ed.anns),
				Color: ed.color, Width: ed.width,
			})
			ed.redo = nil
			ed.redraw()
		case "text":
			// 微信式就地输入：在点击处弹出输入框，Enter 落字、Esc 取消。
			ed.openTextEditor(x, y)
		default:
			ed.dragging = 2
			ed.active = &shotx.Annotation{
				Tool: ed.tool, X1: x, Y1: y, X2: x, Y2: y,
				Color: ed.color, Width: ed.width,
			}
			if ed.tool == "pen" {
				ed.active.Points = [][2]float64{{x, y}}
			}
			ed.redraw()
		}
		return
	}
	// 微信式窗口选择：悬停高亮窗口后单击即把该窗口选为截图区域；
	// 按住拖动仍走手动框选（用户意图明确时不抢操作）。
	if ed.detectRect.W > 0 && ed.text.Get() == "" && ed.dragging == 0 && !ed.hasSel {
		// 记录按下位置，松开时若没有拖动则选中窗口；拖动了则保留 beginSelect。
		ed.pressWindowAt = [2]float64{x, y}
	} else {
		ed.pressWindowAt = [2]float64{}
	}
	ed.pressFresh = true
	ed.beginSelect(x, y)
}

func (ed *shotEditor) move(x, y float64, shift bool) {
	ed.hoverX, ed.hoverY = x, y
	if ed.hoverSig != nil {
		ed.hoverSig.Set([2]float64{x, y}) // 触发 Cursor 函数式绑定重算
	}
	// 微信式光标：悬停边缘 / 角变缩放形状，选区内（移动工具）变移动，
	// 其他位置保持十字；标注工具下始终十字便于精确定位。
	ed.updateCursor(x, y)
	switch ed.dragging {
	case 0:
		if !ed.hasSel {
			// 微信式窗口探测：未框选时悬停高亮光标下的应用窗口。
			px, py := int(x), int(y)
			if ed.fastProbe {
				ed.previewWindowAt(px, py)
				ed.scheduleControlDetect(px, py)
			} else {
				ed.detectWindowAt(px, py)
			}
			ed.redraw()
		}
	case 1:
		ax, ay := ed.sel[0], ed.sel[1]
		if shift {
			x, y = ed.squareEnd(ax, ay, x, y)
		}
		ed.sel[2], ed.sel[3] = x, y
		ed.redraw()
	case 2:
		if ed.active == nil {
			return
		}
		if shift {
			switch ed.active.Tool {
			case "rect", "ellipse":
				x, y = ed.squareEnd(ed.active.X1, ed.active.Y1, x, y)
			case "arrow":
				x, y = snapAngle45(ed.active.X1, ed.active.Y1, x, y)
				x = clamp64(x, 0, float64(ed.imgW))
				y = clamp64(y, 0, float64(ed.imgH))
			}
		}
		ed.active.X2, ed.active.Y2 = x, y
		if ed.active.Tool == "pen" {
			ed.active.Points = append(ed.active.Points, [2]float64{x, y})
		}
		ed.redraw()
	case 3:
		dx, dy := x-ed.dragX, y-ed.dragY
		x1, y1, x2, y2 := ed.moveFrom[0], ed.moveFrom[1], ed.moveFrom[2], ed.moveFrom[3]
		w, h := x2-x1, y2-y1
		nx := clamp64(x1+dx, 0, math.Max(0, float64(ed.imgW)-w))
		ny := clamp64(y1+dy, 0, math.Max(0, float64(ed.imgH)-h))
		ed.sel = [4]float64{nx, ny, nx + w, ny + h}
		ed.redraw()
	case 4:
		// 微信式：Shift 拖角等比缩放（保持宽高比）。
		if shift && len(ed.resizeMode) == 2 {
			ed.resizeEqual(x, y)
		} else {
			ed.applyResize(x, y)
		}
		ed.redraw()
	case 5:
		// 拖动已画的标注：整体平移（dx,dy 加到所有坐标字段）。
		if ed.annDragIdx < 0 || ed.annDragIdx >= len(ed.anns) {
			return
		}
		dx, dy := x-ed.annDragFrom[0], y-ed.annDragFrom[1]
		if dx == 0 && dy == 0 {
			return
		}
		ed.annDragFrom = [2]float64{x, y}
		an := &ed.anns[ed.annDragIdx]
		an.X1 += dx
		an.Y1 += dy
		an.X2 += dx
		an.Y2 += dy
		for i := range an.Points {
			an.Points[i][0] += dx
			an.Points[i][1] += dy
		}
		ed.redraw()
	}
}

func (ed *shotEditor) release(x, y float64, shift bool) {
	switch ed.dragging {
	case 5:
		// 拖动标注结束：无收尾动作（坐标已随 move 增量更新）。
		ed.dragging = 0
		ed.annDragIdx = -1
	case 1:
		if shift {
			ax, ay := ed.sel[0], ed.sel[1]
			x, y = ed.squareEnd(ax, ay, x, y)
		}
		ed.sel[2], ed.sel[3] = x, y
		ed.dragging = 0
		ed.snapSel()
		if !ed.hasSel {
			// 单击（没有拖动）：有探测窗口则选中该窗口（微信式），否则退出截图。
			ed.pressFresh = false
			if ed.pressWindowAt[0] != 0 || ed.pressWindowAt[1] != 0 {
				px, py := int(ed.pressWindowAt[0]), int(ed.pressWindowAt[1])
				// 只有高亮确实由当前按下点探测产生时才采用异步结果；快速移动后
				// 立即点击时 detectRect 可能还是上一个窗口（或桌面），必须按按下点
				// 同步重测，避免把旧窗口 / 错误矩形选进截图。
				if ed.detectRect.W > 0 && ed.detectAt == [2]int{px, py} {
					ed.selectDetectedWindow()
					return
				}
				if rect, title, ok := ed.probeWindowAt(px, py); ok {
					ed.detectRect, ed.detectTitle = rect, title
					ed.selectDetectedWindow()
					return
				}
			}
			ed.close()
			return
		}
		ed.pressWindowAt = [2]float64{}
		ed.pressFresh = false
		ed.refreshBar()
		ed.redraw()
	case 2:
		ed.dragging = 0
		if ed.active == nil {
			return
		}
		if shift {
			switch ed.active.Tool {
			case "rect", "ellipse":
				x, y = ed.squareEnd(ed.active.X1, ed.active.Y1, x, y)
			case "arrow":
				x, y = snapAngle45(ed.active.X1, ed.active.Y1, x, y)
				x = clamp64(x, 0, float64(ed.imgW))
				y = clamp64(y, 0, float64(ed.imgH))
			}
		}
		ed.active.X2, ed.active.Y2 = x, y
		if ed.active.Tool == "pen" {
			ed.active.Points = append(ed.active.Points, [2]float64{x, y})
		}
		if ed.active.Tool == "pen" {
			if len(ed.active.Points) < 2 {
				ed.active = nil
				ed.redraw()
				return
			}
		} else {
			x1, x2 := minf64(ed.active.X1, ed.active.X2), maxf64(ed.active.X1, ed.active.X2)
			y1, y2 := minf64(ed.active.Y1, ed.active.Y2), maxf64(ed.active.Y1, ed.active.Y2)
			if (x2-x1) < 2 && (y2-y1) < 2 {
				ed.active = nil
				ed.redraw()
				return
			}
		}
		ed.anns = append(ed.anns, *ed.active)
		ed.redo = nil
		ed.active = nil
		ed.redraw()
	case 3:
		ed.dragging = 0
		ed.snapSel()
		ed.refreshBar()
		ed.redraw()
	case 4:
		ed.dragging = 0
		// 松开时按 Shift 状态收尾：等比缩放补一次终值。
		if shift && len(ed.resizeMode) == 2 {
			ed.resizeEqual(x, y)
		} else {
			ed.applyResize(x, y)
		}
		ed.snapSel()
		if !ed.hasSel {
			// 缩得太小时恢复原选区，避免选区消失。
			ed.sel = ed.resizeStart
			ed.hasSel = true
		}
		ed.refreshBar()
		ed.redraw()
	}
}

func (ed *shotEditor) view() {
	tr := ed.app.t
	t := mgo.Untrack(mgo.Current().Theme)
	mgo.Shortcut(0, mgo.KeyEscape, func() {
		// 正在就地输入文字时 Esc 只取消输入；否则退出截图。
		if ed.textEditing.Get() {
			ed.cancelText()
			return
		}
		ed.close()
	})
	mgo.Shortcut(0, mgo.KeyEnter, func() { ed.confirm(false) })
	mgo.Shortcut(0, mgo.KeyC, ed.copyHoverColor)
	mgo.Shortcut(mgo.Cmd, mgo.KeyC, func() { ed.confirm(false) })
	mgo.Shortcut(mgo.Cmd, mgo.KeyS, func() { ed.confirm(true) })
	mgo.Shortcut(mgo.Cmd, mgo.KeyZ, ed.undo)
	mgo.Shortcut(mgo.Cmd|mgo.Shift, mgo.KeyZ, ed.redoLast)
	mgo.Shortcut(mgo.Cmd, mgo.KeyY, ed.redoLast)
	for _, n := range []struct {
		key    mgo.Key
		dx, dy float64
	}{
		{mgo.KeyLeft, -1, 0},
		{mgo.KeyRight, 1, 0},
		{mgo.KeyUp, 0, -1},
		{mgo.KeyDown, 0, 1},
	} {
		n := n
		mgo.Shortcut(0, n.key, func() { ed.nudge(n.dx, n.dy) })
		mgo.Shortcut(mgo.Shift, n.key, func() { ed.nudge(n.dx*10, n.dy*10) })
	}

	root := mgo.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(18, 18, 18)))
	root.Children(func() {
		// 画布铺满整个覆盖层（图像按 1:1 物理像素显示），工具栏浮在上方；
		// 光标形状随悬停位置变化（微信式：边缘缩放 / 选区移动 / 其他十字）。
		canvas := mgo.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(0, 0, 0)), s.Cursor(ed.cursorSig))
		canvas.Draw(func(p *mgo.Painter, r mgo.Rect) {
			_ = ed.rev.Peek()
			if ed.detectRev != nil {
				_ = ed.detectRev.Peek() // 窗口探测高亮变化时重绘
			}
			p.Image(ed.bm, r, mgo.FillBox)
			scale := float32(ed.scaleX)
			if scale <= 0 {
				scale = 1
			}
			pos := func(x, y float64) (float32, float32) {
				return r.X + float32(x)/scale, r.Y + float32(y)/float32(ed.scaleY)
			}
			dark := s.RGBA(0, 0, 0, 0.5)
			showSel := ed.hasSel || ed.dragging == 1
			x1, y1, x2, y2 := ed.selRect()
			hasArea := showSel && (x2-x1) >= 0.5 && (y2-y1) >= 0.5
			// 微信式窗口探测：悬停窗口保持原亮度（不蒙灰），只有窗口外暗化。
			detectActive := !ed.hasSel && ed.dragging == 0 && ed.detectRect.W > 0
			if !hasArea && !detectActive {
				p.Fill(r, dark, 0)
			} else if hasArea {
				dx1, dy1 := pos(x1, y1)
				dx2, dy2 := pos(x2, y2)
				p.Fill(mgo.Rect{X: r.X, Y: r.Y, W: r.W, H: dy1 - r.Y}, dark, 0)
				p.Fill(mgo.Rect{X: r.X, Y: dy2, W: r.W, H: r.Y + r.H - dy2}, dark, 0)
				p.Fill(mgo.Rect{X: r.X, Y: dy1, W: dx1 - r.X, H: dy2 - dy1}, dark, 0)
				p.Fill(mgo.Rect{X: dx2, Y: dy1, W: r.X + r.W - dx2, H: dy2 - dy1}, dark, 0)
				p.Border(mgo.Rect{X: dx1, Y: dy1, W: dx2 - dx1, H: dy2 - dy1}, t.Accent, 2, 0)
				// 尺寸提示（物理像素）
				label := fmt.Sprintf("%d × %d", int(math.Round(x2-x1)), int(math.Round(y2-y1)))
				layout := p.ShapeText(label, s.FontSize(13), 0)
				lx := dx1
				ly := dy1 - layout.Height - 10
				if ly < r.Y+4 {
					ly = dy1 + 8
				}
				lx = clampf(lx, r.X+4, r.X+r.W-layout.Width-16)
				p.Fill(mgo.Rect{X: lx - 6, Y: ly - 4, W: layout.Width + 12, H: layout.Height + 8}, s.RGBA(0, 0, 0, 0.78), 4)
				p.Text(layout, lx, ly, s.RGB(255, 255, 255))
				// 四角与四边中点小方块，提示可拖拽缩放。
				if ed.hasSel && ed.dragging != 1 {
					hs := float32(6)
					mx, my := (dx1+dx2)/2, (dy1+dy2)/2
					for _, pt := range [][2]float32{
						{dx1, dy1}, {mx, dy1}, {dx2, dy1},
						{dx1, my}, {dx2, my},
						{dx1, dy2}, {mx, dy2}, {dx2, dy2},
					} {
						p.Fill(mgo.Rect{X: pt[0] - hs/2, Y: pt[1] - hs/2, W: hs, H: hs}, t.Accent, 1)
					}
				}
			}
			// 十字辅助线：未框选或正在框选时跟随指针
			if (!ed.hasSel || ed.dragging == 1) && ed.hoverX >= 0 {
				hx, hy := pos(ed.hoverX, ed.hoverY)
				guide := s.RGBA(255, 255, 255, 0.55)
				p.Fill(mgo.Rect{X: hx, Y: r.Y, W: 1, H: r.H}, guide, 0)
				p.Fill(mgo.Rect{X: r.X, Y: hy, W: r.W, H: 1}, guide, 0)
			}
			// 微信式窗口探测高亮：未框选时悬停的应用窗口亮起（不蒙灰），
			// 仅窗口外暗化 + 白色边框醒目提示。
			if !ed.hasSel && ed.dragging == 0 {
				dr := ed.detectRect
				if dr.W > 0 {
					dx1, dy1 := pos(float64(dr.X), float64(dr.Y))
					dx2, dy2 := pos(float64(dr.X+dr.W), float64(dr.Y+dr.H))
					mask := s.RGBA(0, 0, 0, 0.5)
					p.Fill(mgo.Rect{X: r.X, Y: r.Y, W: r.W, H: dy1 - r.Y}, mask, 0)
					p.Fill(mgo.Rect{X: r.X, Y: dy2, W: r.W, H: r.Y + r.H - dy2}, mask, 0)
					p.Fill(mgo.Rect{X: r.X, Y: dy1, W: dx1 - r.X, H: dy2 - dy1}, mask, 0)
					p.Fill(mgo.Rect{X: dx2, Y: dy1, W: r.X + r.W - dx2, H: dy2 - dy1}, mask, 0)
					p.Border(mgo.Rect{X: dx1, Y: dy1, W: dx2 - dx1, H: dy2 - dy1}, s.RGB(255, 255, 255), 2, 0)
				}
			}
			draw := func(an shotx.Annotation) {
				col := shotxColor(an.Color)
				x1, y1 := pos(an.X1, an.Y1)
				x2, y2 := pos(an.X2, an.Y2)
				wPx := an.Width
				if wPx <= 0 {
					wPx = 3
				}
				// 线宽在源图中按像素计；画布坐标是 DIP，需要除以缩放比才与导出效果一致。
				w := float32(wPx / ed.scaleX)
				if w < 1 {
					w = 1
				}
				switch an.Tool {
				case "rect":
					p.Border(mgo.Rect{X: minf(x1, x2), Y: minf(y1, y2), W: absf(x2 - x1), H: absf(y2 - y1)}, col, w, 0)
				case "ellipse":
					cx, cy := (x1+x2)/2, (y1+y2)/2
					rx, ry := absf(x2-x1)/2, absf(y2-y1)/2
					const steps = 48
					pts := make([][2]float32, 0, steps+1)
					for i := 0; i < steps; i++ {
						a := 2 * math.Pi * float64(i) / float64(steps)
						pts = append(pts, [2]float32{
							cx + rx*float32(math.Cos(a)),
							cy + ry*float32(math.Sin(a)),
						})
					}
					pts = append(pts, pts[0])
					p.StrokePolyline(pts, w, col)
				case "arrow":
					p.StrokePolyline([][2]float32{{x1, y1}, {x2, y2}}, w, col)
					ang := math.Atan2(float64(y2-y1), float64(x2-x1))
					ln := float32(math.Max(12, wPx*4) / ed.scaleX)
					var head [][2]float32
					for _, d := range []float64{math.Pi / 6, -math.Pi / 6} {
						head = append(head, [2]float32{
							x2 - ln*float32(math.Cos(ang+d)),
							y2 - ln*float32(math.Sin(ang+d)),
						})
					}
					// 两翼与箭杆端点连成一条折线，交点处圆角衔接更自然。
					p.StrokePolyline([][2]float32{head[0], {x2, y2}, head[1]}, w, col)
				case "pen":
					if len(an.Points) >= 2 {
						pts := make([][2]float32, 0, len(an.Points))
						for _, pt := range an.Points {
							ax, ay := pos(pt[0], pt[1])
							pts = append(pts, [2]float32{ax, ay})
						}
						p.StrokePolyline(pts, w, col)
					}
				case "mosaic":
					ed.drawMosaicCanvas(p, r, an, pos)
				case "number":
					rImg := math.Max(10, wPx*4)
					radDIP := float32(rImg / ed.scaleX)
					p.Fill(mgo.Rect{X: x1 - radDIP, Y: y1 - radDIP, W: radDIP * 2, H: radDIP * 2}, col, radDIP)
					num := fmt.Sprintf("%d", an.Number)
					sizeDIP := float32(math.Max(10, rImg*1.15) / ed.scaleX)
					layout := p.ShapeText(num, s.FontSize(sizeDIP), 0)
					p.Text(layout, x1-layout.Width/2, y1-layout.Height/2, s.RGB(255, 255, 255))
				case "text":
					sizeDIP := float32(shotx.TextFontSize(wPx) / ed.scaleX)
					if sizeDIP < 6 {
						sizeDIP = 6
					}
					layout := p.ShapeText(an.Text, s.FontSize(sizeDIP), 0)
					// 纯色文字，与导出（shotx.drawTextWithFace）完全一致：不再画
					// 半透明黑色偏移副本当阴影——红色等彩色文字会被它衬出「黑色
					// 背景」（密集中文的黑影露出右下边缘），且导出图像里本来
					// 就没有这层，预览必须与保存结果一致。
					p.Text(layout, x1, y1, col)
				}
			}
			for _, an := range ed.anns {
				draw(an)
			}
			if ed.active != nil {
				draw(*ed.active)
			}
			// 未框选时跟随指针显示像素放大镜与颜色值（微信式取色）。
			ed.drawMagnifier(p)
		})
		// 无按键悬停移动走 OnPointerMove（引擎只把按下拖动的 move 发给
		// OnPointer）——吸图探测与光标更新都依赖它。
		canvas.OnPointerMove(func(x, y float32) {
			ix, iy := ed.toImg(x, y)
			ed.move(ix, iy, false)
		})
		canvas.OnPointer(func(ev mgo.PointerEvent) {
			x, y := ed.toImg(ev.X, ev.Y)
			shift := ev.Mods&mgo.Shift != 0
			switch ev.Kind {
			case mgo.PointerPress:
				if ev.Button == 1 {
					// 微信式交互：右键任意位置直接退出截图。
					ed.close()
					return
				}
				if ev.Button != 0 {
					return
				}
				ed.hoverX, ed.hoverY = x, y
				ed.press(x, y, ev.Clicks)
			case mgo.PointerMove:
				ed.move(x, y, shift) // 按下拖动（框选 / 标注 / 缩放 / 平移）
			case mgo.PointerRelease:
				if ev.Button != 0 {
					return
				}
				ed.release(x, y, shift)
			}
		})
		mgo.Effect(func() {
			ed.rev.Get()
			ed.detectRev.Get() // 探测高亮变化 → 重绘画布（吸图跟随鼠标移动）
			canvas.Repaint()
		})

		// 浮动工具栏：圆角阴影卡片 + 分段工具 / 色板 / 线宽 / 带标签主次操作，
		// 紧贴选区下方（空间不足时放上方）；未框选或拖动选区时隐藏。
		mgo.Dynamic(func() {
			_ = ed.selRev.Get()
			if !ed.barShow {
				return
			}
			sep := func() {
				mgo.Box().Style(s.Width(1), s.Height(t.Space(4)), s.Background(t.Border))
			}
			bar := mgo.Row().Style(
				s.Position(s.Absolute),
				s.Left(ed.barX),
				s.Top(ed.barY),
				s.Width(ed.barW),
				s.Background(t.Surface),
				s.BorderWidth(1),
				s.BorderColor(t.Border),
				s.Radius(t.Space(2.5)),
				s.Padding(t.Space(1), t.Space(1.75)),
				s.Gap(t.Space(1.5)),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(0, 0, 0, 0.24)}),
			)
			// 分段工具栏里的图标按钮：32×32 命中区、圆角、选中用主题强调色，
			// 非选中悬停只变表面色，保持安静且不出现对比度不足的图标。
			iconBox := func(id, label string, active bool, onClick func(), disabled ...bool) {
				bg := s.Transparent
				icoColor := t.Text
				hoverBg := t.SurfacePressed
				if active {
					bg, icoColor, hoverBg = t.Accent, t.AccentText, t.AccentHover
				}
				off := len(disabled) > 0 && disabled[0]
				ant.Tooltip(label, func() {
					mgo.Box().Style(
						s.Width(t.Space(8)), s.Height(t.Space(8)),
						s.Background(bg),
						s.Radius(t.Space(1.5)),
						s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.Background(hoverBg)),
					).Role(mgo.RoleButton).Label(label).Selected(active).Focusable().Disabled(off).OnClick(onClick).Children(func() {
						ant.Icon(shotToolIcons[id], ant.IconSizeDIP(16), ant.IconColor(icoColor))
					})
				})
			}
			rail := func(children func()) {
				mgo.Row().Style(
					s.Height(t.Space(8)),
					s.Background(t.SurfaceHover),
					s.Radius(t.Space(1.75)),
					s.Align(s.Center),
				).Children(children)
			}
			bar.Children(func() {
				// 专业截图工具布局：左侧工具 / 撤销重做 → 中部颜色与线宽 →
				// 右侧完成动作（复制 / 保存为带标签主次按钮，贴图 / 钉图 / 关闭为图标）。
				mgo.Dynamic(func() {
					_ = ed.optRev.Get()
					rail(func() {
						tools := []struct{ id, label string }{
							{"ellipse", tr("shot.tool.ellipse")},
							{"rect", tr("shot.tool.rect")},
							{"arrow", tr("shot.tool.arrow")},
							{"pen", tr("shot.tool.pen")},
							{"mosaic", tr("shot.tool.mosaic")},
							{"text", tr("shot.tool.text")},
							{"number", tr("shot.tool.number")},
						}
						for _, tb := range tools {
							tb := tb
							iconBox(tb.id, tb.label, ed.tool == tb.id, func() { ed.setTool(tb.id) })
						}
						mgo.Box().Style(s.Width(1), s.Height(t.Space(4)), s.Background(t.Border), s.Margin(0, t.Space(0.5)))
						iconBox("undo", tr("shot.tool.undo"), false, ed.undo, len(ed.anns) == 0)
						iconBox("redo", tr("shot.tool.redo"), false, ed.redoLast, len(ed.redo) == 0)
					})
				})
				sep()
				// 颜色：圆形色板带选中环，悬停用主题强调色描边。
				mgo.Dynamic(func() {
					_ = ed.optRev.Get()
					mgo.Row().Style(
						s.Height(t.Space(8)),
						s.Padding(0, t.Space(1.5)),
						s.Gap(t.Space(1)),
						s.Background(t.SurfaceHover),
						s.Radius(t.Space(1.75)),
						s.Align(s.Center),
					).Children(func() {
						for i, col := range shotColors {
							i, col := i, col
							c := shotx.ParseColor(col)
							bw := float32(1)
							bc := t.Border
							if ed.color == col {
								bw, bc = 2, t.Accent
							}
							mgo.Box().Style(
								s.Width(t.Space(5.5)), s.Height(t.Space(5.5)),
								s.Radius(t.Space(2.75)),
								s.BorderWidth(bw),
								s.BorderColor(bc),
								s.Align(s.Center), s.Justify(s.Center),
								s.Hover(s.BorderColor(t.Accent)),
							).Role(mgo.RoleButton).Label(tr(shotColorLabelKeys[i])).
								Selected(ed.color == col).Focusable().
								OnClick(func() { ed.setColor(col) }).Children(func() {
								mgo.Box().Style(
									s.Width(t.Space(3.5)), s.Height(t.Space(3.5)),
									s.Radius(t.Space(1.75)),
									s.Background(s.RGB(c.R, c.G, c.B)),
								)
							})
						}
					})
				})
				// 线宽三档：细 / 中 / 粗线条图标，选中态用同一强调色背景。
				mgo.Dynamic(func() {
					_ = ed.optRev.Get()
					rail(func() {
						for _, wk := range []struct {
							id string
							w  float64
						}{{"width1", 1}, {"width3", 3}, {"width6", 6}} {
							wk := wk
							iconBox(wk.id, tr(shotWidthLabel(wk.w)), ed.width == wk.w, func() { ed.setWidth(wk.w) })
						}
					})
				})
				sep()
				// 复制（主操作）：实心 accent + 图标 + 文本；保存为次级带边框按钮。
				ant.Tooltip(tr("shot.copy_tip"), func() {
					mgo.Row().Style(
						s.Height(t.Space(8)), s.Padding(0, t.Space(2.25)), s.Gap(t.Space(0.75)),
						s.Background(t.Accent),
						s.Radius(t.Space(1.75)),
						s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.Background(t.AccentHover)),
					).Role(mgo.RoleButton).Label(tr("shot.copy_tip")).Focusable().
						OnClick(func() { ed.confirm(false) }).Children(func() {
						ant.Icon(shotToolIcons["copy"], ant.IconSizeDIP(15), ant.IconColor(t.AccentText))
						mgo.Text(tr("shot.copy")).Style(
							s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(t.AccentText),
						)
					})
				})
				ant.Tooltip(tr("shot.save"), func() {
					mgo.Row().Style(
						s.Height(t.Space(8)), s.Padding(0, t.Space(2)), s.Gap(t.Space(0.75)),
						s.Background(s.Transparent),
						s.BorderWidth(1), s.BorderColor(t.Border),
						s.Radius(t.Space(1.75)),
						s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.Background(t.SurfacePressed)),
					).Role(mgo.RoleButton).Label(tr("shot.save")).Focusable().
						OnClick(func() { ed.confirm(true) }).Children(func() {
						ant.Icon(shotToolIcons["save"], ant.IconSizeDIP(15), ant.IconColor(t.Text))
						mgo.Text(tr("shot.save")).Style(
							s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(t.Text),
						)
					})
				})
				iconBox("attach", tr("shot.attach"), false, ed.attach)
				iconBox("pin", tr("shot.pin"), false, ed.pinDesktop)
				iconBox("cancel", tr("shot.cancel"), false, ed.close)
			})
		})

		// 底部轻提示 / 错误提示。macOS 底部给程序坞让出空间。
		toastBottom := t.Space(13)
		if runtime.GOOS == "darwin" {
			toastBottom = 88
		}
		mgo.Row().Style(
			s.Position(s.Absolute),
			s.Left(0), s.Right(0), s.Bottom(toastBottom),
			s.Justify(s.Center), s.Align(s.Center),
		).Children(func() {
			mgo.Dynamic(func() {
				if st := ed.status.Get(); st != "" {
					mgo.Box().Style(
						s.Background(t.Surface),
						s.BorderWidth(1),
						s.BorderColor(t.Border),
						s.Radius(t.Radius),
						s.Padding(t.Space(1), t.Space(2)),
						s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.3)}),
					).Children(func() {
						ant.Paragraph(st, ant.TextStrong())
					})
				}
			})
		})

		// 文字工具就地输入框：微信式，点哪弹哪，弹出即自动聚焦可直接输入。
		// Enter 落字，Esc 取消；已打开时再次点击新位置会先落字再移过去。
		mgo.Dynamic(func() {
			if !ed.textEditing.Get() {
				return
			}
			if ed.editRev != nil {
				_ = ed.editRev.Get()
			}
			scX, scY := ed.scaleX, ed.scaleY
			if scX <= 0 {
				scX = 1
			}
			if scY <= 0 {
				scY = 1
			}
			tx, ty := ed.textEditPos[0]/scX, ed.textEditPos[1]/scY
			edge := float64(t.Space(2))
			ex, ey := shotTextEditorPos(tx, ty, float64(ed.dispW), float64(ed.dispH),
				float64(t.Space(88)), float64(t.Space(12)), edge)
			editor := mgo.Row().Style(
				s.Position(s.Absolute),
				s.Left(float32(ex)),
				s.Top(float32(ey)),
				s.Background(t.Surface),
				s.BorderWidth(1),
				s.BorderColor(t.Accent),
				s.Radius(t.Radius),
				s.Padding(t.Space(1), t.Space(1.5)),
				s.Gap(t.Space(1)),
				s.Align(s.Center),
				s.MinWidth(t.Space(80)),
				s.MaxWidth(t.Space(140)),
				s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.4)}),
			)
			editor.Children(func() {
				// 用原生 TextInput 才能把焦点直接给到输入框（AutoFocus），
				// 弹出后无需再点一下即可打字；外框由本行统一提供样式。
				mgo.TextInput(ed.text).
					Placeholder(tr("shot.text_placeholder")).
					OnSubmit(ed.commitText).
					Label(tr("shot.tool.text")).
					AutoFocus().
					Style(
						s.Grow(1),
						s.MinWidth(0),
						s.Height(t.Space(6)),
						s.MinHeight(0),
						s.Padding(0, t.Space(1)),
						s.Radius(0),
						s.BorderWidth(0),
						s.Background(t.Surface),
					)
				ant.Tooltip(tr("shot.text_confirm_tip"), func() {
					ant.Button("", ant.Size(ant.Small), ant.Primary(), ant.ButtonIcon(ant.Check), ant.AriaLabel(tr("shot.text_confirm")), ant.OnClick(ed.commitText))
				})
				ant.Tooltip(tr("shot.cancel_tip"), func() {
					ant.Button("", ant.Size(ant.Small), ant.ButtonText(), ant.ButtonIcon(ant.Close), ant.AriaLabel(tr("shot.cancel")), ant.OnClick(ed.cancelText))
				})
			})
		})
	})
}

// shotTextEditorPos 把就地输入框夹在屏幕内：靠近右 / 下边缘时向左 / 上让出输入框尺寸。
func shotTextEditorPos(x, y, dispW, dispH, editorW, editorH, edge float64) (float64, float64) {
	if edge < 0 {
		edge = 0
	}
	nx := clamp64(x, edge, math.Max(edge, dispW-editorW-edge))
	ny := clamp64(y, edge, math.Max(edge, dispH-editorH-edge))
	return nx, ny
}

func shotxColor(hex string) s.Color {
	c := shotx.ParseColor(hex)
	return s.RGB(c.R, c.G, c.B)
}

// shotPixel 取源图像 (x, y) 处像素的 8 位 RGB，越界时夹到图像边缘。
func shotPixel(img image.Image, x, y int) (uint8, uint8, uint8) {
	b := img.Bounds()
	if b.Empty() {
		return 0, 0, 0
	}
	if x < b.Min.X {
		x = b.Min.X
	} else if x >= b.Max.X {
		x = b.Max.X - 1
	}
	if y < b.Min.Y {
		y = b.Min.Y
	} else if y >= b.Max.Y {
		y = b.Max.Y - 1
	}
	r, g, bb, _ := img.At(x, y).RGBA()
	return uint8(r >> 8), uint8(g >> 8), uint8(bb >> 8)
}

// shotMagnifierPos 计算放大镜面板的位置：默认放在指针右下方，靠近屏幕右边 / 下边时自动翻到另一侧。
func shotMagnifierPos(cx, cy, w, h, dispW, dispH float32) (float32, float32) {
	const gap = float32(18)
	x := cx + gap
	if x+w > dispW-8 {
		x = cx - gap - w
	}
	if x < 8 {
		x = 8
	}
	y := cy + gap
	if y+h > dispH-8 {
		y = cy - gap - h
	}
	if y < 8 {
		y = 8
	}
	return x, y
}

// drawMagnifier 在未框选时绘制像素放大镜与拾色信息（坐标、HEX、RGB）。
func (ed *shotEditor) drawMagnifier(p *mgo.Painter) {
	if ed.hasSel || ed.dragging != 0 || ed.hoverX < 0 || ed.hoverY < 0 || ed.imgW <= 0 || ed.imgH <= 0 {
		return
	}
	cx := int(clamp64(math.Floor(ed.hoverX), 0, float64(ed.imgW-1)))
	cy := int(clamp64(math.Floor(ed.hoverY), 0, float64(ed.imgH-1)))
	cr, cg, cb := shotPixel(ed.img, cx, cy)
	const n = 9
	const cell = float32(12)
	const infoH = float32(58)
	const pad = float32(4)
	magW := cell * n
	magH := magW + infoH
	sx, sy := float32(ed.hoverX/ed.scaleX), float32(ed.hoverY/ed.scaleY)
	mx, my := shotMagnifierPos(sx, sy, magW+2*pad, magH+2*pad, float32(ed.dispW), float32(ed.dispH))
	bg := mgo.Rect{X: mx, Y: my, W: magW + 2*pad, H: magH + 2*pad}
	p.Fill(bg, s.RGBA(18, 18, 18, 0.92), 6)
	p.Border(bg, s.RGBA(255, 255, 255, 0.28), 1, 6)
	ox, oy := mx+pad, my+pad
	half := n / 2
	for py := 0; py < n; py++ {
		for px := 0; px < n; px++ {
			r, g, b := shotPixel(ed.img, cx-half+px, cy-half+py)
			p.Fill(mgo.Rect{
				X: ox + float32(px)*cell,
				Y: oy + float32(py)*cell,
				W: cell + 0.5,
				H: cell + 0.5,
			}, s.RGB(r, g, b), 0)
		}
	}
	p.Border(mgo.Rect{X: ox, Y: oy, W: magW, H: magW}, s.RGBA(255, 255, 255, 0.35), 1, 0)
	centerRect := mgo.Rect{X: ox + float32(half)*cell, Y: oy + float32(half)*cell, W: cell, H: cell}
	p.Border(centerRect, s.RGB(255, 255, 255), 2, 0)
	iy := oy + magW
	p.Fill(mgo.Rect{X: ox, Y: iy, W: magW, H: infoH - pad}, s.RGBA(18, 18, 18, 0.94), 0)
	p.Fill(mgo.Rect{X: ox + 6, Y: iy + 7, W: 16, H: 16}, s.RGB(cr, cg, cb), 3)
	p.Border(mgo.Rect{X: ox + 6, Y: iy + 7, W: 16, H: 16}, s.RGBA(255, 255, 255, 0.7), 1, 3)
	hex := fmt.Sprintf("#%02X%02X%02X", cr, cg, cb)
	l := p.ShapeText(hex, s.FontSize(13), 0)
	p.Text(l, ox+28, iy+6, s.RGB(255, 255, 255))
	l = p.ShapeText(fmt.Sprintf("X:%d Y:%d", cx, cy), s.FontSize(11), 0)
	p.Text(l, ox+6, iy+26, s.RGB(210, 210, 210))
	l = p.ShapeText(fmt.Sprintf("RGB %d,%d,%d", cr, cg, cb), s.FontSize(11), 0)
	p.Text(l, ox+6, iy+42, s.RGB(210, 210, 210))
}

// copyHoverColor 把放大镜当前指向像素的颜色（#RRGGBB）复制到剪贴板。
func (ed *shotEditor) copyHoverColor() {
	if ed.hasSel || ed.dragging != 0 || ed.hoverX < 0 || ed.hoverY < 0 || ed.imgW <= 0 || ed.imgH <= 0 {
		return
	}
	cx := int(clamp64(math.Floor(ed.hoverX), 0, float64(ed.imgW-1)))
	cy := int(clamp64(math.Floor(ed.hoverY), 0, float64(ed.imgH-1)))
	cr, cg, cb := shotPixel(ed.img, cx, cy)
	hex := fmt.Sprintf("#%02X%02X%02X", cr, cg, cb)
	if err := platform.WriteClipboardText(hex); err == nil {
		ed.status.Set(ed.app.t("shot.color_copied", hex))
	}
}

// drawMosaicCanvas 在覆盖层上按源图像像素实时绘制马赛克（与导出使用同一块大小）。
func (ed *shotEditor) drawMosaicCanvas(p *mgo.Painter, r mgo.Rect, an shotx.Annotation, pos func(x, y float64) (float32, float32)) {
	x1, y1 := minf64(an.X1, an.X2), minf64(an.Y1, an.Y2)
	x2, y2 := maxf64(an.X1, an.X2), maxf64(an.Y1, an.Y2)
	x1 = clamp64(x1, 0, float64(ed.imgW))
	x2 = clamp64(x2, 0, float64(ed.imgW))
	y1 = clamp64(y1, 0, float64(ed.imgH))
	y2 = clamp64(y2, 0, float64(ed.imgH))
	if x2 <= x1 || y2 <= y1 {
		return
	}
	block := shotx.MosaicBlock(an.Width)
	// 大选区时适当合并块，避免单帧绘制次数过多导致掉帧。
	for {
		cols := int(math.Ceil((x2 - x1) / float64(block)))
		rows := int(math.Ceil((y2 - y1) / float64(block)))
		if cols*rows <= 4000 {
			break
		}
		block *= 2
	}
	for by := y1; by < y2; by += float64(block) {
		ey := math.Min(by+float64(block), y2)
		for bx := x1; bx < x2; bx += float64(block) {
			ex := math.Min(bx+float64(block), x2)
			var sr, sg, sb, n int
			ystep := int(math.Ceil(ey - by))
			if ystep > 4 {
				ystep = int(math.Ceil((ey - by) / 4))
			}
			xstep := int(math.Ceil(ex - bx))
			if xstep > 4 {
				xstep = int(math.Ceil((ex - bx) / 4))
			}
			if xstep < 1 {
				xstep = 1
			}
			if ystep < 1 {
				ystep = 1
			}
			for y := int(by); y < int(ey); y += ystep {
				for x := int(bx); x < int(ex); x += xstep {
					cr, cg, cb, _ := ed.img.At(x, y).RGBA()
					sr += int(cr >> 8)
					sg += int(cg >> 8)
					sb += int(cb >> 8)
					n++
				}
			}
			if n == 0 {
				continue
			}
			col := s.RGB(uint8(sr/n), uint8(sg/n), uint8(sb/n))
			ax, ay := pos(bx, by)
			bx2, by2 := pos(ex, ey)
			p.Fill(mgo.Rect{X: ax, Y: ay, W: bx2 - ax + 0.5, H: by2 - ay + 0.5}, col, 0)
		}
	}
	_ = r
}

func (ed *shotEditor) undo() {
	ed.commitPendingText()
	if len(ed.anns) == 0 {
		return
	}
	ed.redo = append(ed.redo, ed.anns[len(ed.anns)-1])
	ed.anns = ed.anns[:len(ed.anns)-1]
	ed.refreshBar()
	ed.redraw()
}

func (ed *shotEditor) redoLast() {
	// 重做只恢复已撤销的标注，不提交当前文字草稿：避免草稿落字清空重做栈，
	// 也让用户在输入过程中可以先恢复上一个标注再继续输入 / 按 Enter 落字。
	if len(ed.redo) == 0 {
		return
	}
	ed.anns = append(ed.anns, ed.redo[len(ed.redo)-1])
	ed.redo = ed.redo[:len(ed.redo)-1]
	ed.refreshBar()
	ed.redraw()
}

func (ed *shotEditor) composeImage() (*image.RGBA, bool) {
	if !ed.hasSel {
		ed.status.Set(ed.app.t("shot.overlay_hint"))
		return nil, false
	}
	x1, y1, x2, y2 := ed.selRect()
	crop := shotx.Rect(
		image.Pt(int(math.Round(x1)), int(math.Round(y1))),
		image.Pt(int(math.Round(x2)), int(math.Round(y2))),
	)
	// 字体加载在 UI 层（shot_font_desktop.go）；shotx 只接收注入的 face provider。
	return shotx.ComposeWithFace(ed.img, crop, ed.anns, shotFontFace), true
}

func (ed *shotEditor) composePNG() ([]byte, bool) {
	out, ok := ed.composeImage()
	if !ok {
		return nil, false
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		ed.status.Set(ed.app.t("shot.capture_failed", err))
		return nil, false
	}
	return buf.Bytes(), true
}

func (ed *shotEditor) confirm(save bool) {
	ed.commitPendingText()
	data, ok := ed.composePNG()
	if !ok {
		return
	}
	if save {
		name := "screenshot-" + time.Now().Format("20060102-150405") + ".png"
		defaultPath := name
		if dir, ok := platform.StoreGet("shot.saveDir"); ok && dir != "" {
			defaultPath = filepath.Join(dir, name)
		}
		saved, err := platform.SaveFileFor(ed.app.t("common.save_result"), defaultPath, data, ed.win)
		if err != nil {
			ed.status.Set(ed.app.t("shot.capture_failed", err))
			return
		}
		if saved == "" {
			return // 用户取消保存，保持覆盖层
		}
		if dir := filepath.Dir(saved); dir != "" && dir != "." {
			_ = platform.StoreSet("shot.saveDir", dir)
		}
		ed.app.setShotMsg("shot.saved")
	} else {
		if err := platform.WriteClipboardImage(data); err != nil {
			ed.status.Set(ed.app.t("shot.capture_failed", err))
			return
		}
		ed.app.setShotMsg("shot.copied")
	}
	ed.close()
}

// attach 把合成后的截图贴到 TOL 主窗口的图片工具中预览。
func (ed *shotEditor) attach() {
	ed.commitPendingText()
	data, ok := ed.composePNG()
	if !ok {
		return
	}
	// 贴到窗口时由下方显式显示并聚焦主窗口。
	ed.restoreMain = false
	ed.close()
	ed.app.setImageBytes(data, "screenshot.png")
	ed.app.navigate("image")
	if ed.app.mainWin != nil {
		if ed.app.mainWin.IsMinimized() {
			ed.app.mainWin.Restore()
		}
		ed.app.mainWin.Show()
		ed.app.mainWin.Focus()
	}
	ed.app.setShotMsg("shot.pinned")
}

// pinDesktop 把截图钉在桌面最上层（微信式钉图）：关闭覆盖层后打开一个可拖动的小窗。
func (ed *shotEditor) pinDesktop() {
	ed.commitPendingText()
	out, ok := ed.composeImage()
	if !ok {
		return
	}
	x1, y1, _, _ := ed.selRect()
	scale := ed.scaleX
	if scale <= 0 {
		scale = 1
	}
	scaleY := ed.scaleY
	if scaleY <= 0 {
		scaleY = 1
	}
	posX := ed.dispX + int(math.Round(x1/scale))
	posY := ed.dispY + int(math.Round(y1/scaleY))
	ed.close()
	ed.app.openShotPin(out, scale, posX, posY)
	ed.app.setShotMsg("shot.pinned_desktop")
}

func clamp64(v, lo, hi float64) float64 {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampf(v, lo, hi float32) float32 {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minf(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func absf(a float32) float32 {
	if a < 0 {
		return -a
	}
	return a
}

func minf64(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxf64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// resizeEqual Shift 等比缩放：固定对角点不动，按拖动点相对固定角的
// 主导轴比例重新计算矩形，保持原始宽高比。
func (ed *shotEditor) resizeEqual(x, y float64) {
	x1, y1, x2, y2 := ed.resizeStart[0], ed.resizeStart[1], ed.resizeStart[2], ed.resizeStart[3]
	w, h := x2-x1, y2-y1
	if w <= 0 || h <= 0 {
		ed.applyResize(x, y)
		return
	}
	// 固定对角：mode 含 w 则动的是左边（固定右），含 n 则动上边（固定下）。
	fx := x2 // 固定 x
	if strings.Contains(ed.resizeMode, "w") {
		fx = x1
	}
	fy := y2 // 固定 y
	if strings.Contains(ed.resizeMode, "n") {
		fy = y1
	}
	// 方向：拖动边相对固定角的符号。
	dx := x - fx
	dy := y - fy
	sx, sy := 1.0, 1.0
	if dx < 0 {
		sx = -1
	}
	if dy < 0 {
		sy = -1
	}
	scale := 1.0
	ad := math.Abs(dx) * h
	ad2 := math.Abs(dy) * w
	if ad >= ad2 {
		scale = math.Abs(dx) / math.Max(1, w)
	} else {
		scale = math.Abs(dy) / math.Max(1, h)
	}
	nw := math.Max(8, w*scale)
	nh := math.Max(8, h*scale)
	var nx1, ny1, nx2, ny2 float64
	if sx > 0 {
		nx1, nx2 = fx, fx+nw
	} else {
		nx1, nx2 = fx-nw, fx
	}
	if sy > 0 {
		ny1, ny2 = fy, fy+nh
	} else {
		ny1, ny2 = fy-nh, fy
	}
	ed.sel = [4]float64{nx1, ny1, nx2, ny2}
}

// shotToolIcons 是标注工具的 SVG 图标（stroke 风格，currentColor 跟随按钮文字色），
// 替代 Unicode 字符——清晰醒目且与微信工具栏视觉对齐。
var shotToolIcons = map[string]string{
	"ellipse": `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><ellipse cx="12" cy="12" rx="8.5" ry="7.5"/></svg>`,
	"rect":    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><rect x="4" y="5.5" width="16" height="13" rx="1.5"/></svg>`,
	"arrow":   `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 19 L19 5 M19 5 h-8 M19 5 v8"/></svg>`,
	"pen":     `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 20 l1-4 L16 5 l3 3 L8 19 z"/><path d="M14.5 6.5 l3 3"/></svg>`,
	"mosaic":  `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="4" y="4" width="7" height="7"/><rect x="13" y="4" width="7" height="7"/><rect x="4" y="13" width="7" height="7"/><rect x="13" y="13" width="7" height="7"/></svg>`,
	"text":    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M5 6 V5 h14 v1 M12 5 v14 M9 19 h6"/></svg>`,
	"number":  `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="8.5"/><path d="M10 9.5 a2 2 0 1 1 2 2 v3 M10 17 h4" stroke-linecap="round"/></svg>`,
	"select":  `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3 v18 M3 12 h18 M12 3 l-3 3 M12 3 l3 3 M12 21 l-3 -3 M12 21 l3 -3 M3 12 l3 -3 M3 12 l3 3 M21 12 l-3 -3 M21 12 l-3 3"/></svg>`,
	// 线宽档位：三段递增粗细的线条（视觉直观，替代误导性的数字 1/3/6）。
	"width1": `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M4 12 h16"/></svg>`,
	"width3": `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="4.5" stroke-linecap="round"><path d="M4 12 h16"/></svg>`,
	"width6": `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="8" stroke-linecap="round"><path d="M4 12 h16"/></svg>`,
	// 撤销 / 重做：弯箭头。
	"undo": `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 5 L3 10 l5 5"/><path d="M3 10 h11 a5 5 0 0 1 0 10 h-4"/></svg>`,
	"redo": `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M16 5 l5 5 -5 5"/><path d="M21 10 h-11 a5 5 0 0 0 0 10 h4"/></svg>`,
	// 完成动作。
	"copy":   `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><rect x="8" y="8" width="12" height="12" rx="1.5"/><path d="M16 8 V5 a1.5 1.5 0 0 0 -1.5 -1.5 H5 A1.5 1.5 0 0 0 3.5 5 v9.5 A1.5 1.5 0 0 0 5 16 h3"/></svg>`,
	"save":   `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 3 h11 l5 5 v13 h-16 z"/><path d="M8 3 v5 h8 v-5 M8 21 v-8 h8 v8"/></svg>`,
	"attach": `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3 v13 M12 16 l-4 -4 M12 16 l4 -4"/><path d="M4 21 h16"/></svg>`,
	"pin":    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 3 h6 l1 8 3 3 H5 l3 -3 z"/><path d="M12 14 v7"/></svg>`,
	"cancel": `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6 L18 18 M18 6 L6 18"/></svg>`,
}

// shotWidthLabel 返回线宽档位的文案 key（细 / 中 / 粗）。
func shotWidthLabel(w float64) string {
	switch w {
	case 1:
		return "shot.width.thin"
	case 6:
		return "shot.width.thick"
	}
	return "shot.width.medium"
}
