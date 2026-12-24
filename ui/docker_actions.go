//go:build !js

package ui

import (
	"context"
	"errors"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/dockerx"
)

// 测试注入点：默认都走真实环境 / 网络。各入口在页面生命周期内只读一次并在
// 后台 goroutine 执行；结果统一由 postUI 回到主线程写入状态。
var (
	dockerProbeFn         = platform.ProbeDockerEnv
	dockerRunFn           = platform.RunDocker
	dockerInstallWSLFn    = platform.DockerInstallWSL
	dockerInstallEngineFn = platform.DockerInstallEngine
	dockerStartDaemonFn   = platform.DockerStartDaemon
)

// refreshDockerOutputs 在语言切换后触发 Docker 页重建（错误 / 状态文案按新语言
// 重新渲染；命令日志是原始输出不翻译）。
func (a *App) refreshDockerOutputs() {
	if a.docker.rev != nil {
		a.docker.touch()
	}
}

// ensureDockerEnv 异步探测 Docker 环境。默认仅在尚未探测过时执行；force=true
// 用于「重新检测」与安装 / 启动后的状态刷新。探测在后台 goroutine，结果经
// postUI 写回；envGen 丢弃过期的探测结果。
func (a *App) ensureDockerEnv(force bool) {
	d := &a.docker
	if d.envChecking && !force {
		return
	}
	if d.envChecked && !force {
		return
	}
	d.envChecking = true
	d.envGen++
	gen := d.envGen
	// 首次进入页面时 ensureDockerEnv 由视图构建调用：把重绘请求排到主循环下一
	// 批，避免在构建过程中写信号；结果回来后的 touch 照常即时刷新。
	a.postUI(func() {
		if gen == d.envGen {
			d.touch()
		}
	})
	go func() {
		env := dockerProbeFn()
		a.postUI(func() {
			if gen != d.envGen {
				return
			}
			d.env = env
			d.envChecked = true
			d.envChecking = false
			d.touch()
		})
	}()
}

// dockerSearchSamples 是搜索框下方的热门镜像快捷入口（镜像名不是界面文案）。
var dockerSearchSamples = []string{"nginx", "redis", "postgres", "mysql", "node", "python", "alpine"}

// runDockerSearch 是搜索主入口（SearchInput 提交 / 热门镜像 / Ctrl+Enter）。
func (a *App) runDockerSearch() {
	d := &a.docker
	q := strings.TrimSpace(d.query.Peek())
	d.searchGen++
	gen := d.searchGen
	d.tagsGen++ // 使旧选中镜像的标签请求失效
	d.selected = -1
	d.tags = nil
	d.tagsErr = nil
	d.tagsFor = ""
	d.tagsLoading = false
	d.tag = ""
	d.renameErr = nil
	d.searching = false
	d.page = 0
	d.total = 0
	d.hasMore = false
	if q == "" {
		d.searchQuery = ""
		d.results = nil
		d.searchErr = i18n.E("err.docker.empty_query")
		d.touch()
		return
	}
	d.searchQuery = q
	d.results = nil
	d.searchErr = nil
	d.searching = true
	d.touch()
	go func() {
		page, err := dockerSearchFn(q, 1)
		a.postUI(func() {
			if gen != d.searchGen {
				return
			}
			d.searching = false
			if err != nil {
				d.searchErr = err
				d.results = nil
				d.total = 0
				d.page = 0
				d.hasMore = false
				d.touch()
				return
			}
			d.results = page.Items
			d.total = page.Total
			d.page = 1
			d.hasMore = len(page.Items) < page.Total
			d.touch()
		})
	}()
}

