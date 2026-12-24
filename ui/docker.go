//go:build !js

package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/dockerx"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

// dockerPageView 渲染 Docker 镜像页：环境检测 / 一键安装 → 搜索镜像 → 点镜像
// 展开标签与操作（拉取 / TOL 加速拉取 / 重命名）→ 完整命令输出。
func (a *App) dockerPageView() {
	a.ensureDockerEnv(false)
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("docker.title"), ant.H3)
		ant.Paragraph(tr("docker.desc"))
		a.section(tr("docker.env.title"), func() { a.dockerEnvSection(t, tr) })
		a.section(tr("docker.search.title"), func() { a.dockerSearchSection(t, tr) })
	})
}

func dockerKindLabel(tr func(string, ...any) string, kind string) string {
	switch kind {
	case dockerJobPull:
		return tr("docker.job.kind.pull")
	case dockerJobTolPull:
		return tr("docker.job.kind.tolpull")
	case dockerJobRename:
		return tr("docker.job.kind.rename")
	case dockerJobInstallWSL:
		return tr("docker.job.kind.installwsl")
	case dockerJobInstallEngine:
		return tr("docker.job.kind.installengine")
	case dockerJobStartDaemon:
		return tr("docker.job.kind.startdaemon")
	}
	return kind
}

func dockerKindIsEnvJob(kind string) bool {
	switch kind {
	case dockerJobInstallWSL, dockerJobInstallEngine, dockerJobStartDaemon:
		return true
	}
	return false
}

// dockerJobPanel 渲染当前作业的运行状态 / 结果 + 完整命令日志（日志单独订阅
// logSig，拉取进度频繁刷新时不会重建整页）。适用于环境安装作业与拉取 / 重命名作业。
func (a *App) dockerJobPanel(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		d := &a.docker
		d.rev.Get()
		if d.jobStatus == "" && d.log == "" {
			return
		}
		kind := dockerKindLabel(tr, d.jobKind)
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			switch {
			case d.jobRunning:
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ant.Spinner(ant.SpinnerTip(tr("docker.job.running", kind, d.jobTarget)))
					if d.jobKind != dockerJobInstallWSL {
						ant.Button(tr("docker.cancel"), ant.ButtonText(), ant.OnClick(a.dockerCancelJob))
					}
				})
			case d.jobStatus == "success":
				ant.Alert(tr("docker.job.success", kind, d.jobTarget), ant.AlertType(ant.StatusSuccess))
			case d.jobStatus == "canceled":
				ant.Alert(tr("docker.job.canceled", kind, d.jobTarget), ant.AlertType(ant.StatusWarning))
			case d.jobStatus == "failed":
				msg := tr("docker.job.failed", kind, d.jobTarget)
				if d.jobErr != nil {
					ant.Alert(msg, ant.AlertType(ant.StatusError), ant.AlertDescription(a.errText(d.jobErr)))
				} else {
					ant.Alert(msg, ant.AlertType(ant.StatusError))
				}
			}
			mgo.Dynamic(func() {
				log := d.logSig.Get()
				if log == "" {
					return
				}
				a.codeBlock(log)
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
					ant.Button(tr("common.copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(log) }))
				})
			})
		})
	})
}

