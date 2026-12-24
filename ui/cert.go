package ui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/certx"
)

const (
	certAutoDelay    = 200 * time.Millisecond
	certAutoMaxBytes = 256 << 10
)

func (a *App) certPage() {
	t := mgoUntrackTheme()
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.fillPageColumn(t)
	col.Children(func() {
		a.fillHeader(t, tr("cert.title"), tr("cert.desc"))

		// 统一骨架：解析 / 示例 / 清空 / 暂停与错误提示在上方整行工具区；下方左输入框、
		// 右结构化结果区顶底对齐，结果在框内滚动，标题与「复制全部文本」进入右栏头。
		a.workbench(t, func() {
			a.fillToolbar(func() {
				ant.Button(tr("cert.parse"), ant.Size(ant.Small), ant.Primary(), ant.OnClick(func() { a.runCert(true) }))
			}, func() {
				a.smallText(tr("common.fill_sample"), func() {
					a.certIn.Set(certx.Sample())
					a.runCert(true)
				})
				a.smallText(tr("common.clear"), a.clearCert)
			})
			mgo.Dynamic(func() {
				if a.certAutoPaused.Get() {
					liveAlert(tr("cert.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("cert.live_paused_desc", certAutoMaxBytes/1024)))
				}
			})
			a.errorAlert(a.certErr)
		}, func() {
			a.paneTitle(tr("workbench.input"))
		}, func() {
			mgo.Dynamic(func() {
				ptr := a.certInfos.Get()
				if ptr == nil || len(*ptr) == 0 {
					ant.Paragraph(tr("common.result"), ant.TextStrong())
					return
				}
				a.resultHeader(tr("cert.result_title"), "", func() {
					a.linkButton(tr("cert.copy_all"), func() { a.copyText(a.certOut.Peek()) })
				})
			})
		}, func() {
			a.editorInput(a.certIn, tr("cert.placeholder"), tr("cert.aria"), a.scheduleCert)
		}, func() {
			mgo.Dynamic(func() {
				if strings.TrimSpace(a.certIn.Get()) == "" {
					a.emptyHint(tr("cert.empty_hint"))
					return
				}
				ptr := a.certInfos.Get()
				if ptr == nil || len(*ptr) == 0 {
					if a.certErr.Get() != "" {
						// 解析失败时仍保留与输入框同顶同底的结果面板，只给一行说明；
						// 不再叠空态插画，也不让右栏整块边界突然消失。
						a.resultPanel(func() {
							hintParagraph(tr("cert.error_hint"), ant.TextSecondary())
						})
					}
					if a.certAutoPaused.Get() {
						a.resultPanel(func() {
							hintParagraph(tr("workbench.paused_hint"), ant.TextSecondary())
						})
					}
					return
				}
				a.resultPanel(func() {
					mgo.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(func() {
						mgo.Dynamic(func() { a.certResultCard(t, tr) })
					})
				})
			})
		})
	})
}

// scheduleCert 在 PEM 变化后 200 ms 自动解析（不写历史）；>256 KiB 清空过期
// 结果并暂停提示，显式「解析证书」仍可立即运行。
func (a *App) scheduleCert() {
	a.certAutoGen++
	seq := a.certAutoGen
	if len(a.certIn.Peek()) > certAutoMaxBytes {
		a.certOut.Set("")
		a.certErr.Set("")
		a.certInfos.Set(nil)
		a.certAutoPaused.Set(true)
		return
	}
	a.certAutoPaused.Set(false)
	a.deferAuto(certAutoDelay, seq, &a.certAutoGen, func() {
		if strings.TrimSpace(a.certIn.Peek()) == "" {
			a.certOut.Set("")
			a.certErr.Set("")
			a.certInfos.Set(nil)
			return
		}
		oldSuppress := a.suppressHis
		a.suppressHis = true
		a.runCertNow(false)
		a.suppressHis = oldSuppress
	})
}

// runCert 是显式入口：取消待执行自动任务并立即解析，成功时记录历史。
func (a *App) runCert(record bool) {
	a.certAutoGen++
	a.runCertNow(record)
}

func (a *App) runCertNow(record bool) {
	a.certAutoPaused.Set(false)
	a.certErr.Set("")
	if strings.TrimSpace(a.certIn.Peek()) == "" {
		a.certOut.Set("")
		a.certInfos.Set(nil)
		return
	}
	infos, err := certx.Parse([]byte(a.certIn.Peek()))
	if err != nil {
		a.certOut.Set("")
		a.certInfos.Set(nil)
		a.certErr.Set(a.errText(err))
		return
	}
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	a.certOut.Set(formatCertReport(infos, time.Now(), tr))
	a.certInfos.Set(&infos)
	if record {
		a.pushHistory("cert", a.certIn.Peek())
	}
}

// clearCert 取消待执行自动解析并清空输入 / 文本报告 / 结构化结果 / 错误 / 暂停。
func (a *App) clearCert() {
	a.certAutoGen++
	a.certIn.Set("")
	a.certOut.Set("")
	a.certErr.Set("")
	a.certInfos.Set(nil)
	a.certAutoPaused.Set(false)
}

// openWithCert 接收首页 / 外部 PEM：重置旧结果并立即解析（不写历史）。
func (a *App) openWithCert(text string) {
	a.certAutoGen++
	a.certIn.Set(text)
	a.certOut.Set("")
	a.certErr.Set("")
	a.certInfos.Set(nil)
	a.certAutoPaused.Set(false)
	if strings.TrimSpace(text) != "" {
		a.runCertNow(false)
	}
}

// certCopyButton 是一行尾部的复制图标（tooltip + aria）。
func (a *App) certCopyButton(value, label string, tr func(string, ...any) string) {
	ant.Tooltip(tr("common.copy"), func() {
		a.copyFieldButton(
			ant.AriaLabel(tr("cert.copy_field_aria", label)),
			ant.OnClick(func() { a.copyText(value) }))
	})
}

// certDataRow 画一行「标签｜值｜[复制]」；桌面标签定宽与值同排，手机标签 / 复制
// 在上、值占满下一行，避免长指纹在窄屏被挤成很多行。
func (a *App) certDataRow(t *mgo.Theme, tr func(string, ...any) string, labelKey, value string, copyable bool) {
	label := tr(labelKey)
	if a.isMobile() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				ant.Paragraph(label, ant.TextStrong())
				mgo.Box().Style(s.Grow(1))
				if copyable {
					a.certCopyButton(value, label, tr)
				}
			})
			ant.Paragraph(value)
		})
		return
	}
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
		mgo.Box().Style(s.Width(t.Space(36)), s.NoShrink(true)).Children(func() {
			ant.Paragraph(label, ant.TextStrong())
		})
		mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ant.Paragraph(value)
		})
		if copyable {
			a.certCopyButton(value, label, tr)
		}
	})
}