// dockerSearchMore 加载下一页搜索结果并追加（不重置当前选择 / 标签）。
func (a *App) dockerSearchMore() {
	d := &a.docker
	if d.searching || d.searchQuery == "" || !d.hasMore || d.page < 1 {
		return
	}
	d.searchGen++
	gen := d.searchGen
	d.searching = true
	d.searchErr = nil
	next := d.page + 1
	d.touch()
	go func() {
		page, err := dockerSearchFn(d.searchQuery, next)
		a.postUI(func() {
			if gen != d.searchGen {
				return
			}
			d.searching = false
			if err != nil {
				d.searchErr = err
				d.touch()
				return
			}
			if len(page.Items) == 0 {
				d.hasMore = false
				d.touch()
				return
			}
			d.results = append(d.results, page.Items...)
			d.page = next
			if page.Total > 0 {
				d.total = page.Total
			}
			d.hasMore = len(d.results) < d.total
			d.touch()
		})
	}()
}

// dockerSelectImage 选中一条搜索结果并异步拉取它的标签列表。默认标签 latest；
// 若返回的标签列表里没有 latest 则选第一个标签。
func (a *App) dockerSelectImage(idx int) {
	d := &a.docker
	if idx < 0 || idx >= len(d.results) {
		return
	}
	if d.selected == idx {
		return
	}
	d.selected = idx
	d.tag = "latest"
	d.tags = nil
	d.tagsErr = nil
	d.tagsLoading = true
	d.renameErr = nil
	d.rename.Set("")
	a.dockerStartTagsFetch()
}

func (a *App) dockerReloadTags() {
	d := &a.docker
	if d.selected < 0 || d.selected >= len(d.results) {
		return
	}
	a.dockerStartTagsFetch()
}

func (a *App) dockerStartTagsFetch() {
	d := &a.docker
	idx := d.selected
	if idx < 0 || idx >= len(d.results) {
		return
	}
	img := d.results[idx]
	d.tagsGen++
	gen := d.tagsGen
	d.tagsLoading = true
	d.tagsErr = nil
	d.tagsFor = img.Repository()
	d.touch()
	go func() {
		page, err := dockerTagsFn(img, 1)
		a.postUI(func() {
			if gen != d.tagsGen {
				return
			}
			d.tagsLoading = false
			if err != nil {
				d.tagsErr = err
				d.tags = nil
				d.touch()
				return
			}
			d.tags = page.Tags
			if len(page.Tags) > 0 && !dockerTagExists(page.Tags, d.tag) {
				d.tag = page.Tags[0].Name
			}
			d.touch()
		})
	}()
}

func dockerTagExists(tags []dockerx.Tag, name string) bool {
	for _, t := range tags {
		if t.Name == name {
			return true
		}
	}
	return false
}

func (a *App) dockerSelectTag(name string) {
	d := &a.docker
	if name == "" {
		return
	}
	d.tag = name
	d.renameErr = nil
	d.touch()
}

// dockerSelected 返回当前选中的镜像与标签（没有选中 / 标签为空时 ok=false）。
func (a *App) dockerSelected() (dockerx.Image, string, bool) {
	d := &a.docker
	if d.selected < 0 || d.selected >= len(d.results) {
		return dockerx.Image{}, "", false
	}
	tag := strings.TrimSpace(d.tag)
	if tag == "" {
		return dockerx.Image{}, "", false
	}
	return d.results[d.selected], tag, true
}

// dockerAppendLogNow 在主线程追加日志行并限制总量（保留最新内容）。超出时在
// 开头插入本地化的「已截断」提示（按当前界面语言）。
func (a *App) dockerAppendLogNow(gen int, text string) {
	d := &a.docker
	if gen != d.jobGen || text == "" {
		return
	}
	if d.log != "" {
		d.log += "\n"
	}
	d.log += text
	if len(d.log) > dockerLogMaxBytes {
		cut := len(d.log) - dockerLogMaxBytes
		if i := strings.IndexByte(d.log[cut:], '\n'); i >= 0 {
			cut += i + 1
		} else {
			cut = len(d.log)
		}
		d.log = a.t("docker.log_trimmed") + "\n" + d.log[cut:]
	}
	d.logSig.Set(d.log)
}

