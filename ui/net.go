package ui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/netx"
)

const (
	netAutoDelay    = 180 * time.Millisecond
	netAutoMaxBytes = 256 << 10
)

func (a *App) netPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("net.title"), ant.H3)
		ant.Paragraph(tr("net.desc"))
		ant.Paragraph(tr("net.live_hint", netAutoMaxBytes/1024), ant.TextSecondary())

		ant.Card(tr("net.url_card"), func() {
			a.inlineFieldRow(t, func() {
				ant.TextInput(a.urlIn,
					ant.Placeholder(tr("net.url_placeholder")),
					ant.AriaLabel(tr("net.url_aria")),
					ant.OnChange(a.scheduleURL))
			}, func() {
				ant.Button(tr("net.url_run"), ant.Primary(), ant.OnClick(a.runURL))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.urlIn.Set(tr("net.url_sample"))
					a.runURL()
				}))
				ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearURL))
			})
			mgo.Dynamic(func() {
				if a.urlAutoPaused.Get() {
					ant.Alert(tr("net.pause_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("net.pause_desc", netAutoMaxBytes/1024)))
				}
			})
			a.errorAlert(a.urlErr)
			a.urlParsedCard(t, tr)
		})

		ant.Card(tr("net.cidr_card"), func() {
			a.inlineFieldRow(t, func() {
				ant.TextInput(a.cidrIn,
					ant.Placeholder(tr("net.cidr_placeholder")),
					ant.AriaLabel(tr("net.cidr_aria")),
					ant.OnChange(a.scheduleCIDR))
			}, func() {
				ant.Button(tr("net.cidr_run"), ant.Primary(), ant.OnClick(a.runCIDR))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.cidrIn.Set(tr("net.cidr_sample"))
					a.runCIDR()
				}))
				ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearCIDR))
			})
			mgo.Dynamic(func() {
				if a.cidrAutoPaused.Get() {
					ant.Alert(tr("net.pause_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("net.pause_desc", netAutoMaxBytes/1024)))
				}
			})
			a.errorAlert(a.cidrErr)
			a.cidrInfoCard(t, tr)
		})
	})
}

// scheduleURL 在 URL 输入变化后自动解析（180 ms 防抖）；超限时清掉过期结果、
// 暂停自动解析并提示，显式按钮仍可运行。
func (a *App) scheduleURL() {
	a.urlAutoGen++
	seq := a.urlAutoGen
	if len(a.urlIn.Peek()) > netAutoMaxBytes {
		a.urlOut.Set("")
		a.urlErr.Set("")
		a.urlResult.Set(nil)
		a.urlAutoPaused.Set(true)
		return
	}
	a.urlAutoPaused.Set(false)
	time.AfterFunc(netAutoDelay, func() {
		a.postUI(func() {
			if seq != a.urlAutoGen {
				return
			}
			if strings.TrimSpace(a.urlIn.Peek()) == "" {
				a.urlOut.Set("")
				a.urlErr.Set("")
				a.urlResult.Set(nil)
				return
			}
			oldSuppress := a.suppressHis
			a.suppressHis = true
			a.runURLNow()
			a.suppressHis = oldSuppress
		})
	})
}

func (a *App) clearURL() {
	a.urlAutoGen++
	a.urlIn.Set("")
	a.urlOut.Set("")
	a.urlErr.Set("")
	a.urlResult.Set(nil)
	a.urlAutoPaused.Set(false)
}

// runURL 是显式立即解析入口：取消待执行自动任务并清除暂停提示。
func (a *App) runURL() {
	a.urlAutoGen++
	a.runURLNow()
}

