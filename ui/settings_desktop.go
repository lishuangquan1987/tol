//go:build !js

package ui

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"strings"
	"time"

	mygo "github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

// 全局快捷键注册 / 注销入口：默认直连 mygo；单测替换为桩，避免真实占用系统热键。
var (
	registerGlobalHotkey = func(acc string, opts mygo.GlobalShortcutOptions, fn func()) error {
		return mygo.GlobalShortcut.RegisterWith(acc, opts, fn)
	}
	unregisterGlobalHotkey = func(acc string) { mygo.GlobalShortcut.Unregister(acc) }
	// setAutostart 可在单测中替换，避免修改真实系统登录项。
	setAutostart = platform.SetAutostart
	// autostartRegistered 读取当前 Run 键登记（单测可替换，避免依赖真实系统注册表）。
	autostartRegistered = platform.AutostartRegistered
)

// initDesktop 注册桌面端专属能力：托盘、主窗口关闭/最小化到托盘、全局快捷键。
func (a *App) initDesktop(win *mygo.Window) {
	a.loadHotkeySettings()
	a.syncAutostartOnStartup()
	// 运行期间登录项被外部删除时，回到窗口即补写（见 ensureAutostartRegistered）。
	win.OnFocus(func() { a.ensureAutostartRegistered() })

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		// macOS 点击 Dock 图标（无可见窗口）或重新激活应用时恢复主窗口。
		if !hasVisibleWindows {
			a.showMainWindow()
		}
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		if shouldHideToTray(a.tray != nil, a.trayClose.Peek(), a.quitting) {
			e.PreventDefault()
			win.Hide()
		}
	})
	win.OnMinimize(func() {
		if a.tray != nil && a.trayMin.Peek() {
			win.Hide()
		}
	})

	a.createTray()
	a.applyHotkeys()
}

// shouldHideToTray 判断窗口关闭时是否应隐藏到托盘而不是退出。
func shouldHideToTray(trayReady, enabled, quitting bool) bool {
	return trayReady && enabled && !quitting
}

// showMainWindow 显示、还原并聚焦主窗口（托盘点击 / 唤醒快捷键 / 贴到窗口共用）。
func (a *App) showMainWindow() {
	w := a.mainWin
	if w == nil {
		return
	}
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	w.Focus()
}

// loadHotkeySettings 读取已保存的快捷键；未保存时使用默认值，保存为空串表示未绑定。
func (a *App) loadHotkeySettings() {
	a.loadHotkey("hotkey.shot", defaultShotHotkey, a.shotKeySig, &a.shotHotkeyAcc)
	a.loadHotkey("hotkey.wake", defaultWakeHotkey, a.wakeKeySig, &a.wakeHotkeyAcc)
}

func (a *App) loadHotkey(key, fallback string, sig *mgo.Signal[mgo.KeyShortcut], cur *string) {
	acc := fallback
	if v, ok := platform.StoreGet(key); ok {
		acc = v
	}
	var k mgo.KeyShortcut
	if acc != "" {
		parsed, err := mgo.ParseKeyShortcut(acc)
		if err != nil {
			// 存储值损坏时回退默认值，避免用户失去快捷键且无法在界面上理解原因。
			acc = fallback
			parsed, _ = mgo.ParseKeyShortcut(acc)
		}
		k = parsed
	}
	sig.Set(k)
	*cur = k.Accelerator()
}

// unregisterAppliedHotkeys 注销当前已注册成功的快捷键。
func (a *App) unregisterAppliedHotkeys() {
	if a.appliedShotAcc != "" {
		unregisterGlobalHotkey(a.appliedShotAcc)
		a.appliedShotAcc = ""
	}
	if a.appliedWakeAcc != "" {
		unregisterGlobalHotkey(a.appliedWakeAcc)
		a.appliedWakeAcc = ""
	}
}