// dockerLogLine 是平台命令输出回调：后台 goroutine 即使带测试桩也只经 postUI
// 写入信号。
func (a *App) dockerLogLine(gen int, line string) {
	a.postUI(func() { a.dockerAppendLogNow(gen, line) })
}

func (a *App) dockerEmitCommand(gen int, command string) {
	a.postUI(func() { a.dockerAppendLogNow(gen, "$ "+command) })
}

// dockerBeginJob 初始化一次单飞作业：清空日志、递增代次、置运行态。
func (a *App) dockerBeginJob(kind string) int {
	d := &a.docker
	d.jobGen++
	gen := d.jobGen
	d.jobKind = kind
	d.jobRunning = true
	d.jobStatus = "running"
	d.jobErr = nil
	d.log = ""
	d.logSig.Set("")
	d.touch()
	return gen
}

// dockerFinishJob 由后台作业经 postUI 调用：按上下文取消 / 成功 / 失败落状态。
func (a *App) dockerFinishJob(gen int, err error) {
	a.postUI(func() {
		d := &a.docker
		if gen != d.jobGen {
			return
		}
		d.jobRunning = false
		d.jobCancel = nil
		switch {
		case err == nil:
			d.jobStatus = "success"
			d.jobErr = nil
			if d.jobKind == dockerJobRename {
				d.rename.Set("")
			}
		case errors.Is(err, context.Canceled):
			d.jobStatus = "canceled"
			d.jobErr = nil
		default:
			d.jobStatus = "failed"
			d.jobErr = err
		}
		d.touch()
	})
}

// dockerCancelJob 取消当前作业（安装 WSL 的提权进程不在界面提供取消）。
func (a *App) dockerCancelJob() {
	d := &a.docker
	if d.jobRunning && d.jobKind != dockerJobInstallWSL && d.jobCancel != nil {
		d.jobCancel()
	}
}

// dockerPull 是「拉取镜像」按钮：直接 docker pull <规范引用>。
func (a *App) dockerPull() { a.dockerStartPull(false) }

// dockerPullTol 是「TOL 加速拉取」：依次尝试内置镜像站的 <mirror>/<repo>:<tag>，
// 首个拉取成功的镜像站再 docker tag 回规范引用；全部失败时回退官方直连。
func (a *App) dockerPullTol() { a.dockerStartPull(true) }

func (a *App) dockerStartPull(tol bool) {
	d := &a.docker
	if d.jobRunning || !d.env.Ready() {
		return
	}
	img, tag, ok := a.dockerSelected()
	if !ok {
		return
	}
	kind := dockerJobPull
	if tol {
		kind = dockerJobTolPull
	}
	env := d.env
	gen := a.dockerBeginJob(kind)
	d.jobTarget = img.CanonicalRef(tag)
	ctx, cancel := context.WithCancel(context.Background())
	d.jobCancel = cancel
	d.touch()
	// 语言信号只能在主线程读；在启动后台 goroutine 前捕获，供测速日志用。
	lang := a.lang.Peek()
	go func() {
		err := a.runDockerPullJob(ctx, gen, env, img, tag, tol, lang)
		a.dockerFinishJob(gen, err)
	}()
}

