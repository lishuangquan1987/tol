//go:build !js

package ui

import (
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/netscan"
)

// netscanPageView 渲染网络扫描页：存活主机（并发 ping sweep）→ 端口扫描
// （并发 TCP connect），两个作业相互独立、结果实时显示。
func (a *App) netscanPageView() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("netscan.title"), ant.H3)
		ant.Paragraph(tr("netscan.desc"))
		a.section(tr("netscan.alive.title"), func() { a.netscanSweepSection(t, tr) })
		a.section(tr("netscan.ports.title"), func() { a.netscanPortsSection(t, tr) })
	})
}

// netscanSweepSection 渲染存活扫描卡：目标输入 + 开始 / 取消，结果实时逐条出现，
// 每行可一键把 IP 带入下方的端口扫描。
func (a *App) netscanSweepSection(t *mgo.Theme, tr func(string, ...any) string) {
	a.inlineFieldRow(t, func() {
		mainTextInput(a.netscan.targets, tr("netscan.alive.placeholder"), tr("netscan.alive.aria"), nil)
	}, func() {})
	mgo.Dynamic(func() {
		d := &a.netscan
		d.rev.Get()
		running := d.sweepStatus == "running"
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			if running {
				ant.Button(tr("netscan.cancel"), ant.AriaLabel(tr("netscan.cancel_sweep_aria")), ant.OnClick(a.cancelNetscanSweep))
			} else {
				ant.Button(tr("netscan.run"), ant.AriaLabel(tr("netscan.run_sweep_aria")), ant.Primary(), ant.OnClick(a.startNetscanSweep))
			}
		})
		a.netscanSweepResults(t, tr)
	})
}

// netscanSweepResults 渲染存活扫描的进度、汇总与结果行（全部依赖 rev 动态重建）。
func (a *App) netscanSweepResults(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		d := &a.netscan
		d.rev.Get()
		if d.sweepErrRaw != nil {
			liveAlert(a.errText(d.sweepErrRaw), ant.AlertType(ant.StatusError))
		}
		switch d.sweepStatus {
		case "running":
			liveSpinner(ant.SpinnerTip(tr("netscan.running", d.sweepScanned, d.sweepTotal)))
		case "done":
			// 计数 / 耗时只在下面的 summary 行展示一次，避免同屏重复两遍。
			liveAlert(tr("netscan.alive.done"), ant.AlertType(ant.StatusSuccess))
		case "canceled":
			liveAlert(tr("netscan.canceled"), ant.AlertType(ant.StatusWarning))
		}
		if len(d.sweepHosts) == 0 {
			switch d.sweepStatus {
			case "":
				hintParagraph(tr("netscan.alive.empty_hint"), ant.TextSecondary())
			case "done":
				hintParagraph(tr("netscan.alive.none"), ant.TextSecondary())
			}
			return
		}
		elapsed := d.sweepElapsed
		if d.sweepStatus == "running" {
			elapsed = time.Since(d.sweepStart)
		}
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			hintParagraph(tr("netscan.alive.summary", len(d.sweepHosts), d.sweepScanned, d.sweepTotal, netscanFormatElapsed(elapsed)), ant.TextSecondary())
			a.copyFieldButton(ant.Size(ant.Small), ant.AriaLabel(tr("netscan.copy")), ant.OnClick(func() {
				a.copyText(netscanSweepCopyText(d.sweepHosts))
			}))
		})
		rows := netscanSortedHosts(d.sweepHosts)
		if len(rows) < len(d.sweepHosts) {
			hintParagraph(tr("netscan.rows_more", len(rows)), ant.TextSecondary())
		}
		for _, h := range rows {
			ip := h.IP.String()
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Paragraph(ip, ant.TextStrong())
				hintParagraph(netscan.FormatMS(h.RTT), ant.TextSecondary())
				mgo.Box().Style(s.Grow(1))
				ant.Button(tr("netscan.alive.scan_ports"), ant.Size(ant.Small), ant.ButtonText(), ant.OnClick(func() {
					a.netscanScanPortsFor(ip)
				}))
			})
		}
	})
}