// applyHotkeys 按当前信号重新注册截图与唤醒快捷键，并更新错误提示。
func (a *App) applyHotkeys() {
	if a.recordingKeys {
		return
	}
	a.unregisterAppliedHotkeys()
	a.shotKeyErr.Set("")
	a.wakeKeyErr.Set("")
	a.shotKeyFail, a.wakeKeyFail = "", ""

	if k := a.shotKeySig.Peek(); !k.IsZero() {
		acc := k.Accelerator()
		err := registerGlobalHotkey(acc, mygo.GlobalShortcutOptions{
			ID:          "tol-screenshot",
			Description: "TOL screenshot",
		}, a.startShot)
		if err != nil {
			a.shotKeyFail = err.Error()
			a.shotKeyErr.Set(a.t("shot.hotkey_failed", err))
		} else {
			a.appliedShotAcc = acc
		}
	}
	if k := a.wakeKeySig.Peek(); !k.IsZero() {
		acc := k.Accelerator()
		err := registerGlobalHotkey(acc, mygo.GlobalShortcutOptions{
			ID:          "tol-wake",
			Description: "Show TOL window",
		}, a.wakeFromHotkey)
		if err != nil {
			a.wakeKeyFail = err.Error()
			a.wakeKeyErr.Set(a.t("shot.hotkey_failed", err))
		} else {
			a.appliedWakeAcc = acc
		}
	}
}

// readClipboardText 读取系统剪贴板文本；单测替换为桩，不依赖真实剪贴板。
var readClipboardText = func() string { return mygo.Clipboard.ReadText() }

// wakePasteSelfCopyGuard 是「TOL 自己刚复制的内容不自动填入」的时间窗。
const wakePasteSelfCopyGuard = 2 * time.Minute

// wakeFromHotkey 是全局唤醒快捷键的入口：显示主窗口；若开启了「唤醒时识别剪贴板」且当前在
// 首页、输入框为空，就把系统剪贴板文本填进去并立即识别——按一次热键就能看到结果，不用再
// Ctrl+V（对标 Raycast / DevToys 的「打开即处理」）。剪贴板里是 TOL 自己刚复制的内容（如
// 密码箱密码）时不自动填入，避免把密码明文摊在首页；超过首页自动识别上限的也不填。
func (a *App) wakeFromHotkey() {
	a.showMainWindow()
	if !a.wakePaste.Peek() || a.selected.Peek() != pageHome || strings.TrimSpace(a.homeIn.Peek()) != "" {
		return
	}
	if time.Since(a.lastCopyAt) < wakePasteSelfCopyGuard {
		return
	}
	text := readClipboardText()
	if strings.TrimSpace(text) == "" || len(text) > homeAutoMaxBytes {
		return
	}
	a.homeIn.Set(text)
	a.scheduleHomeAnalysis()
}

// refreshDesktopUI 在切换语言后刷新动态生成的桌面端文案（错误提示 / 托盘）。
func (a *App) refreshDesktopUI() {
	if a.shotKeyFail != "" {
		a.shotKeyErr.Set(a.t("shot.hotkey_failed", a.shotKeyFail))
	} else {
		a.shotKeyErr.Set("")
	}
	if a.wakeKeyFail != "" {
		a.wakeKeyErr.Set(a.t("shot.hotkey_failed", a.wakeKeyFail))
	} else {
		a.wakeKeyErr.Set("")
	}
	if a.trayErrRaw != nil {
		a.trayErr.Set(a.errText(a.trayErrRaw))
	}
	if a.autostartErrRaw != nil {
		a.autostartErr.Set(a.errText(a.autostartErrRaw))
	}
	// Linux 的托盘菜单是常驻 SetMenu 的（见 wireTrayMenu），切换语言后需要重建。
	if a.tray != nil {
		refreshTrayMenu(a.tray, runtime.GOOS, a.buildTrayMenu)
	}
}

// setAutostartError 保存原始错误并按当前界面语言渲染；nil 清除。
func (a *App) setAutostartError(err error) {
	a.autostartErrRaw = err
	if err == nil {
		a.autostartErr.Set("")
		return
	}
	a.autostartErr.Set(a.errText(err))
}