func (a *App) runDockerPullJob(ctx context.Context, gen int, env platform.DockerEnv, img dockerx.Image, tag string, tol bool, lang i18n.Lang) error {
	run := func(args []string) (int, error) {
		a.dockerEmitCommand(gen, platform.DockerDisplayCommand(env, args))
		return dockerRunFn(ctx, env, args, func(line string) { a.dockerLogLine(gen, line) })
	}
	canonical := img.CanonicalRef(tag)
	if !tol {
		code, err := run([]string{"pull", canonical})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || code != 0 {
			return i18n.E("err.docker.pull_failed", canonical)
		}
		return nil
	}
	// TOL 加速前先并发实测各镜像站对当前镜像的层下载速度（manifest → 最大层
	// 的 256 KiB Range 样本）：按吞吐从快到慢拉取；测速失败的站保留在末尾兜底，
	// 每个站仍只在 docker pull 失败后换下一个，最后由官方直连兜底。
	probes := dockerMirrorSpeedsFn(ctx, img, tag)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	speeds := orderDockerMirrorSpeeds(dockerx.Mirrors(), probes)
	a.logDockerMirrorSpeeds(gen, speeds, lang)
	for _, speed := range speeds {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		host := speed.Host
		mirrorRef := img.MirrorRef(host, tag)
		code, err := run([]string{"pull", mirrorRef})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || code != 0 {
			continue
		}
		if mirrorRef != canonical {
			code, err = run([]string{"tag", mirrorRef, canonical})
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil || code != 0 {
				return i18n.E("err.docker.tag_failed", mirrorRef, canonical)
			}
		}
		return nil
	}
	// 镜像站全部失败：回退官方直连（与「拉取镜像」相同的命令）。
	code, err := run([]string{"pull", canonical})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || code != 0 {
		return i18n.E("err.docker.pull_all_failed", canonical)
	}
	return nil
}

// dockerRename 把当前选中的镜像标签重命名为输入的目标引用：
// docker tag <source> <target> → docker rmi <source>。
func (a *App) dockerRename() {
	d := &a.docker
	if d.jobRunning || !d.env.Ready() {
		return
	}
	img, tag, ok := a.dockerSelected()
	if !ok {
		return
	}
	target, err := dockerx.NormalizeRef(d.rename.Peek())
	if err != nil {
		d.renameErr = err
		d.touch()
		return
	}
	source := img.CanonicalRef(tag)
	if target == source {
		d.renameErr = i18n.E("err.docker.same_ref")
		d.touch()
		return
	}
	d.renameErr = nil
	env := d.env
	gen := a.dockerBeginJob(dockerJobRename)
	d.jobTarget = source + " → " + target
	ctx, cancel := context.WithCancel(context.Background())
	d.jobCancel = cancel
	d.touch()
	go func() {
		err := a.runDockerRenameJob(ctx, gen, env, source, target)
		a.dockerFinishJob(gen, err)
	}()
}

func (a *App) runDockerRenameJob(ctx context.Context, gen int, env platform.DockerEnv, source, target string) error {
	run := func(args []string) (int, error) {
		a.dockerEmitCommand(gen, platform.DockerDisplayCommand(env, args))
		return dockerRunFn(ctx, env, args, func(line string) { a.dockerLogLine(gen, line) })
	}
	code, err := run([]string{"tag", source, target})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || code != 0 {
		return i18n.E("err.docker.rename_failed", source, target)
	}
	code, err = run([]string{"rmi", source})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || code != 0 {
		return i18n.E("err.docker.rename_rmi_failed", source, target)
	}
	return nil
}

// dockerInstallWSL 一键安装 WSL（并安装 Ubuntu-24.04 发行版，提权 UAC）。
func (a *App) dockerInstallWSL() {
	d := &a.docker
	if d.jobRunning {
		return
	}
	gen := a.dockerBeginJob(dockerJobInstallWSL)
	d.jobTarget = platform.DefaultWSLDistro
	ctx, cancel := context.WithCancel(context.Background())
	d.jobCancel = cancel
	d.touch()
	a.dockerAppendLogNow(gen, "$ wsl.exe --install -d "+platform.DefaultWSLDistro+" --no-launch")
	a.dockerAppendLogNow(gen, a.t("docker.installwsl.note"))
	go func() {
		code, err := dockerInstallWSLFn(ctx, platform.DefaultWSLDistro, func(line string) { a.dockerLogLine(gen, line) })
		if ctx.Err() != nil {
			a.dockerFinishJob(gen, ctx.Err())
			return
		}
		if err != nil || code != 0 {
			a.dockerFinishJob(gen, i18n.E("err.docker.wsl_install_failed"))
			return
		}
		env := dockerProbeFn()
		if ctx.Err() != nil {
			a.dockerFinishJob(gen, ctx.Err())
			return
		}
		a.postUI(func() {
			if gen != d.jobGen {
				return
			}
			a.applyDockerEnv(env)
		})
		// wsl --install 通常需要重启后才生效：命令退出 0 但发行版仍不可用时不能报成功。
		if !env.WSLInstalled || env.WSLDistro == "" {
			a.dockerFinishJob(gen, i18n.E("err.docker.wsl_install_not_ready"))
			return
		}
		a.dockerFinishJob(gen, nil)
	}()
}

