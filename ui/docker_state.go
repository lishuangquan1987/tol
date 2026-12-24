package ui

import (
	"context"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/dockerx"
)

const (
	dockerSearchPageSize = 15
	dockerTagsPageSize   = 30
	// dockerLogMaxBytes 限制命令输出保留量：超出后保留最新的输出并在开头注明已截断。
	dockerLogMaxBytes = 192 << 10
)

// Docker 页的异步作业类型（jobKind）。
const (
	dockerJobPull          = "pull"
	dockerJobTolPull       = "tolpull"
	dockerJobRename        = "rename"
	dockerJobInstallWSL    = "installwsl"
	dockerJobInstallEngine = "installengine"
	dockerJobStartDaemon   = "startdaemon"
)

// dockerState 是 Docker 镜像页的全部界面状态（仅主线程读写；后台 goroutine 只
// 通过 postUI 回调写信号）。rev 驱动搜索 / 环境 / 作业状态的动态区域重建；
// logSig 只驱动命令输出区域（拉取日志刷新频繁，避免整页重绘）。
type dockerState struct {
	rev    *mgo.Signal[int]
	query  *mgo.Signal[string]
	rename *mgo.Signal[string]
	logSig *mgo.Signal[string]

	results     []dockerx.Image
	searchQuery string
	page        int
	total       int
	hasMore     bool
	searching   bool
	searchErr   error
	searchGen   int

	selected    int
	tags        []dockerx.Tag
	tagsFor     string
	tagsLoading bool
	tagsErr     error
	tagsGen     int
	tag         string

	env         platform.DockerEnv
	envChecked  bool
	envChecking bool
	envGen      int

	jobRunning bool
	jobKind    string
	jobTarget  string
	jobGen     int
	jobCancel  context.CancelFunc
	jobStatus  string // "" | "running" | "success" | "failed" | "canceled"
	jobErr     error
	log        string

	renameErr error
}

func newDockerState() dockerState {
	return dockerState{
		rev:      mgo.NewSignal(0),
		query:    mgo.NewSignal(""),
		rename:   mgo.NewSignal(""),
		logSig:   mgo.NewSignal(""),
		selected: -1,
	}
}

func (d *dockerState) touch() {
	if d.rev != nil {
		d.rev.Set(d.rev.Peek() + 1)
	}
}