// autostartLooksTemporary 报告登记的命令行是否指向临时构建目录（go run 的 go-build
// 临时可执行文件、系统 Temp）；这类路径在重启后不存在，开机启动必然无效。
func autostartLooksTemporary(cmd string) bool {
	lower := strings.ToLower(cmd)
	return strings.Contains(lower, `\temp\`) || strings.Contains(lower, `\go-build`) ||
		strings.Contains(lower, "/tmp/") || strings.Contains(lower, "/go-build")
}

// syncAutostartOnStartup 在启动时按已保存偏好幂等写入登录项，修复程序移动后的路径。
func (a *App) syncAutostartOnStartup() {
	if !a.autostart.Peek() {
		a.setAutostartError(nil)
		return
	}
	if err := a.applyAutostart(true); err != nil {
		a.autostart.Set(false)
		_ = platform.StoreSet("autostart.enabled", "false")
	}
}

// ensureAutostartRegistered 在开关为开、但系统登录项已不存在时自动补写：安全软件 /
// 清理工具可能删掉 HKCU Run 值，而内存里的开关仍是开的。回到窗口、进入设置页时调用；
// 已有登记或开关关闭时不写注册表。
func (a *App) ensureAutostartRegistered() {
	if a.autostart == nil || !a.autostart.Peek() {
		return
	}
	if _, ok := autostartRegistered(); ok {
		return
	}
	_ = a.applyAutostart(true)
}

// applyAutostart 写入 / 删除系统登录项并持久化；失败时把开关恢复到之前状态并显示错误。
func (a *App) applyAutostart(enabled bool) error {
	if err := setAutostart(enabled); err != nil {
		a.setAutostartError(i18n.E("settings.autostart_failed", err))
		a.autostart.Set(!enabled)
		return err
	}
	if err := platform.StoreSet("autostart.enabled", boolText(enabled)); err != nil {
		_ = setAutostart(!enabled)
		a.setAutostartError(i18n.E("settings.autostart_failed", err))
		a.autostart.Set(!enabled)
		return err
	}
	a.setAutostartError(nil)
	a.autostart.Set(enabled)
	return nil
}

// onHotkeyRecording 在快捷键录制期间暂停全局快捷键，避免系统先截获按键。
func (a *App) onHotkeyRecording(recording bool) {
	a.recordingKeys = recording
	if !recording {
		a.recordingSlotSignal().Set("")
	}
	if recording {
		a.unregisterAppliedHotkeys()
		return
	}
	a.syncHotkeyStore()
	a.applyHotkeys()
}

// onHotkeyRecordingSlot 记住正在录制的是哪一行：录制期间该行实际旧快捷键已注销，
// 状态文案必须说「录制中」，不能继续声称已生效。
func (a *App) onHotkeyRecordingSlot(slot string, recording bool) {
	if recording {
		// Dynamic 只跟踪自己读到的 signal；录制态必须通过 signal 变化才能刷新
		// 状态行文案（普通字段变化不会触发重算）。先置 recordingKeys，通知重算时
		// 状态行才能同时看到新 slot 与录制开关。
		a.recordingKeys = true
		a.recordingSlotSignal().Set(slot)
	}
	a.onHotkeyRecording(recording)
}

// recordingSlotSignal 暴露录制中的快捷键行；手工构造的测试 App 可能没初始化该字段。
func (a *App) recordingSlotSignal() *mgo.Signal[string] {
	if a.recordingSlot == nil {
		a.recordingSlot = mgo.NewSignal("")
	}
	return a.recordingSlot
}

// syncHotkeyStore 把信号中的当前快捷键写入偏好并同步“已选择”值。
func (a *App) syncHotkeyStore() {
	a.syncHotkeySlot(a.shotKeySig.Peek(), &a.shotHotkeyAcc, "hotkey.shot")
	a.syncHotkeySlot(a.wakeKeySig.Peek(), &a.wakeHotkeyAcc, "hotkey.wake")
}

func (a *App) syncHotkeySlot(k mgo.KeyShortcut, cur *string, storeKey string) {
	acc := k.Accelerator()
	if acc == *cur {
		return
	}
	*cur = acc
	_ = platform.StoreSet(storeKey, acc)
}

// onHotkeySignal 在录制器信号变化（新录制或清除按钮）时保存并应用。
func (a *App) onHotkeySignal(slot string, k mgo.KeyShortcut) {
	a.settingsResetDone.Set(false)
	if slot == "shot" {
		a.syncHotkeySlot(k, &a.shotHotkeyAcc, "hotkey.shot")
	} else {
		a.syncHotkeySlot(k, &a.wakeHotkeyAcc, "hotkey.wake")
	}
	if !a.recordingKeys {
		a.applyHotkeys()
	}
}

// resetHotkeys 恢复默认快捷键并立即生效。
func (a *App) resetHotkeys() {
	a.settingsResetDone.Set(false)
	shot, _ := mgo.ParseKeyShortcut(defaultShotHotkey)
	wake, _ := mgo.ParseKeyShortcut(defaultWakeHotkey)
	a.recordingKeys = false
	a.recordingSlotSignal().Set("")
	a.unregisterAppliedHotkeys()
	a.shotKeyFail, a.wakeKeyFail = "", ""
	a.shotHotkeyAcc, a.wakeHotkeyAcc = shot.Accelerator(), wake.Accelerator()
	_ = platform.StoreSet("hotkey.shot", a.shotHotkeyAcc)
	_ = platform.StoreSet("hotkey.wake", a.wakeHotkeyAcc)
	a.shotKeySig.Set(shot)
	a.wakeKeySig.Set(wake)
	a.applyHotkeys()
}

// resetAllSettings 恢复快捷键与托盘 / 截图行为的默认值并重新应用快捷键；
// MD5 API key 与历史记录等用户数据不在本操作范围内。
func (a *App) resetAllSettings() {
	a.resetHotkeys()
	a.trayClose.Set(true)
	a.trayMin.Set(true)
	a.shotHideMain.Set(true)
	_ = platform.StoreSet("tray.close", "true")
	_ = platform.StoreSet("tray.min", "true")
	_ = platform.StoreSet("shot.hideMain", "true")
	a.wakePaste.Set(true)
	_ = platform.StoreSet("wake.paste", "true")
	if a.autostart.Peek() {
		_ = a.applyAutostart(false)
	} else {
		a.setAutostartError(nil)
	}
	// 只有默认快捷键都真正注册成功且开机启动禁用成功才提示“已恢复默认…”，
	// 否则让失败错误单独显示，避免同一页面同时出现绿色成功与红色失败。
	if a.shotKeyErr.Peek() == "" && a.wakeKeyErr.Peek() == "" && a.autostartErr.Peek() == "" {
		a.settingsResetDone.Set(true)
	}
}

// hotkeyStatusText 给出录制器下方的状态：未绑定 / 已生效 / 注册失败（错误详情另见 Alert）。
func hotkeyStatusText(k mgo.KeyShortcut, failed bool, tr func(string, ...any) string) string {
	switch {
	case k.IsZero():
		return tr("settings.hotkey_status_unbound")
	case failed:
		return tr("settings.hotkey_status_failed")
	default:
		return tr("settings.hotkey_status_active")
	}
}

// createTray 创建系统托盘图标：左键显示主窗口，右键弹出菜单（显示 / 截图 / 退出）。
func (a *App) createTray() {
	tr, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "tol-tray",
		Icon:    trayIconPNG(),
		ToolTip: "TOL",
	})
	if err != nil {
		a.tray = nil
		a.trayErrRaw = i18n.E("settings.tray_failed", err)
		a.trayErr.Set(a.errText(a.trayErrRaw))
		return
	}
	a.tray = tr
	a.trayErrRaw = nil
	a.trayErr.Set("")
	tr.OnClick(func() { a.showMainWindow() })
	wireTrayMenu(tr, runtime.GOOS, a.buildTrayMenu)
}

// trayMenuTarget 是 createTray 用到的最小托盘接口（*mygo.Tray 实现），
// 方便单测验证 Linux 持久菜单 / 其他平台一次性弹出菜单的接线。
type trayMenuTarget interface {
	OnRightClick(func()) func()
	SetMenu(*mygo.Menu)
	PopUpMenu()
}

// trayMenuPersistent 报告该平台是否必须常驻 SetMenu：Linux 的 StatusNotifierItem
// 面板直接从托盘属性读取菜单，MyGo 的 Linux PopUpMenu 是 no-op；右键只会让
// 面板打开已挂载的菜单。Windows / macOS 仍是一次性 PopUpMenu。
func trayMenuPersistent(goos string) bool { return goos == "linux" }

// wireTrayMenu 按平台挂载托盘菜单：Linux 立即挂上持久菜单（语言切换时由
// refreshTrayMenu 重建）；Windows / macOS 在右键回调里临时 SetMenu → PopUpMenu
// → defer 清空，同时保留左键 OnClick 显示主窗口。
func wireTrayMenu(tr trayMenuTarget, goos string, build func() *mygo.Menu) {
	if tr == nil || build == nil {
		return
	}
	if trayMenuPersistent(goos) {
		tr.SetMenu(build())
		return
	}
	tr.OnRightClick(func() {
		tr.SetMenu(build())
		defer tr.SetMenu(nil)
		tr.PopUpMenu()
	})
}

// refreshTrayMenu 在语言切换后重建 Linux 的持久托盘菜单（其他平台的菜单在
// 右键时按当前语言即时构建，无需刷新）。
func refreshTrayMenu(tr trayMenuTarget, goos string, build func() *mygo.Menu) {
	if tr == nil || build == nil || !trayMenuPersistent(goos) {
		return
	}
	tr.SetMenu(build())
}

// buildTrayMenu 按当前界面语言构建托盘右键菜单。
func (a *App) buildTrayMenu() *mygo.Menu {
	lang := a.lang.Peek()
	tr := func(key string) string { return i18n.T(lang, key) }
	return mygo.NewMenu([]*mygo.MenuItem{
		{ID: "show", Label: tr("settings.tray_show"), Click: func(*mygo.MenuItem, *mygo.Window) { a.showMainWindow() }},
		{ID: "shot", Label: tr("shot.start"), Click: func(*mygo.MenuItem, *mygo.Window) { a.startShot() }},
		mygo.Separator(),
		{ID: "quit", Label: tr("settings.tray_quit"), Role: mygo.RoleQuit},
	})
}

// trayIconPNG 生成 32×32 托盘图标：蓝色圆角方块 + 白色 T。
func trayIconPNG() []byte {
	const n = 32
	const r = 7
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	blue := color.RGBA{22, 119, 255, 255}
	white := color.RGBA{255, 255, 255, 255}
	inside := func(x, y int) bool {
		if x < 0 || y < 0 || x >= n || y >= n {
			return false
		}
		cx, cy := float64(x)+0.5, float64(y)+0.5
		rf := float64(r)
		switch {
		case cx < rf && cy < rf:
			dx, dy := rf-cx, rf-cy
			return dx*dx+dy*dy <= rf*rf
		case cx > float64(n-r) && cy < rf:
			dx, dy := cx-float64(n-r), rf-cy
			return dx*dx+dy*dy <= rf*rf
		case cx < rf && cy > float64(n-r):
			dx, dy := rf-cx, cy-float64(n-r)
			return dx*dx+dy*dy <= rf*rf
		case cx > float64(n-r) && cy > float64(n-r):
			dx, dy := cx-float64(n-r), cy-float64(n-r)
			return dx*dx+dy*dy <= rf*rf
		}
		return true
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if inside(x, y) {
				img.SetRGBA(x, y, blue)
			}
		}
	}
	fill := func(x0, y0, x1, y1 int) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				img.SetRGBA(x, y, white)
			}
		}
	}
	fill(7, 8, 25, 12)  // T 的横
	fill(14, 8, 18, 25) // T 的竖
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// settingsBody 渲染桌面端设置页内容。
func (a *App) settingsBody(t *mgo.Theme, tr func(string, ...any) string) {
	// 监听录制器信号变化：清除按钮直接改信号、不触发 OnRecording，需要在这里同步保存并应用。
	// 用 Watch 而不是 DynamicOn：apply 允许写错误信号，避免在渲染副作用里写信号。
	mgo.Watch(func() mgo.KeyShortcut { return a.shotKeySig.Get() }, func(k, _ mgo.KeyShortcut) {
		a.onHotkeySignal("shot", k)
	})
	mgo.Watch(func() mgo.KeyShortcut { return a.wakeKeySig.Get() }, func(k, _ mgo.KeyShortcut) {
		a.onHotkeySignal("wake", k)
	})

	ant.Card(tr("settings.hotkeys_card"), func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
			hintParagraph(tr("settings.hotkeys_desc"), ant.TextSecondary())

			// 快捷键行：桌面端标签在左、录制器占满右侧剩余宽度（除“清除”小按钮外撑满整行）；
			// 移动端上下堆叠，录制器占满整行。
			recorderRow := func(slot, labelKey string, sig *mgo.Signal[mgo.KeyShortcut], other *mgo.Signal[mgo.KeyShortcut], errSig *mgo.Signal[string]) {
				status := func() {
					mgo.Dynamic(func() {
						k := sig.Get()
						failed := errSig.Get() != ""
						// 必须在条件外读取：条件里的 Get 会被 && 短路，导致
						// 初态未建立对录制信号依赖，开始录制后 Dynamic 不重算。
						slotNow := a.recordingSlotSignal().Get()
						text := hotkeyStatusText(k, failed, tr)
						if a.recordingKeys && slotNow == slot {
							text = tr("settings.hotkey_status_recording")
						}
						hintParagraph(text, ant.TextSecondary())
					})
				}
				recorder := func() {
					mgo.ShortcutRecorder(sig).
						Label(tr(labelKey)).
						Validate(func(k mgo.KeyShortcut) error {
							if !k.IsZero() && k == other.Peek() {
								return errors.New(tr("settings.hotkey_duplicate"))
							}
							return nil
						}).
						OnRecording(func(recording bool) { a.onHotkeyRecordingSlot(slot, recording) }).
						Style(s.Width(s.Fill))
				}
				if a.isMobile() {
					mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
						ant.Paragraph(tr(labelKey), ant.TextStrong())
						recorder()
						a.errorAlert(errSig)
						status()
					})
					return
				}
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(4)), s.Align(s.Start)).Children(func() {
					mgo.Column().Style(s.Width(t.Space(46)), s.Padding(0, 0, t.Space(1), 0)).Children(func() {
						ant.Paragraph(tr(labelKey), ant.TextStrong())
					})
					mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
						recorder()
						a.errorAlert(errSig)
						status()
					})
				})
			}

			recorderRow("shot", "settings.shot_hotkey", a.shotKeySig, a.wakeKeySig, a.shotKeyErr)
			recorderRow("wake", "settings.wake_hotkey", a.wakeKeySig, a.shotKeySig, a.wakeKeyErr)

			hintParagraph(tr("settings.hotkeys_hint"), ant.TextSecondary())
			ant.Checkbox(a.wakePaste, tr("settings.wake_paste"), ant.OnChange(func() {
				_ = platform.StoreSet("wake.paste", boolText(a.wakePaste.Peek()))
				a.settingsResetDone.Set(false)
			}))
			hintParagraph(tr("settings.wake_paste_hint"), ant.TextSecondary())
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("settings.reset_hotkeys"), ant.OnClick(a.resetHotkeys))
			})
		})
	})

	ant.Card(tr("settings.tray_card"), func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
			if a.tray == nil {
				hintParagraph(tr("settings.tray_unavailable"), ant.TextSecondary())
			}
			trayReady := a.tray != nil
			ant.Checkbox(a.trayClose, tr("settings.tray_on_close"), ant.Disabled(!trayReady), ant.OnChange(func() {
				_ = platform.StoreSet("tray.close", boolText(a.trayClose.Peek()))
				a.settingsResetDone.Set(false)
			}))
			ant.Checkbox(a.trayMin, tr("settings.tray_on_min"), ant.Disabled(!trayReady), ant.OnChange(func() {
				_ = platform.StoreSet("tray.min", boolText(a.trayMin.Peek()))
				a.settingsResetDone.Set(false)
			}))
			ant.Checkbox(a.shotHideMain, tr("settings.shot_hide_main"), ant.OnChange(func() {
				_ = platform.StoreSet("shot.hideMain", boolText(a.shotHideMain.Peek()))
				a.settingsResetDone.Set(false)
			}))
			hintParagraph(tr("settings.shot_hide_main_hint"), ant.TextSecondary())
			hintParagraph(tr("settings.tray_hint"), ant.TextSecondary())
			a.errorAlert(a.trayErr)
		})
	})

	ant.Card(tr("settings.autostart_card"), func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			ant.Checkbox(a.autostart, tr("settings.autostart_enable"), ant.OnChange(func() {
				a.applyAutostart(a.autostart.Peek())
			}))
			hintParagraph(tr("settings.autostart_hint"), ant.TextSecondary())
			// 回显系统里实际登记的登录项，让「开关已开」和「系统会启动」可以互相印证；
			// 被系统「启动应用」禁用、登记丢失、程序位于临时目录三种情况都在这里说清楚。
			mgo.Dynamic(func() {
				if !a.autostart.Get() {
					return
				}
				if platform.AutostartBlocked() {
					liveAlert(tr("settings.autostart_blocked"), ant.AlertType(ant.StatusWarning))
				}
				cmd, ok := platform.AutostartRegistered()
				if !ok {
					liveAlert(tr("settings.autostart_missing"), ant.AlertType(ant.StatusWarning))
					return
				}
				hintParagraph(tr("settings.autostart_registered", cmd), ant.TextSecondary())
				if autostartLooksTemporary(cmd) {
					hintParagraph(tr("settings.autostart_temp_hint"), ant.TextSecondary())
				}
			})
			a.errorAlert(a.autostartErr)
		})
	})

	if platform.OCRSupported() {
		// 进入设置页时刷新一次 OCR 引擎 / 模型状态；异步探测结果通过 ocr rev 驱动卡片重建。
		a.ensureOCRStatus(false)
		a.ocrSettingsCard(t, tr)
	}

	ant.Card(tr("settings.update_card"), func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			hintParagraph(tr("settings.update_desc"), ant.TextSecondary())
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("settings.update_check"), ant.OnClick(func() { a.checkForUpdates() }))
			})
			hintParagraph(tr("settings.update_hint"), ant.TextSecondary())
		})
	})

	ant.Card(tr("settings.reset_card"), func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			hintParagraph(tr("settings.reset_desc"), ant.TextSecondary())
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("settings.reset_all"), ant.OnClick(a.resetAllSettings))
			})
			mgo.Dynamic(func() {
				if a.settingsResetDone.Get() {
					liveAlert(tr("settings.reset_done"), ant.AlertType(ant.StatusSuccess))
				}
			})
		})
	})

	// MD5 在线反查（md5decrypt.net）免费 key：本地偏好存储，仅桌面端。
	ant.Card(tr("settings.md5key_card"), func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			hintParagraph(tr("settings.md5key_desc"), ant.TextSecondary())
			a.inlineFieldRow(t, func() {
				ant.TextInput(a.md5decryptKey, ant.Placeholder(tr("settings.md5key_ph")), ant.AriaLabel(tr("settings.md5key_aria")), ant.OnChange(func() {
					_ = platform.StoreSet("md5decrypt.key", a.md5decryptKey.Peek())
				})).Style(s.Width(s.Fill))
			}, func() {
				ant.Button(tr("settings.md5_clear"), ant.ButtonText(), ant.OnClick(func() {
					a.md5decryptKey.Set("")
					_ = platform.StoreSet("md5decrypt.key", "")
				}))
			})
			mgo.Dynamic(func() {
				if a.md5decryptKey.Get() != "" {
					hintParagraph(tr("settings.md5_saved"), ant.TextSecondary())
				} else {
					hintParagraph(tr("settings.md5_empty"), ant.TextSecondary())
				}
			})
			hintParagraph(tr("settings.md5key_hint"), ant.TextSecondary())
		})
	})
}

func boolText(v bool) string {
	if v {
		return "true"
	}
	return "false"
}
