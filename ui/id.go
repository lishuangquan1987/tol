package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/idgen"
)

const idCodeFont = "Consolas, 'Courier New', monospace"

func (a *App) idPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("id.title"), ant.H3)
		ant.Paragraph(tr("id.desc"))

		a.section(tr("id.card"), func() {
			field := func(labelKey string, children func()) {
				mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr(labelKey), ant.TextStrong())
					children()
				})
			}
			rerunIfShown := func() {
				if a.idOut.Peek() != "" || a.idErr.Peek() != "" {
					a.runID()
				}
			}
			kindField := func() {
				mgo.Dynamic(func() {
					items := make([]ant.SelectItem[string], 0, len(idgen.Kinds))
					for _, k := range idgen.Kinds {
						items = append(items, ant.SelectItem[string]{Label: tr(idgen.KindLabelKey(k)), Value: string(k)})
					}
					ant.SelectOf[string](a.idKind, items,
						ant.AriaLabel(tr("id.aria_kind")),
						ant.OnChange(rerunIfShown)).Style(s.Width(s.Fill))
					// ULID 输出大小写（对标 ulid.org 的 lower / capital）：紧跟类型，
					// 只在 ULID 时出现；切换后立即按新选项重生成。
					if a.idKind.Get() == string(idgen.ULID) {
						ant.Checkbox(a.idLowerULID, tr("id.lower_ulid"), ant.OnChange(rerunIfShown))
					}
				})
			}
			countField := func() {
				ant.NumberInput(a.idCount,
					ant.NumberRange(idgen.MinCount, idgen.MaxCount),
					ant.NumberStep(1),
					ant.AriaLabel(tr("id.aria_count")),
					ant.OnChange(rerunIfShown)).Style(s.Width(s.Fill))
			}
			lengthField := func() {
				mgo.Dynamic(func() {
					// 只有 NanoID 用这个长度；其他类型时灰显禁用，避免改了没反应。
					ant.NumberInput(a.idLength,
						ant.NumberRange(idgen.MinNanoLength, idgen.MaxNanoLength),
						ant.NumberStep(1),
						ant.AriaLabel(tr("id.aria_length")),
						ant.Disabled(a.idKind.Get() != string(idgen.NanoID)),
						ant.OnChange(func() {
							if a.idKind.Peek() == string(idgen.NanoID) {
								rerunIfShown()
							}
						})).Style(s.Width(s.Fill))
				})
			}
			if a.isMobile() {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
					field("id.kind", kindField)
					field("id.count", countField)
					field("id.length", lengthField)
					ant.Button(tr("id.generate"), ant.Primary(), ant.OnClick(a.runID))
				})
			} else {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
					field("id.kind", kindField)
					field("id.count", countField)
					field("id.length", lengthField)
					ant.Button(tr("id.generate"), ant.Primary(), ant.OnClick(a.runID)).Style(s.AlignSelf(s.End))
				})
			}
			hintParagraph(tr("id.length_hint"), ant.TextSecondary())
		})

		a.errorAlert(a.idErr)
		a.idResultCard(t, tr)
	})
}

func (a *App) idCopyButton(value string, index int, tr func(string, ...any) string) {
	ant.Tooltip(tr("common.copy"), func() {
		a.copyFieldButton(
			ant.AriaLabel(tr("id.copy_n_aria", index)),
			ant.OnClick(func() { a.copyText(value) }))
	})
}

// idResultRow：每个 ID 独立一行，等宽字体 + 复制按钮；手机端长 ID 自动换行，
// 复制按钮固定在右侧。
func (a *App) idResultRow(t *mgo.Theme, tr func(string, ...any) string, value string, index int) {
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
		mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			mgo.Text(value).Style(
				s.Font(idCodeFont), s.FontSize(t.FontSize), s.LineHeight(1.4),
				s.TextColor(t.Text), s.BreakAll(true),
			)
		})
		a.idCopyButton(value, index, tr)
	})
}

// idResultCard 展示本批结果：元信息（数量 / 类型 / 字符数 / 是否时间有序）+
// 每个 ID 独立一行逐项复制 + 底部「复制全部文本」（兼容 idOut 多行报告）。
func (a *App) idResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		ptr := a.idRows.Get()
		if ptr == nil || len(*ptr) == 0 {
			return
		}
		rows := *ptr
		kind := idgen.Kind(a.idKind.Get())
		charLen := len([]rune(rows[0]))
		metaKey := "id.meta_random"
		if kind == idgen.UUIDv7 || kind == idgen.ULID {
			metaKey = "id.meta_time"
		}
		a.section(tr("id.result_title"), func() {
			hintParagraph(tr(metaKey, len(rows), tr(idgen.KindLabelKey(kind)), charLen), ant.TextSecondary())
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
				for i, id := range rows {
					id := id
					a.idResultRow(t, tr, id, i+1)
				}
			})
			ant.Button(tr("id.copy_all"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.idOut.Peek()) }))
		})
	})
}

func (a *App) runID() {
	a.idErr.Set("")
	ids, err := idgen.Generate(idgen.Options{
		Kind:      idgen.Kind(a.idKind.Peek()),
		Count:     int(a.idCount.Peek()),
		Length:    int(a.idLength.Peek()),
		Lowercase: a.idLowerULID.Peek(),
	})
	if err != nil {
		a.idOut.Set("")
		a.idRows.Set(nil)
		a.idErr.Set(a.errText(err))
		return
	}
	rows := append([]string(nil), ids...)
	a.idOut.Set(idgen.Format(ids))
	a.idRows.Set(&rows)
}