// dockerEnvSection 渲染环境检测卡片：Windows 依次检查 WSL → 发行版 → Docker
// CLI → 守护进程；Linux / macOS 只检查本机 Docker 与守护进程。缺失时给出
// 一键安装（仅 Windows）/ 启动按钮与说明。
func (a *App) dockerEnvSection(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		d := &a.docker
		d.rev.Get()
		if !d.envChecked {
			ant.Spinner(ant.SpinnerTip(tr("docker.env.checking")))
			return
		}
		e := d.env
		statusRow := func(label, value string, opt ant.TagOption) {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Paragraph(label, ant.TextSecondary())
				ant.Tag(value, opt)
			})
		}
		if e.OS == "windows" {
			switch {
			case !e.WSLInstalled:
				statusRow(tr("docker.env.wsl"), tr("docker.env.not_installed"), ant.TagError())
			case e.WSLDistro == "":
				statusRow(tr("docker.env.wsl"), tr("docker.env.wsl_no_distro"), ant.TagWarning())
			default:
				statusRow(tr("docker.env.wsl"), tr("docker.env.wsl_ready", e.WSLDistro), ant.TagSuccess())
			}
		}
		if e.DockerInstalled {
			ver := e.ClientVersion
			if ver == "" {
				ver = tr("docker.env.installed")
			}
			statusRow(tr("docker.env.cli"), tr("docker.env.version", ver), ant.TagSuccess())
		} else {
			statusRow(tr("docker.env.cli"), tr("docker.env.not_installed"), ant.TagError())
		}
		if e.DaemonRunning {
			ver := e.ServerVersion
			if ver == "" {
				ver = tr("docker.env.running")
			}
			statusRow(tr("docker.env.daemon"), tr("docker.env.daemon_running", ver), ant.TagSuccess())
		} else {
			statusRow(tr("docker.env.daemon"), tr("docker.env.daemon_stopped"), ant.TagError())
		}

		hint := ""
		if e.OS == "windows" {
			switch {
			case !e.WSLInstalled:
				hint = tr("docker.env.need_wsl")
			case e.WSLDistro == "":
				hint = tr("docker.env.need_distro")
			case !e.DockerInstalled:
				hint = tr("docker.env.need_docker")
			case !e.DaemonRunning:
				hint = tr("docker.env.need_daemon")
			}
		} else if !e.DockerInstalled {
			hint = tr("docker.env.need_docker_unix")
		} else if !e.DaemonRunning {
			hint = tr("docker.env.need_daemon_unix")
		}
		if hint != "" {
			ant.Alert(hint, ant.AlertType(ant.StatusWarning))
		} else {
			ant.Alert(tr("docker.env.ready"), ant.AlertType(ant.StatusSuccess))
		}

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			if d.envChecking {
				ant.Spinner(ant.SpinnerTip(tr("docker.env.checking")))
			}
			disabled := d.jobRunning
			if e.OS == "windows" {
				switch {
				case !e.WSLInstalled || e.WSLDistro == "":
					ant.Button(tr("docker.env.install_wsl"), ant.Primary(), ant.Disabled(disabled), ant.OnClick(a.dockerInstallWSL))
				case !e.DockerInstalled:
					ant.Button(tr("docker.env.install_docker"), ant.Primary(), ant.Disabled(disabled), ant.OnClick(a.dockerInstallEngine))
				case !e.DaemonRunning:
					ant.Button(tr("docker.env.start_daemon"), ant.Primary(), ant.Disabled(disabled), ant.OnClick(a.dockerStartDaemon))
				}
			}
			ant.Button(tr("docker.env.recheck"), ant.Disabled(d.envChecking || d.jobRunning), ant.OnClick(func() { a.ensureDockerEnv(true) }))
		})
		if e.OS == "windows" {
			ant.Paragraph(tr("docker.env.windows_note"), ant.TextSecondary())
		}
		if dockerKindIsEnvJob(d.jobKind) && (d.jobStatus != "" || d.log != "") {
			a.dockerJobPanel(t, tr)
		}
	})
}

// dockerSearchSection 渲染搜索框、热门镜像快捷入口、搜索状态与结果列表。
func (a *App) dockerSearchSection(t *mgo.Theme, tr func(string, ...any) string) {
	ant.SearchInput(a.docker.query,
		ant.Placeholder(tr("docker.search.placeholder")),
		ant.AriaLabel(tr("docker.search.aria")),
		ant.OnSubmit(a.runDockerSearch)).Style(s.Width(s.Fill))
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
		ant.Paragraph(tr("docker.search.try"), ant.TextSecondary())
		for _, sample := range dockerSearchSamples {
			name := sample
			ant.Button(name, ant.Size(ant.Small), ant.ButtonText(), ant.OnClick(func() {
				a.docker.query.Set(name)
				a.runDockerSearch()
			}))
		}
	})
	ant.Paragraph(tr("docker.search.hint"), ant.TextSecondary())

	mgo.Dynamic(func() {
		d := &a.docker
		d.rev.Get()
		if d.searchErr != nil {
			ant.Alert(tr("common.error_title"), ant.AlertType(ant.StatusError), ant.AlertDescription(a.errText(d.searchErr)))
		}
		if len(d.results) == 0 {
			if d.searching {
				ant.Spinner(ant.SpinnerTip(tr("docker.search.searching")))
				return
			}
			if d.searchErr == nil {
				if d.searchQuery == "" {
					ant.Paragraph(tr("docker.search.empty_hint"), ant.TextSecondary())
				} else {
					ant.Paragraph(tr("docker.search.no_result", d.searchQuery), ant.TextSecondary())
				}
			}
			if !dockerKindIsEnvJob(d.jobKind) && d.selected < 0 && (d.jobStatus != "" || d.log != "") {
				a.dockerJobPanel(t, tr)
			}
			return
		}
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Paragraph(tr("docker.search.summary", len(d.results), d.total), ant.TextSecondary())
			if d.searching {
				ant.Spinner(ant.SpinnerTip(tr("docker.search.loading_more")))
			}
		})
		for i := range d.results {
			a.dockerImageView(t, tr, i)
		}
		if d.hasMore {
			mgo.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ant.Button(tr("docker.search.more"), ant.Disabled(d.searching), ant.OnClick(a.dockerSearchMore))
			})
		}
		if !dockerKindIsEnvJob(d.jobKind) && d.selected < 0 && (d.jobStatus != "" || d.log != "") {
			a.dockerJobPanel(t, tr)
		}
	})
}