// netscanPortsSection 渲染端口扫描卡：目标 IP + 端口（留空 = 常用端口）+
// 开始 / 取消，开放端口实时逐条出现。
func (a *App) netscanPortsSection(t *mgo.Theme, tr func(string, ...any) string) {
	a.inlineFieldRow(t, func() {
		mainTextInput(a.netscan.portIP, tr("netscan.ports.ip_placeholder"), tr("netscan.ports.ip_aria"), nil)
	}, func() {})
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
		mainTextInput(a.netscan.portSpec, tr("netscan.ports.spec_placeholder"), tr("netscan.ports.spec_aria"), nil)
	})
	mgo.Dynamic(func() {
		d := &a.netscan
		d.rev.Get()
		running := d.portStatus == "running"
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			if running {
				ant.Button(tr("netscan.cancel"), ant.AriaLabel(tr("netscan.cancel_ports_aria")), ant.OnClick(a.cancelNetscanPorts))
			} else {
				ant.Button(tr("netscan.run"), ant.AriaLabel(tr("netscan.run_ports_aria")), ant.Primary(), ant.OnClick(a.startNetscanPorts))
			}
			ant.Button(tr("netscan.ports.fill_common"), ant.ButtonText(), ant.Disabled(running), ant.OnClick(a.fillNetscanCommonPorts))
		})
		if running && d.portTotal > 5000 {
			hintParagraph(tr("netscan.ports.big", d.portTotal), ant.TextSecondary())
		}
		a.netscanPortsResults(t, tr)
	})
}

// netscanPortsResults 渲染端口扫描的进度、汇总与开放端口行。
func (a *App) netscanPortsResults(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		d := &a.netscan
		d.rev.Get()
		if d.portErrRaw != nil {
			liveAlert(a.errText(d.portErrRaw), ant.AlertType(ant.StatusError))
		}
		switch d.portStatus {
		case "running":
			liveSpinner(ant.SpinnerTip(tr("netscan.running", d.portScanned, d.portTotal)))
		case "done":
			liveAlert(tr("netscan.ports.done"), ant.AlertType(ant.StatusSuccess))
		case "canceled":
			liveAlert(tr("netscan.canceled"), ant.AlertType(ant.StatusWarning))
		}
		if d.portStatus == "" {
			hintParagraph(tr("netscan.ports.empty_hint"), ant.TextSecondary())
		}
		if len(d.portOpen) == 0 {
			if d.portStatus == "done" || d.portStatus == "canceled" {
				hintParagraph(tr("netscan.ports.none"), ant.TextSecondary())
			}
			return
		}
		elapsed := d.portElapsed
		if d.portStatus == "running" {
			elapsed = time.Since(d.portStart)
		}
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			if d.portStatus == "running" {
				// 运行中只有 Open 数与进度是实时的（Closed / Filtered 随扫描结束汇总）。
				hintParagraph(tr("netscan.ports.summary_live", len(d.portOpen), d.portScanned, d.portTotal, netscanFormatElapsed(elapsed)), ant.TextSecondary())
			} else {
				hintParagraph(tr("netscan.ports.summary", d.portStats.Open, d.portStats.Closed, d.portStats.Filtered, d.portScanned, d.portTotal, netscanFormatElapsed(elapsed)), ant.TextSecondary())
			}
			a.copyFieldButton(ant.Size(ant.Small), ant.AriaLabel(tr("netscan.copy")), ant.OnClick(func() {
				a.copyText(netscanPortsCopyText(d.portTarget, d.portOpen, d.portStats))
			}))
		})
		rows := netscanSortedPorts(d.portOpen)
		if len(rows) < len(d.portOpen) {
			hintParagraph(tr("netscan.rows_more", len(rows)), ant.TextSecondary())
		}
		for _, p := range rows {
			addr := d.portTarget + ":" + strconv.FormatUint(uint64(p.Port), 10)
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Paragraph(addr, ant.TextStrong())
				if name := netscan.ServiceName(p.Port); name != "" {
					ant.Tag(name)
				}
				hintParagraph(netscan.FormatMS(p.RTT), ant.TextSecondary())
				mgo.Box().Style(s.Grow(1))
				a.copyFieldButton(ant.Size(ant.Small), ant.AriaLabel(a.t("common.copy")), ant.OnClick(func() { a.copyText(addr) }))
			})
		}
	})
}