func (a *App) runURLNow() {
	a.urlAutoPaused.Set(false)
	a.urlErr.Set("")
	raw := a.urlIn.Peek()
	if strings.TrimSpace(raw) == "" {
		a.urlOut.Set("")
		a.urlResult.Set(nil)
		return
	}
	parts, err := netx.ParseURL(raw)
	if err != nil {
		a.urlErr.Set(a.errText(err))
		a.urlOut.Set("")
		a.urlResult.Set(nil)
		return
	}
	tr := a.t
	var b strings.Builder
	lines := [][2]string{
		{"net.scheme", parts.Scheme},
		{"net.host", parts.Host},
		{"net.port", parts.Port},
		{"net.path", parts.Path},
		{"net.user", parts.User},
		{"net.fragment", parts.Fragment},
	}
	for _, kv := range lines {
		if kv[1] == "" {
			continue
		}
		fmt.Fprintf(&b, "%s: %s\n", tr(kv[0]), kv[1])
	}
	fmt.Fprintf(&b, "%s (%s):\n", tr("net.query"), tr("net.query_count", len(parts.Query)))
	if len(parts.Query) == 0 {
		fmt.Fprintf(&b, "  %s\n", tr("net.no_query"))
	}
	for _, q := range parts.Query {
		fmt.Fprintf(&b, "  %s\n", tr("net.query_item", q.Key, q.Value))
	}
	a.urlOut.Set(strings.TrimRight(b.String(), "\n"))
	a.urlResult.Set(&parts)
	a.pushHistory("net", raw)
}

// scheduleCIDR 在 CIDR 输入变化后自动计算（180 ms 防抖）；边界与 URL 相同。
func (a *App) scheduleCIDR() {
	a.cidrAutoGen++
	seq := a.cidrAutoGen
	if len(a.cidrIn.Peek()) > netAutoMaxBytes {
		a.cidrOut.Set("")
		a.cidrErr.Set("")
		a.cidrInfo.Set(nil)
		a.cidrAutoPaused.Set(true)
		return
	}
	a.cidrAutoPaused.Set(false)
	time.AfterFunc(netAutoDelay, func() {
		a.postUI(func() {
			if seq != a.cidrAutoGen {
				return
			}
			if strings.TrimSpace(a.cidrIn.Peek()) == "" {
				a.cidrOut.Set("")
				a.cidrErr.Set("")
				a.cidrInfo.Set(nil)
				return
			}
			oldSuppress := a.suppressHis
			a.suppressHis = true
			a.runCIDRNow()
			a.suppressHis = oldSuppress
		})
	})
}

func (a *App) clearCIDR() {
	a.cidrAutoGen++
	a.cidrIn.Set("")
	a.cidrOut.Set("")
	a.cidrErr.Set("")
	a.cidrInfo.Set(nil)
	a.cidrAutoPaused.Set(false)
}

func (a *App) runCIDR() {
	a.cidrAutoGen++
	a.runCIDRNow()
}

func (a *App) runCIDRNow() {
	a.cidrAutoPaused.Set(false)
	a.cidrErr.Set("")
	raw := a.cidrIn.Peek()
	if strings.TrimSpace(raw) == "" {
		a.cidrOut.Set("")
		a.cidrInfo.Set(nil)
		return
	}
	info, err := netx.ParseCIDR(raw)
	if err != nil {
		a.cidrErr.Set(a.errText(err))
		a.cidrOut.Set("")
		a.cidrInfo.Set(nil)
		return
	}
	tr := a.t
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.prefix"), info.Prefix)
	fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.network"), info.Network)
	fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.broadcast"), info.Broadcast)
	fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.mask"), info.Mask)
	fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.hosts"), info.Hosts)
	fmt.Fprintf(&b, "%s: %s ~ %s\n", tr("net.cidr.range"), info.RangeFrom, info.RangeTo)
	ver := "IPv4"
	if info.Version == 128 {
		ver = "IPv6"
	}
	fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.version"), ver)
	if info.Contains != nil {
		if *info.Contains {
			fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.contains"), tr("net.cidr.contains_yes", info.CheckIP))
		} else {
			fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.contains"), tr("net.cidr.contains_no", info.CheckIP))
		}
	}
	a.cidrOut.Set(strings.TrimRight(b.String(), "\n"))
	a.cidrInfo.Set(&info)
	a.pushHistory("net", raw)
}