// dockerInstallEngine 一键在 WSL 发行版里安装 Docker Engine 并尝试启动，完成后
// 重新探测环境；命令结束但环境仍未就绪时按失败提示（请稍候重新检测）。
func (a *App) dockerInstallEngine() {
	d := &a.docker
	if d.jobRunning || d.env.WSLDistro == "" {
		return
	}
	env := d.env
	gen := a.dockerBeginJob(dockerJobInstallEngine)
	d.jobTarget = env.WSLDistro
	ctx, cancel := context.WithCancel(context.Background())
	d.jobCancel = cancel
	d.touch()
	a.dockerAppendLogNow(gen, "$ "+platform.DockerInstallEngineDisplayCommand(env))
	go func() {
		code, err := dockerInstallEngineFn(ctx, env, func(line string) { a.dockerLogLine(gen, line) })
		if ctx.Err() != nil {
			a.dockerFinishJob(gen, ctx.Err())
			return
		}
		env2 := dockerProbeFn()
		if ctx.Err() != nil {
			a.dockerFinishJob(gen, ctx.Err())
			return
		}
		a.postUI(func() {
			if gen != d.jobGen {
				return
			}
			a.applyDockerEnv(env2)
		})
		if err != nil || code != 0 {
			a.dockerFinishJob(gen, i18n.E("err.docker.install_failed"))
			return
		}
		if !env2.Ready() {
			a.dockerFinishJob(gen, i18n.E("err.docker.install_not_ready"))
			return
		}
		a.dockerFinishJob(gen, nil)
	}()
}

// dockerStartDaemon 尝试在 WSL 里启动 Docker 守护进程并重新探测。
func (a *App) dockerStartDaemon() {
	d := &a.docker
	if d.jobRunning || d.env.WSLDistro == "" || !d.env.DockerInstalled {
		return
	}
	env := d.env
	gen := a.dockerBeginJob(dockerJobStartDaemon)
	d.jobTarget = env.WSLDistro
	ctx, cancel := context.WithCancel(context.Background())
	d.jobCancel = cancel
	d.touch()
	a.dockerAppendLogNow(gen, "$ "+platform.DockerStartDaemonDisplayCommand(env))
	go func() {
		code, err := dockerStartDaemonFn(ctx, env, func(line string) { a.dockerLogLine(gen, line) })
		if ctx.Err() != nil {
			a.dockerFinishJob(gen, ctx.Err())
			return
		}
		env2 := dockerProbeFn()
		if ctx.Err() != nil {
			a.dockerFinishJob(gen, ctx.Err())
			return
		}
		a.postUI(func() {
			if gen != d.jobGen {
				return
			}
			a.applyDockerEnv(env2)
		})
		if err != nil || code != 0 {
			a.dockerFinishJob(gen, i18n.E("err.docker.daemon_start_failed"))
			return
		}
		if !env2.DaemonRunning {
			a.dockerFinishJob(gen, i18n.E("err.docker.daemon_start_failed"))
			return
		}
		a.dockerFinishJob(gen, nil)
	}()
}

// applyDockerEnv 在主线程应用一次新的环境探测结果并作废旧的显式探测。
func (a *App) applyDockerEnv(env platform.DockerEnv) {
	d := &a.docker
	d.envGen++
	d.env = env
	d.envChecked = true
	d.envChecking = false
	d.touch()
}