// dockerImageView 渲染一条镜像搜索结果（点击整行选中并加载标签），选中后
// 在下方展开标签列表与拉取 / 重命名操作。
func (a *App) dockerImageView(t *mgo.Theme, tr func(string, ...any) string, idx int) {
	d := &a.docker
	if idx < 0 || idx >= len(d.results) {
		return
	}
	img := d.results[idx]
	selected := d.selected == idx
	uiButtonBaseRow(func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Padding(t.Space(1), t.Space(2))).Children(func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
				if selected {
					ant.Icon(ant.Down, ant.IconSizeDIP(t.Space(3)), ant.IconColor(s.Palette.TextMuted))
				} else {
					ant.Icon(ant.Right, ant.IconSizeDIP(t.Space(3)), ant.IconColor(s.Palette.TextMuted))
				}
				ant.Paragraph(img.DisplayName(), ant.TextStrong())
				if img.Official {
					ant.Tag(tr("docker.official"), ant.TagPrimary())
				}
				if selected {
					ant.Tag(tr("docker.selected"), ant.TagSuccess())
				}
			})
			if img.Description != "" {
				ant.Paragraph(img.Description, ant.TextSecondary())
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Paragraph(tr("docker.image.pulls", dockerx.HumanCount(img.PullCount)), ant.TextSecondary())
				ant.Paragraph(tr("docker.image.stars", dockerx.HumanCount(int64(img.Stars))), ant.TextSecondary())
				if img.Registry != "" && img.Registry != dockerx.DefaultRegistry {
					ant.Tag(img.Registry)
				}
			})
		})
	}, func() { a.dockerSelectImage(idx) })
	if selected {
		a.dockerDetailView(t, tr, idx)
	}
}

// dockerDetailView 渲染选中镜像的标签区与操作区。
func (a *App) dockerDetailView(t *mgo.Theme, tr func(string, ...any) string, idx int) {
	d := &a.docker
	img := d.results[idx]
	mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Padding(0, 0, 0, t.Space(5))).Children(func() {
		// 标签列表
		if d.tagsLoading && len(d.tags) == 0 {
			ant.Spinner(ant.SpinnerTip(tr("docker.tags.loading")))
		}
		if d.tagsErr != nil {
			ant.Alert(tr("docker.tags.failed"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(a.errText(d.tagsErr)))
			ant.Button(tr("docker.tags.retry"), ant.ButtonText(), ant.OnClick(a.dockerReloadTags))
		}
		if len(d.tags) > 0 {
			ant.Paragraph(tr("docker.tags.title"), ant.TextStrong())
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				for i := range d.tags {
					name := d.tags[i].Name
					opts := []ant.ControlOption{ant.Size(ant.Small), ant.OnClick(func() { a.dockerSelectTag(name) })}
					if name == d.tag {
						opts = append(opts, ant.Primary())
					} else {
						opts = append(opts, ant.ButtonText())
					}
					ant.Button(name, opts...)
				}
			})
		}
		// 当前标签的元信息（大小 / 架构 / 更新时间）；标签列表不可用时仍可拉 latest。
		if tg, ok := dockerFindTag(d.tags, d.tag); ok {
			var meta []string
			if tg.Size > 0 {
				meta = append(meta, ghx.HumanSize(tg.Size))
			}
			if len(tg.Archs) > 0 {
				meta = append(meta, strings.Join(tg.Archs, ", "))
			}
			if len(tg.LastUpdated) >= 10 {
				meta = append(meta, tr("docker.tag.updated", tg.LastUpdated[:10]))
			}
			if len(meta) > 0 {
				ant.Paragraph(strings.Join(meta, " · "), ant.TextSecondary())
			}
		}
		ref := img.CanonicalRef(d.tag)
		ant.Paragraph(tr("docker.selected_ref", ref), ant.TextStrong())

		ready := d.env.Ready() && !d.jobRunning
		if !d.env.Ready() {
			ant.Alert(tr("docker.need_env"), ant.AlertType(ant.StatusWarning))
		}
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("docker.pull"), ant.Primary(), ant.Disabled(!ready), ant.ButtonIcon(ant.Download), ant.OnClick(a.dockerPull))
			ant.Button(tr("docker.pull_tol"), ant.Disabled(!ready), ant.OnClick(a.dockerPullTol))
		})
		ant.Paragraph(tr("docker.pull_hint"), ant.TextSecondary())

		// 重命名（docker tag + docker rmi 旧标签）
		ant.Paragraph(tr("docker.rename.title"), ant.TextStrong())
		ant.TextInput(a.docker.rename,
			ant.Placeholder(tr("docker.rename.placeholder")),
			ant.AriaLabel(tr("docker.rename.aria")))
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("docker.rename.action"), ant.Disabled(!ready), ant.OnClick(a.dockerRename))
		})
		if d.renameErr != nil {
			ant.Alert(a.errText(d.renameErr), ant.AlertType(ant.StatusError))
		}
		ant.Paragraph(tr("docker.rename.hint"), ant.TextSecondary())

		if !dockerKindIsEnvJob(d.jobKind) && (d.jobStatus != "" || d.log != "") {
			a.dockerJobPanel(t, tr)
		}
	})
}

func dockerFindTag(tags []dockerx.Tag, name string) (dockerx.Tag, bool) {
	for _, t := range tags {
		if t.Name == name {
			return t, true
		}
	}
	return dockerx.Tag{}, false
}