// certResultCard 把每张证书渲染为独立分区：状态置顶（有效绿色 / 过期红色 /
// 尚未生效黄色），其余字段逐项可复制；多证书链依次分隔（标题与复制全部文本在右栏头）。
func (a *App) certResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	ptr := a.certInfos.Get()
	if ptr == nil || len(*ptr) == 0 {
		return
	}
	infos := *ptr
	now := time.Now()
	yesNo := func(v bool) string {
		if v {
			return tr("common.yes")
		}
		return tr("common.no")
	}
	for _, info := range infos {
		info := info
		ant.Divider(ant.DividerText(tr("cert.item", info.Index)))
		statusKey, days := certx.Status(info, now)
		statusText := tr(statusKey, days)
		switch statusKey {
		case "cert.status_expired":
			liveAlert(statusText, ant.AlertType(ant.StatusError))
		case "cert.status_not_yet":
			liveAlert(statusText, ant.AlertType(ant.StatusWarning))
		default:
			ant.Paragraph(statusText, ant.TextStrong(), ant.TextSuccess())
		}
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			a.certDataRow(t, tr, "cert.subject", info.Subject, true)
			a.certDataRow(t, tr, "cert.issuer", info.Issuer, true)
			a.certDataRow(t, tr, "cert.serial", info.Serial, true)
			a.certDataRow(t, tr, "cert.not_before", info.NotBefore.UTC().Format(time.RFC3339), true)
			a.certDataRow(t, tr, "cert.not_after", info.NotAfter.UTC().Format(time.RFC3339), true)
			if san := certSANText(info); san != "" {
				a.certDataRow(t, tr, "cert.san", san, true)
			} else {
				a.certDataRow(t, tr, "cert.san", tr("cert.san_none"), false)
			}
			a.certDataRow(t, tr, "cert.key", info.KeyType, true)
			a.certDataRow(t, tr, "cert.sig_alg", info.SigAlg, true)
			a.certDataRow(t, tr, "cert.is_ca", yesNo(info.IsCA), false)
			a.certDataRow(t, tr, "cert.self_signed", yesNo(info.SelfSigned), false)
			a.certDataRow(t, tr, "cert.fingerprint_sha1", info.SHA1, true)
			a.certDataRow(t, tr, "cert.fingerprint_sha256", info.SHA256, true)
		})
	}
}

func certSANText(info certx.CertInfo) string {
	san := make([]string, 0, len(info.DNSNames)+len(info.IPAddresses)+len(info.Emails))
	for _, d := range info.DNSNames {
		san = append(san, "DNS:"+d)
	}
	for _, ip := range info.IPAddresses {
		san = append(san, "IP:"+ip)
	}
	for _, e := range info.Emails {
		san = append(san, "Email:"+e)
	}
	if len(san) == 0 {
		return ""
	}
	return strings.Join(san, ", ")
}

func formatCertReport(infos []certx.CertInfo, now time.Time, tr func(string, ...any) string) string {
	var b strings.Builder
	for i, info := range infos {
		if i > 0 {
			b.WriteString("\n\n")
		}
		yesNo := func(v bool) string {
			if v {
				return tr("common.yes")
			}
			return tr("common.no")
		}
		statusKey, days := certx.Status(info, now)
		sanText := certSANText(info)
		if sanText == "" {
			sanText = tr("cert.san_none")
		}
		fmt.Fprintf(&b, "%s\n", tr("cert.item", info.Index))
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.subject"), info.Subject)
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.issuer"), info.Issuer)
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.serial"), info.Serial)
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.status"), tr(statusKey, days))
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.not_before"), info.NotBefore.UTC().Format(time.RFC3339))
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.not_after"), info.NotAfter.UTC().Format(time.RFC3339))
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.san"), sanText)
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.key"), info.KeyType)
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.sig_alg"), info.SigAlg)
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.is_ca"), yesNo(info.IsCA))
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.self_signed"), yesNo(info.SelfSigned))
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.fingerprint_sha1"), info.SHA1)
		fmt.Fprintf(&b, "%s: %s", tr("cert.fingerprint_sha256"), info.SHA256)
	}
	return b.String()
}
