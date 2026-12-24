package ui

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

func (a *App) shotPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("shot.title"), ant.H3)
		ant.Paragraph(tr("shot.desc"))

		if !platform.IsDesktop() {
			liveAlert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("shot.web_only")))
			hintParagraph(tr("common.desktop_hint"), ant.TextSecondary())
			ant.Link(tr("shot.desktop_download"), "https://github.com/lishuangquan1987/tol/releases/latest")
			return
		}

		a.section(tr("shot.quick_start"), func() {
			mgo.Dynamic(func() {
				k := a.shotKeySig.Get()
				_ = a.shotKeyErr.Get()
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					if !k.IsZero() {
						ant.Tag(k.String())
					}
					ant.Paragraph(tr(a.shotHotkeyStatusKey()), ant.TextStrong())
				})
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("shot.start"), ant.Primary(), ant.OnClick(a.startShot))
				ant.Button(tr("shot.hotkey_settings"), ant.OnClick(func() { a.navigate(pageSettings) }))
			})
		})

		a.errorAlert(a.shotKeyErr)
		a.errorAlert(a.shotErr)

		// 使用步骤：把原先一整段长提示拆成三个可扫描的卡片行。
		a.section(tr("shot.steps_title"), func() {
			steps := []struct {
				title, desc string
			}{
				{"shot.step_select_title", "shot.step_select_desc"},
				{"shot.step_annotate_title", "shot.step_annotate_desc"},
				{"shot.step_finish_title", "shot.step_finish_desc"},
			}
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
				for i, st := range steps {
					i, st := i, st
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Start)).Children(func() {
						ant.Tag(strconv.Itoa(i + 1))
						mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
							ant.Paragraph(tr(st.title), ant.TextStrong())
							hintParagraph(tr(st.desc), ant.TextSecondary())
						})
					})
				}
			})
		})

		// 快捷键速查：按确认 / 保存 / 撤销 / 取色 / 微调 / 取消分组，键帽与说明分行对齐。
		a.section(tr("shot.keys_title"), func() {
			keys := []struct {
				keys, desc string
			}{
				{"shot.key_enter_keys", "shot.key_enter_desc"},
				{"shot.key_copy_keys", "shot.key_copy_desc"},
				{"shot.key_save_keys", "shot.key_save_desc"},
				{"shot.key_undo_keys", "shot.key_undo_desc"},
				{"shot.key_redo_keys", "shot.key_redo_desc"},
				{"shot.key_color_keys", "shot.key_color_desc"},
				{"shot.key_nudge_keys", "shot.key_nudge_desc"},
				{"shot.key_cancel_keys", "shot.key_cancel_desc"},
			}
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
				for _, row := range keys {
					row := row
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
						if a.isMobile() {
							ant.Tag(tr(row.keys))
							hintParagraph(tr(row.desc), ant.TextSecondary())
							return
						}
						// 桌面按键速查是两列表格：键帽列使用不随密度缩小的定宽，说明
						// 统一从同一条竖线开始，长重做组合键也不挤乱后续说明。
						mgo.Box().Style(s.Width(ant.Light().Spacing*60), s.NoShrink(true)).Children(func() {
							ant.Tag(tr(row.keys))
						})
						mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							hintParagraph(tr(row.desc), ant.TextSecondary())
						})
					})
				}
			})
		})

		mgo.Dynamic(func() {
			if msg := a.shotMsg.Get(); msg != "" {
				liveAlert(tr("common.brand"), ant.AlertType(ant.StatusSuccess), ant.AlertDescription(msg))
			}
		})
	})
}

// shotHotkeyStatusKey 返回截图页快捷键状态文案 key：未绑定 / 注册失败 / 已生效。
// 注册失败详情由 shotKeyErr 的 Alert 另行展示，这里只给简短状态。
func (a *App) shotHotkeyStatusKey() string {
	if a.shotKeySig.Peek().IsZero() {
		return "shot.status_none"
	}
	if a.shotKeyErr.Peek() != "" {
		return "shot.status_failed"
	}
	return "shot.status_ready"
}