// netCopyButton 是结果行尾的统一复制图标（主题色、tooltip 与 aria 标签）。
func (a *App) netCopyButton(value, label string, tr func(string, ...any) string) {
	ant.Tooltip(tr("common.copy"), func() {
		ant.Button("", ant.ButtonIcon(ant.Copy),
			ant.AriaLabel(tr("net.copy_field_aria", label)),
			ant.OnClick(func() { a.copyText(value) }))
	})
}

// netFieldRow 画一行「字段名｜值｜复制」，字段名定宽避免各行值不对齐。
func (a *App) netFieldRow(t *mgo.Theme, tr func(string, ...any) string, labelKey, value string) {
	label := tr(labelKey)
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
		mgo.Box().Style(s.Width(t.Space(25)), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			ant.Paragraph(label, ant.TextStrong())
		})
		mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ant.Paragraph(value)
		})
		a.netCopyButton(value, label, tr)
	})
}

// urlParsedCard 用结构化字段行 + 查询参数行替代纯文本输出：每个值可单独复制，
// 底部仍可一键复制全部文本（urlOut 保留原文格式，兼容已有复制习惯）。
func (a *App) urlParsedCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		parts := a.urlResult.Get()
		if parts == nil {
			return
		}
		ant.Card(tr("net.url_result"), func() {
			fields := []struct{ label, value string }{
				{"net.scheme", parts.Scheme},
				{"net.host", parts.Host},
				{"net.port", parts.Port},
				{"net.path", parts.Path},
				{"net.user", parts.User},
				{"net.fragment", parts.Fragment},
			}
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
				for _, f := range fields {
					if f.value != "" {
						a.netFieldRow(t, tr, f.label, f.value)
					}
				}
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				ant.Paragraph(tr("net.query"), ant.TextStrong())
				ant.Paragraph(tr("net.query_count", len(parts.Query)), ant.TextSecondary())
			})
			if len(parts.Query) == 0 {
				ant.Paragraph(tr("net.no_query"), ant.TextSecondary())
			} else {
				ant.Paragraph(tr("net.query_decoded_hint"), ant.TextSecondary())
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
					for _, q := range parts.Query {
						q := q
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
							mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								ant.Paragraph(q.Key, ant.TextStrong())
								if q.Value == "" {
									ant.Paragraph(tr("net.empty_value"), ant.TextSecondary())
								} else {
									ant.Paragraph(q.Value)
								}
							})
							if q.Value != "" {
								a.netCopyButton(q.Value, q.Key, tr)
							}
						})
					}
				})
			}
			ant.Button(tr("net.copy_all"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.urlOut.Peek()) }))
		})
	})
}

// cidrInfoCard 把子网计算结果显示为可逐项复制的字段表，比长文本更易扫读。
func (a *App) cidrInfoCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		info := a.cidrInfo.Get()
		if info == nil {
			return
		}
		ant.Card(tr("net.cidr_result"), func() {
			fields := []struct{ label, value string }{
				{"net.cidr.prefix", info.Prefix},
				{"net.cidr.network", info.Network},
				{"net.cidr.broadcast", info.Broadcast},
				{"net.cidr.mask", info.Mask},
				{"net.cidr.hosts", info.Hosts},
				{"net.cidr.range", info.RangeFrom + " ~ " + info.RangeTo},
			}
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
				for _, f := range fields {
					a.netFieldRow(t, tr, f.label, f.value)
				}
				ver := "IPv4"
				if info.Version == 128 {
					ver = "IPv6"
				}
				a.netFieldRow(t, tr, "net.cidr.version", ver)
				if info.Contains != nil {
					res := tr("net.cidr.contains_no", info.CheckIP)
					if *info.Contains {
						res = tr("net.cidr.contains_yes", info.CheckIP)
					}
					a.netFieldRow(t, tr, "net.cidr.contains", res)
				}
			})
			ant.Button(tr("net.copy_all"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.cidrOut.Peek()) }))
		})
	})
}
