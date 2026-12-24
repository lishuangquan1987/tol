// Package ui 是 TOL 的界面层：基于 MyGo v1.x 的保留模式 + 信号模型，
// 控件来自 mygo-antdesign v2。这里只做展示与交互，所有解析逻辑在 internal/tools。
package ui

import (
	"context"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	mygo "github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/egoist/mygo/ui/editor"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/registry"
	"github.com/lishuangquan1987/tol/internal/tools/barcodex"
	"github.com/lishuangquan1987/tol/internal/tools/certx"
	"github.com/lishuangquan1987/tol/internal/tools/detect"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
	"github.com/lishuangquan1987/tol/internal/tools/idgen"
	"github.com/lishuangquan1987/tol/internal/tools/jwtx"
	"github.com/lishuangquan1987/tol/internal/tools/netx"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
	"github.com/lishuangquan1987/tol/internal/tools/vaultx"
)

// pageHome 是「总览 · 粘贴即识别」页的 ID；其它页 ID 与 registry 中一致。
const pageHome = "home"

// pageSettings 是桌面端设置页（全局快捷键 / 托盘）的 ID。
const pageSettings = "settings"

// lastToolKey 记住上次使用的工具页，下次启动（无深链接时）直接回到它。
// 偏好名避开 tool.* 前缀：i18n 的 key 扫描会把该前缀的字符串当成文案 key。
const lastToolKey = "page.last"

// historyItem 是一条本次会话内的处理记录。
type historyItem struct {
	ToolID  string
	Preview string
	Text    string // 输入原文（截断保存），用于点击“重新打开”时恢复
	At      time.Time
}

// App 持有全部跨页状态。MyGo v2 的视图只运行一次，可变状态都放在信号里。
type App struct {
	Version string

	dark         *mgo.Signal[bool]
	compact      *mgo.Signal[bool]
	lang         *mgo.Signal[i18n.Lang]
	themeRev     *mgo.Signal[int]
	selected     *mgo.Signal[string]
	scroll       *mgo.ScrollState
	pal          *command.State
	editors      map[*mgo.Signal[string]]*editor.State // 带行号输入编辑器的状态缓存，仅 UI 线程读写
	viewers      map[string]*editor.State              // 只读结果视图的状态缓存，仅 UI 线程读写
	tabs         map[string]*mgo.Signal[int]           // 结果区 tab 选中下标缓存，仅 UI 线程读写
	diffVS       *editor.DiffState                     // 文本对比页的左右对齐 diff 视图状态，仅 UI 线程读写
	historyRev   *mgo.Signal[int]
	history      []historyItem // 只在 UI 线程读写；变更后 bump historyRev
	favRev       *mgo.Signal[int]
	recentRev    *mgo.Signal[int]
	favTools     []string        // 收藏的工具 ID（有序），仅 UI 线程读写
	recentTools  []string        // 最近打开的工具 ID（最新在前），仅 UI 线程读写
	navGroups    map[string]bool // 侧栏分组被用户显式展开 / 折叠的状态；未记录的分组只随当前工具自动展开，仅 UI 线程读写
	navGroupsRev *mgo.Signal[int]
	mobileNow    bool // 当前是否单栏布局（由窗口宽度决定，只在布局重建时更新）
	navOpen      *mgo.Signal[bool]

	// 桌面端主窗口（截图“贴到 TOL 窗口”时显示并聚焦）
	mainWin     *mygo.Window
	cloakedMain uintptr        // 截图期间被 DWM cloaking 隐藏的主窗口句柄（仅 Windows）
	shotOpen    bool           // 截图覆盖层是否已打开（只在 UI 线程读写）
	ocr         *ocrController // 钉图选字：Tesseract 安装 / 模型下载 / 状态（仅 Windows 桌面开放入口）

	// 桌面端设置：全局快捷键与托盘（Web 端不提供设置入口，信号仅用于共享页面编译）
	shotKeySig        *mgo.Signal[mgo.KeyShortcut]
	wakeKeySig        *mgo.Signal[mgo.KeyShortcut]
	shotKeyErr        *mgo.Signal[string]
	wakeKeyErr        *mgo.Signal[string]
	trayErr           *mgo.Signal[string]
	trayErrRaw        error // 托盘创建失败的原始错误，切语言后重译
	autostart         *mgo.Signal[bool]
	autostartErr      *mgo.Signal[string]
	autostartErrRaw   error
	settingsResetDone *mgo.Signal[bool]
	trayClose         *mgo.Signal[bool] // 关闭窗口时隐藏到托盘
	wakePaste         *mgo.Signal[bool] // 唤醒快捷键弹出窗口时自动识别剪贴板内容（桌面）
	lastCopyAt        time.Time         // 最近一次 TOL 自己写入剪贴板的时间，仅 UI 线程读写
	trayMin           *mgo.Signal[bool] // 最小化窗口时隐藏到托盘
	shotHideMain      *mgo.Signal[bool] // 截图时隐藏主窗口（微信默认隐藏；可关闭）
	tray              *mygo.Tray
	shotHotkeyAcc     string // 当前选择的截图快捷键（加速键写法），仅 UI 线程读写
	wakeHotkeyAcc     string
	appliedShotAcc    string // 当前实际注册成功的快捷键
	appliedWakeAcc    string
	shotKeyFail       string // 最近一次注册失败的原始错误，按语言本地化到 shotKeyErr
	wakeKeyFail       string
	recordingKeys     bool                // 快捷键录制中，暂时注销全局快捷键
	recordingSlot     *mgo.Signal[string] // 正在录制的快捷键行："shot" / "wake"
	quitting          bool                // 正在退出，允许关闭主窗口

	homeIn              *mgo.Signal[string]
	homeRev             *mgo.Signal[int]
	homeAutoPaused      *mgo.Signal[bool]
	homeDropErr         *mgo.Signal[string]
	homeDropErrRaw      error
	homeDetect          detect.Result
	homeViewList        []homeView
	homeAnalyzed        bool
	homeHistoryQuery    *mgo.Signal[string]
	homeHistoryClearAsk *mgo.Signal[bool]

	// JSON 工作台
	jsonIn          *mgo.Signal[string]
	jsonOut         *mgo.Signal[string]
	jsonErr         *mgo.Signal[string]
	jsonJQ          *mgo.Signal[string]
	jsonIndent      *mgo.Signal[int]
	jsonSort        *mgo.Signal[bool]
	jsonEscapeASCII *mgo.Signal[bool]
	jsonInB         *mgo.Signal[string]
	jsonMode        *mgo.Signal[int]    // 模式分段：0 格式化 / 1 压缩 / 2 校验 / 3 更多
	jsonMore        *mgo.Signal[string] // 「更多」下拉当前操作（go / ts / stream_* / ndjson / struct_diff / schema）
	jsonOpAll       *mgo.Signal[string] // 手机端全量操作下拉当前项
	jsonAutoPaused  *mgo.Signal[bool]
	jsonErrCtx      *mgo.Signal[*jsonErrorContext]
	timeAutoPaused  *mgo.Signal[bool]

	// 转义与编解码
	escIn         *mgo.Signal[string]
	escOut        *mgo.Signal[string]
	escErr        *mgo.Signal[string]
	escURLComp    *mgo.Signal[bool]
	escB64URL     *mgo.Signal[bool]
	escSmart      *mgo.Signal[*escapeSmartState]
	escAutoPaused *mgo.Signal[bool]
	escRev        *mgo.Signal[int]    // 操作 / 清空后递增，让智能建议刷新去重状态
	escMode       *mgo.Signal[int]    // 桌面端模式分段：0 去转义 / 1 Base64 编码 / 2 Base64 解码 / 3 更多
	escMore       *mgo.Signal[string] // 桌面端「更多」下拉当前操作（URL / JSON / Hex / Base32 / HTML / 乱码 / GBK）
	escOpAll      *mgo.Signal[string] // 手机端全量操作下拉当前项

	// URL query 参数表
	escQueryIn *mgo.Signal[string]
	queryRev   *mgo.Signal[int]
	queryOut   *mgo.Signal[string]
	queryBase  string     // 不含 query 的 URL 前缀（含 #fragment），仅 UI 线程读写
	queryRows  []queryRow // 当前参数行，仅 UI 线程读写

	// 格式转换
	convIn         *mgo.Signal[string]
	convOut        *mgo.Signal[string]
	convErr        *mgo.Signal[string]
	convOp         *mgo.Signal[string]
	convMode       *mgo.Signal[int]    // 方向分段：0 JSON→YAML / 1 YAML→JSON / 2 CSV→JSON / 3 更多
	convMore       *mgo.Signal[string] // 「更多」下拉当前方向
	convOpAll      *mgo.Signal[string] // 手机端全量下拉当前方向
	convAutoPaused *mgo.Signal[bool]

	// 命名风格
	nameIn         *mgo.Signal[string]
	nameOut        *mgo.Signal[string]
	nameErr        *mgo.Signal[string]
	nameResults    *mgo.Signal[*[]namingResult]
	nameAutoPaused *mgo.Signal[bool]

	// URL 解析与 CIDR
	urlIn          *mgo.Signal[string]
	urlOut         *mgo.Signal[string]
	urlErr         *mgo.Signal[string]
	urlResult      *mgo.Signal[*netx.URLParts]
	urlAutoPaused  *mgo.Signal[bool]
	cidrIn         *mgo.Signal[string]
	cidrOut        *mgo.Signal[string]
	cidrErr        *mgo.Signal[string]
	cidrInfo       *mgo.Signal[*netx.CIDRInfo]
	cidrAutoPaused *mgo.Signal[bool]

	// 二维码
	qrIn            *mgo.Signal[string]
	qrOut           *mgo.Signal[string]
	qrErr           *mgo.Signal[string]
	qrErrRaw        error // 仅 UI 线程读写，语言切换后据此重译主二维码 / 模板 / 批量 / 保存错误
	qrAutoPaused    *mgo.Signal[bool]
	qrLevel         *mgo.Signal[int]
	qrDark          *mgo.Signal[string]
	qrLight         *mgo.Signal[string]
	qrTplName       *mgo.Signal[string]
	qrHidden        *mgo.Signal[bool]
	qrSSID          *mgo.Signal[string]
	qrPass          *mgo.Signal[string]
	qrAuth          *mgo.Signal[string]
	qrName          *mgo.Signal[string]
	qrOrg           *mgo.Signal[string]
	qrTitle         *mgo.Signal[string]
	qrPhone         *mgo.Signal[string]
	qrEmail         *mgo.Signal[string]
	qrAddr          *mgo.Signal[string]
	qrURL           *mgo.Signal[string]
	qrNote          *mgo.Signal[string]
	qrNumber        *mgo.Signal[string]
	qrMsg           *mgo.Signal[string]
	qrLat           *mgo.Signal[string]
	qrLng           *mgo.Signal[string]
	qrLogo          []byte // 仅 UI 线程读写
	qrLogoN         int
	qrPNG           []byte
	qrPNGFor        string
	qrPNGN          int
	qrPNGErr        *mgo.Signal[string]
	qrPNGErrRaw     error // 仅 UI 线程读写，语言切换后据此重译 PNG 编码错误
	qrPNGSig        *mgo.Signal[int]
	qrSave          *mgo.Signal[string]
	qrDecB64        *mgo.Signal[string]
	qrDecOut        *mgo.Signal[string]
	qrDecErr        *mgo.Signal[string]
	qrDecAutoPaused *mgo.Signal[bool]

	// JWT
	jwtIn         *mgo.Signal[string]
	jwtSecret     *mgo.Signal[string]
	jwtOut        *mgo.Signal[string]
	jwtErr        *mgo.Signal[string]
	jwtDecoded    *mgo.Signal[*jwtx.Token]
	jwtSigState   *mgo.Signal[string]
	jwtMode       *mgo.Signal[string]
	jwtAutoPaused *mgo.Signal[bool]
	jwtAlg        *mgo.Signal[int]
	jwtVerifyAlg  *mgo.Signal[int]
	jwtClaims     *mgo.Signal[string]
	jwtPriv       *mgo.Signal[string]
	jwtSignOut    *mgo.Signal[string]
	jwtSignErr    *mgo.Signal[string]
	jwtKeyOut     *mgo.Signal[string]
	jwtSignErrRaw error // 仅 UI 线程读写，语言切换后据此重译本条错误
	jwtSub        *mgo.Signal[string]
	jwtIss        *mgo.Signal[string]
	jwtAud        *mgo.Signal[string]
	jwtJti        *mgo.Signal[string]
	jwtTTL        *mgo.Signal[string]
	jwtExtra      *mgo.Signal[string]
	jwtStatus     *mgo.Signal[string]

	// 时间
	timeIn      *mgo.Signal[string]
	timeOut     *mgo.Signal[string]
	snowIn      *mgo.Signal[string]
	snowOut     *mgo.Signal[string]
	cronIn      *mgo.Signal[string]
	cronOut     *mgo.Signal[string]
	cronErr     *mgo.Signal[string]
	dateA       *mgo.Signal[string]
	dateB       *mgo.Signal[string]
	dateOffset  *mgo.Signal[string]
	dateOut     *mgo.Signal[string]
	dateErr     *mgo.Signal[string]
	timeZone    *mgo.Signal[int]
	timeZoneOut *mgo.Signal[string]
	timeZonesOn *mgo.Signal[bool]

	// 哈希与生成
	hashIn         *mgo.Signal[string]
	hashOut        *mgo.Signal[string]
	hashItems      []hashx.Item // 结构化哈希结果（每算法一行，单独复制）
	hashRev        *mgo.Signal[int]
	hashAutoPaused *mgo.Signal[bool]
	pwLen          *mgo.Signal[float64]
	pwUpper        *mgo.Signal[bool]
	pwLower        *mgo.Signal[bool]
	pwDigit        *mgo.Signal[bool]
	pwSym          *mgo.Signal[bool]
	pwNoAmb        *mgo.Signal[bool]
	pwOut          *mgo.Signal[string]
	pwScore        *mgo.Signal[string] // 强度文案 key
	pwErr          *mgo.Signal[string]
	pwErrRaw       error // 仅 UI 线程读写，语言切换后据此重译密码生成错误

	// MD5 反查
	crackIn       *mgo.Signal[string]
	crackDict     *mgo.Signal[bool]
	crackDigits   *mgo.Signal[bool]
	crackLower    *mgo.Signal[bool]
	crackAlnum    *mgo.Signal[bool]
	crackOut      *mgo.Signal[string]
	crackErr      *mgo.Signal[string]
	crackErrRaw   error // 仅 UI 线程读写，语言切换后据此重译反查错误
	crackRunning  *mgo.Signal[bool]
	crackAborting *mgo.Signal[bool]    // 已请求取消、等待在途回调结束（期间仍保持 busy 态）
	crackGen      int                  // 反查代次：输入变化 / 清空 / 新查询使旧回调失效
	crackStatus   string               // 结构化反查状态（命中 / 未命中 / 预算 / 在线 / 错误），按当前语言渲染
	crackPlain    string               // 本地命中的明文（crackStatus == crackStateFound 时有效）
	crackOnline   []platform.MD5Result // 在线渠道命中结果（结构化保存）
	crackBusy     bool                 // 单飞守卫：旧 goroutine 未结束时不允许叠加新反查
	crackCancel   context.CancelFunc   // 取消当前本地反查（输入变化 / 清空 / 新查询）

	// md5decrypt.net 免费 API key（设置页录入，桌面偏好存储）
	md5decryptKey *mgo.Signal[string]

	// GitHub 加速
	ghIn           *mgo.Signal[string]
	ghPrefix       *mgo.Signal[string]
	ghKindOut      *mgo.Signal[string]
	ghMirrorsOut   *mgo.Signal[string]
	ghGitOut       *mgo.Signal[string]
	ghErr          *mgo.Signal[string]
	ghErrRaw       error // 仅 UI 线程读写，语言切换后据此重译
	ghSpeedOut     *mgo.Signal[string]
	ghSpeedErr     *mgo.Signal[string]
	ghHostsOut     *mgo.Signal[string]
	ghHostsErr     *mgo.Signal[string]
	ghRunning      *mgo.Signal[bool]
	ghSpeedRunning *mgo.Signal[bool] // 测速进行中（与 hosts 拉取相互独立，避免跨卡片误报 / 静默无响应）
	ghHostsRunning *mgo.Signal[bool] // hosts 拉取进行中
	ghSpeedReady   bool              // 测速已得出结构化结果（可在语言切换后重译）
	ghSpeedResults []ghSpeedResult   // 测速结果（按延迟排序）
	ghSpeedErrRaw  error             // 测速原始错误（全失败），语言切换后据此重译
	ghHostsReady   bool              // hosts 已拉取成功（保留来源 + 行，按当前语言重建输出）
	ghHostsSource  string
	ghHostsLines   []string
	ghHostsErrRaw  error // hosts 拉取原始错误，语言切换后据此重译

	// GitHub 浏览（搜索结果树：仓库节点折叠展开 release，release 节点折叠展开附件）
	ghQuery          *mgo.Signal[string]
	ghTree           []ghRepoNode
	ghTreeRev        *mgo.Signal[int]
	ghPage           int               // 当前页码（从 1 起）
	ghQueryText      string            // 当前搜索关键字（翻页复用）
	ghHasMore        bool              // 上一页结果满页说明可能还有下一页
	ghSearchGen      int               // 搜索代次：新查询 / 清空后丢弃过期响应
	ghTreeGen        int               // 全局结果树代次：新搜索 / 翻页替换树时递增，丢弃旧树的 Releases 回调
	ghDownloads      map[string]string // 下载状态，键 repoIdx/tag/assetName → running:<pct> / done:<path> / failed
	ghRelOpen        map[string]bool   // release 折叠展开状态，键 ni/ri
	ghDlRev          *mgo.Signal[int]
	ghDlCancel       context.CancelFunc  // 进行中附件下载的取消函数，仅 UI 线程读写
	ghBrowseMsg      *mgo.Signal[string] // 浏览区状态（搜索中 / 下载中）
	ghBrowseErr      *mgo.Signal[string]
	ghBrowseErrR     error  // 仅 UI 线程读写，语言切换后据此重译
	ghBrowseMsgKey   string // 浏览区进度提示的文案 key（如 "gh.searching"），仅 UI 线程读写
	ghDownloadGen    int    // 附件下载代次：新搜索 / 翻页 / 展开使旧进度与完成回调失效
	ghDlBusyNotified bool   // 是否正显示「已有下载进行中」提示
	ghProbes         []ghx.MirrorProbe
	ghDownloading    bool
	ghAvatars        map[string]mgo.ImageSource // 头像 URL → 已解码位图（会话缓存）
	ghAvatarTried    map[string]bool            // 已请求过（含加载中 / 失败负缓存）
	ghAvatarMu       sync.Mutex

	// Docker 镜像（桌面专属：Windows 在 WSL 内执行 docker，Linux/macOS 用本机 docker）
	docker dockerState

	// 网络扫描（桌面专属：原生 ICMP / 系统 ping + TCP 拨号，Web 端降级说明）
	netscan netscanState

	// 密码箱（桌面专属：全局加密文件 + 主口令）
	vaultUnlocked     bool           // 本次会话已解锁（主口令校验通过）
	vaultPass         string         // 主口令（仅内存，永不落盘）
	vaultEntries      []vaultx.Entry // 解锁后的全部条目
	vaultRev          *mgo.Signal[int]
	vaultUiRev        *mgo.Signal[int]
	vaultErr          *mgo.Signal[string]
	vaultErrRaw       error
	vaultPassIn       *mgo.Signal[string] // 解锁口令输入
	vaultNewPass      *mgo.Signal[string] // 首次创建口令
	vaultNewPass2     *mgo.Signal[string] // 首次创建口令确认
	vaultSearch       *mgo.Signal[string] // 条目搜索关键字
	vaultRevealed     map[string]bool     // 条目密码明文显示状态
	vaultFormOpen     *mgo.Signal[bool]   // 新增 / 编辑表单开关
	vaultEditID       string              // 正在编辑的条目 ID（空 = 新增）
	vaultDeleteID     string              // 待确认删除的条目 ID（空 = 无）
	vaultFTitle       *mgo.Signal[string]
	vaultFUser        *mgo.Signal[string]
	vaultFPass        *mgo.Signal[string]
	vaultFURL         *mgo.Signal[string]
	vaultFNote        *mgo.Signal[string]
	vaultFormErr      *mgo.Signal[string]
	vaultFormErrR     error
	vaultImportOpen   *mgo.Signal[bool]   // 导入卡片开关
	vaultImportSrc    *mgo.Signal[int]    // 导入来源（ToggleGroup 下标，见 vault_actions.go）
	vaultImportPass   *mgo.Signal[string] // TOL 备份文件的主口令
	vaultImportName   string              // 已选导入文件名（仅 UI 线程读写）
	vaultImportData   []byte              // 已选导入文件内容（仅 UI 线程读写）
	vaultImportErrRaw error               // 导入卡片内的原始错误，按语言渲染
	vaultNotices      []vaultNotice       // 绿色提示（导入汇总 / 备份路径），仅 UI 线程读写

	// 正则
	rePattern    *mgo.Signal[string]
	reInput      *mgo.Signal[string]
	reRepl       *mgo.Signal[string]
	reOut        *mgo.Signal[string]
	reErr        *mgo.Signal[string]
	reCode       *mgo.Signal[string]
	rePCRE       *mgo.Signal[bool]
	reIgnoreCase *mgo.Signal[bool]
	reMultiline  *mgo.Signal[bool]
	reDotAll     *mgo.Signal[bool]
	reView       *mgo.Signal[*regexViewState]
	rePick       *mgo.Signal[int]
	reCodeSnap   regexCodeSnapshot // 生成代码时的输入 / 选项快照，变化后旧代码失效

	// 文本对比
	diffA           *mgo.Signal[string]
	diffB           *mgo.Signal[string]
	diffOut         *mgo.Signal[string]
	diffUni         *mgo.Signal[string]
	diffSum         *mgo.Signal[string]
	diffWord        *mgo.Signal[string]
	diffIgnoreSpace *mgo.Signal[bool]
	diffIgnoreCase  *mgo.Signal[bool]
	diffView        *mgo.Signal[*diffViewState]
	diffAutoPaused  *mgo.Signal[bool]

	// 流水线
	recipeIn         *mgo.Signal[string]
	recipeRev        *mgo.Signal[int]
	recipeErr        *mgo.Signal[string] // 仅存 i18n key
	recipeErrArgs    []any
	recipeShare      *mgo.Signal[string]
	recipeSummary    *mgo.Signal[string]
	recipeAutoPaused *mgo.Signal[bool]
	recipeSteps      []recipeStepState
	recipeResults    []recipe.Result
	recipeFailStep   int
	recipeStepTotal  int
	recipeElapsedMs  int64

	// Mock 假数据
	mockCount  *mgo.Signal[string]
	mockSeed   *mgo.Signal[string]
	mockLocale *mgo.Signal[int]
	mockFormat *mgo.Signal[int]
	mockOut    *mgo.Signal[string]
	mockErr    *mgo.Signal[string]
	mockMeta   *mgo.Signal[string]
	mockRan    bool

	// Compose ↔ docker run
	compIn         *mgo.Signal[string]
	compOut        *mgo.Signal[string]
	compErr        *mgo.Signal[string]
	compDir        *mgo.Signal[string]
	compAutoPaused *mgo.Signal[bool]
	lastCompOp     string

	// 单位换算
	unitCat        *mgo.Signal[int]
	unitFrom       *mgo.Signal[int]
	unitValue      *mgo.Signal[string]
	unitOut        *mgo.Signal[string]
	unitErr        *mgo.Signal[string]
	unitRows       *mgo.Signal[*[]unitRow]
	unitSource     *mgo.Signal[string]
	unitAutoPaused *mgo.Signal[bool]

	// 颜色转换
	colorIn         *mgo.Signal[string]
	colorOut        *mgo.Signal[string]
	colorErr        *mgo.Signal[string]
	colorRows       *mgo.Signal[*[]colorRow]
	colorContrasts  *mgo.Signal[*[]colorContrastRow]
	colorAutoPaused *mgo.Signal[bool]

	// 图片处理
	imgInfo       *mgo.Signal[string]
	imgResInfo    *mgo.Signal[string]
	imgMsg        *mgo.Signal[string]
	imgErr        *mgo.Signal[string]
	imgErrRaw     error
	imgFmt        *mgo.Signal[int]
	imgQuality    *mgo.Signal[string]
	imgMaxW       *mgo.Signal[string]
	imgMaxH       *mgo.Signal[string]
	imgAutoPaused *mgo.Signal[bool]
	imgRev        *mgo.Signal[int]
	imgBytes      []byte
	imgName       string
	imgResult     []byte
	imgResName    string
	imgOrigFmt    string
	imgOrigW      int
	imgOrigH      int
	imgOrigBytes  int
	imgResFmt     string
	imgResFav     bool
	imgResW       int
	imgResH       int

	// diff 保护提示
	diffNote *mgo.Signal[string]

	// 桌面截图
	shotErr    *mgo.Signal[string]
	shotMsg    *mgo.Signal[string]
	shotErrRaw error  // 最近一次截图失败 / 拖入错误原文，切语言后重译
	shotMsgKey string // 最近一次截图成功提示的文案 key，切语言后重译

	// ID 生成
	idKind      *mgo.Signal[string]
	idCount     *mgo.Signal[float64]
	idLength    *mgo.Signal[float64]
	idOut       *mgo.Signal[string]
	idErr       *mgo.Signal[string]
	idRows      *mgo.Signal[*[]string]
	idLowerULID *mgo.Signal[bool]

	// 条形码
	barcodeIn         *mgo.Signal[string]
	barcodeSym        *mgo.Signal[string]
	barcodeModule     *mgo.Signal[float64]
	barcodeHeight     *mgo.Signal[float64]
	barcodeOut        *mgo.Signal[string]
	barcodeErr        *mgo.Signal[string]
	barcodeErrRaw     error // 当前生效的条码错误（保存动作错误优先，其次生成期错误），仅 UI 线程读写、切语言据此重译
	barcodeGenErrRaw  error // 生成期错误（空输入 / SVG / PNG 预算或编码）；保存动作错误清除后重新成为生效错误
	barcodeSaveErrRaw error // 保存动作错误（SaveFile 失败），展示优先于生成期错误；保存成功 / 取消 / 重新生成后清除
	barcodeMeta       *mgo.Signal[string]
	barcodeAutoPaused *mgo.Signal[bool]
	barcodePNG        []byte
	barcodePNGSig     *mgo.Signal[int]
	barcodeMsg        *mgo.Signal[string]

	// 证书解析
	certIn         *mgo.Signal[string]
	certOut        *mgo.Signal[string]
	certErr        *mgo.Signal[string]
	certInfos      *mgo.Signal[*[]certx.CertInfo]
	certAutoPaused *mgo.Signal[bool]

	// 文本处理
	textIn          *mgo.Signal[string]
	textOut         *mgo.Signal[string]
	textFind        *mgo.Signal[string]
	textRepl        *mgo.Signal[string]
	textIgnoreCase  *mgo.Signal[bool]
	textOp          *mgo.Signal[string]
	textMode        *mgo.Signal[int]    // 操作分段：0 去空行 / 1 去重 / 2 转大写 / 3 更多
	textMore        *mgo.Signal[string] // 「更多」下拉当前操作
	textOpAll       *mgo.Signal[string] // 手机端全量下拉当前操作
	textReplaceOpen *mgo.Signal[bool]   // 手机端「查找与替换」面板是否展开
	textAutoPaused  *mgo.Signal[bool]

	// 进制转换
	baseIn         *mgo.Signal[string]
	baseFrom       *mgo.Signal[int]
	baseOut        *mgo.Signal[string]
	baseErr        *mgo.Signal[string]
	baseRows       *mgo.Signal[*[]baseRow]
	baseAutoPaused *mgo.Signal[bool]

	// HMAC 与 AES-256-GCM
	cryptoHmacMsg    *mgo.Signal[string]
	cryptoHmacKey    *mgo.Signal[string]
	cryptoHmacAlgo   *mgo.Signal[int]
	cryptoHmacOut    *mgo.Signal[string]
	cryptoHmacHex    *mgo.Signal[string]
	cryptoHmacB64    *mgo.Signal[string]
	cryptoHmacErr    *mgo.Signal[string]
	cryptoHmacPaused *mgo.Signal[bool]
	cryptoPass       *mgo.Signal[string]
	cryptoAesIn      *mgo.Signal[string]
	cryptoAesOut     *mgo.Signal[string]
	cryptoAesErr     *mgo.Signal[string]
	cryptoAesMode    *mgo.Signal[string]
	cryptoAesPaused  *mgo.Signal[bool]
	cryptoHmacErrRaw error // 仅 UI 线程读写，语言切换后据此重译 HMAC 错误
	cryptoAesErrRaw  error // 仅 UI 线程读写，语言切换后据此重译 AES 错误

	// 最近一次操作（语言切换后据此重算带文案的结果；只在 UI 线程读写）
	lastJSONOp        string
	jsonAutoGen       int
	timeAutoGen       int
	snowAutoGen       int
	cronAutoGen       int
	dateAutoGen       int
	diffAutoGen       int
	lastEscOp         string
	escAutoGen        int
	escPickGen        int
	escPickErrRaw     error
	queryAutoGen      int
	hashAutoGen       int
	pwAutoGen         int
	urlAutoGen        int
	cidrAutoGen       int
	convAutoGen       int
	textAutoGen       int
	jwtAutoGen        int
	cryptoHmacAutoGen int
	cryptoAesAutoGen  int
	certAutoGen       int
	nameAutoGen       int
	unitAutoGen       int
	baseAutoGen       int
	colorAutoGen      int
	compAutoGen       int
	qrAutoGen         int
	qrTplAutoGen      int
	qrDecAutoGen      int
	qrDecErrRaw       error
	barcodeAutoGen    int
	imgAutoGen        int
	mockAutoGen       int
	recipeAutoGen     int
	ghAutoGen         int
	homeAutoGen       int
	lastConvOp        string
	convOpChosen      bool
	lastRegex         string
	regexAutoGen      int
	lastJWT           string
	suppressHis       bool
}

// NewApp 构造应用状态。语言取自 MyGo 的应用 Locale（系统语言 / 上次选择）。
func NewApp(version string) *App {
	ant.SetLocale(antLocaleZh())
	if lang := i18n.Parse(mygo.App.Locale()); lang == i18n.En {
		ant.SetLocale(antLocaleEn())
	}
	vw := platform.ViewportWidth()
	darkInit, compactInit := false, false
	if v, ok := platform.StoreGet("theme"); ok && v == "dark" {
		darkInit = true
	}
	if v, ok := platform.StoreGet("density"); ok && v == "compact" {
		compactInit = true
	}
	trayCloseInit, trayMinInit := true, true
	if v, ok := platform.StoreGet("tray.close"); ok {
		trayCloseInit = v != "false"
	}
	if v, ok := platform.StoreGet("tray.min"); ok {
		trayMinInit = v != "false"
	}
	// 截图时隐藏主窗口：默认开启（微信式）；关闭后截图保留主窗口画面。
	shotHideMainInit := true
	if v, ok := platform.StoreGet("shot.hideMain"); ok {
		shotHideMainInit = v != "false"
	}
	autostartInit := false
	// 唤醒时自动识别剪贴板：默认开启（按一次热键就看到结果）；偏好为 "false" 时关闭。
	wakePasteInit := true
	if v, ok := platform.StoreGet("wake.paste"); ok {
		wakePasteInit = v != "false"
	}
	if v, ok := platform.StoreGet("autostart.enabled"); ok {
		autostartInit = v == "true"
	}
	md5KeyInit := ""
	if v, ok := platform.StoreGet("md5decrypt.key"); ok {
		md5KeyInit = v
	}
	// Web 端支持 ?tool=<id> 深链接直达工具页；带合法 ?recipe= 分享参数时默认打开 Recipe。
	initialID := pageHome
	if id := platform.URLParam("tool"); id != "" {
		if _, ok := registry.Get(id); ok {
			initialID = id
		}
	}
	if initialID == pageHome {
		if raw := platform.URLParam("recipe"); raw != "" {
			if _, err := recipe.Decode(raw); err == nil {
				initialID = "recipe"
			}
		}
	}
	// 没有深链接时回到上次使用的工具（DevToys / 系统应用的习惯）；首页 / 设置页不记。
	if initialID == pageHome {
		if last, ok := platform.StoreGet(lastToolKey); ok {
			if _, ok := registry.Get(last); ok {
				initialID = last
			}
		}
	}
	a := &App{
		Version:   version,
		mobileNow: vw > 0 && float32(vw) < mobileBreakpoint,
		ocr:       newOCRController(),

		dark:         mgo.NewSignal(darkInit),
		compact:      mgo.NewSignal(compactInit),
		lang:         mgo.NewSignal(i18n.Parse(mygo.App.Locale())),
		themeRev:     mgo.NewSignal(0),
		selected:     mgo.NewSignal(initialID),
		scroll:       mgo.NewScrollState(),
		pal:          command.NewState(),
		historyRev:   mgo.NewSignal(0),
		favRev:       mgo.NewSignal(0),
		recentRev:    mgo.NewSignal(0),
		navGroups:    loadNavGroups(),
		navGroupsRev: mgo.NewSignal(0),
		navOpen:      mgo.NewSignal(false),

		shotKeySig:        mgo.NewSignal(mgo.KeyShortcut{}),
		wakeKeySig:        mgo.NewSignal(mgo.KeyShortcut{}),
		shotKeyErr:        mgo.NewSignal(""),
		wakeKeyErr:        mgo.NewSignal(""),
		trayErr:           mgo.NewSignal(""),
		autostart:         mgo.NewSignal(autostartInit),
		autostartErr:      mgo.NewSignal(""),
		settingsResetDone: mgo.NewSignal(false),
		trayClose:         mgo.NewSignal(trayCloseInit),
		wakePaste:         mgo.NewSignal(wakePasteInit),
		trayMin:           mgo.NewSignal(trayMinInit),
		shotHideMain:      mgo.NewSignal(shotHideMainInit),

		homeIn:              mgo.NewSignal(""),
		homeRev:             mgo.NewSignal(0),
		homeAutoPaused:      mgo.NewSignal(false),
		homeDropErr:         mgo.NewSignal(""),
		homeDetect:          detect.Detect(""),
		homeAnalyzed:        true,
		homeHistoryQuery:    mgo.NewSignal(""),
		homeHistoryClearAsk: mgo.NewSignal(false),

		jsonIn:          mgo.NewSignal(""),
		jsonOut:         mgo.NewSignal(""),
		jsonErr:         mgo.NewSignal(""),
		jsonJQ:          mgo.NewSignal(""),
		jsonIndent:      mgo.NewSignal(0),
		jsonSort:        mgo.NewSignal(false),
		jsonEscapeASCII: mgo.NewSignal(false),
		jsonInB:         mgo.NewSignal(""),
		jsonMode:        mgo.NewSignal(0),
		jsonMore:        mgo.NewSignal("go"),
		jsonOpAll:       mgo.NewSignal("format"),
		jsonAutoPaused:  mgo.NewSignal(false),
		jsonErrCtx:      mgo.NewSignal[*jsonErrorContext](nil),
		timeAutoPaused:  mgo.NewSignal(false),

		escIn:         mgo.NewSignal(""),
		escOut:        mgo.NewSignal(""),
		escErr:        mgo.NewSignal(""),
		escURLComp:    mgo.NewSignal(false),
		escB64URL:     mgo.NewSignal(false),
		escSmart:      mgo.NewSignal(&escapeSmartState{}),
		escAutoPaused: mgo.NewSignal(false),
		escRev:        mgo.NewSignal(0),
		escMode:       mgo.NewSignal(0),
		escMore:       mgo.NewSignal("urlenc"),
		escOpAll:      mgo.NewSignal("unescape"),

		escQueryIn: mgo.NewSignal(""),
		queryRev:   mgo.NewSignal(0),
		queryOut:   mgo.NewSignal(""),

		convIn:         mgo.NewSignal(""),
		convOut:        mgo.NewSignal(""),
		convErr:        mgo.NewSignal(""),
		convOp:         mgo.NewSignal(""),
		convMode:       mgo.NewSignal(0),
		convMore:       mgo.NewSignal(convertMoreOps[0]),
		convOpAll:      mgo.NewSignal(convertPrimary[0]),
		convAutoPaused: mgo.NewSignal(false),

		nameIn:         mgo.NewSignal(""),
		nameOut:        mgo.NewSignal(""),
		nameErr:        mgo.NewSignal(""),
		nameResults:    mgo.NewSignal[*[]namingResult](nil),
		nameAutoPaused: mgo.NewSignal(false),

		urlIn:          mgo.NewSignal(""),
		urlOut:         mgo.NewSignal(""),
		urlErr:         mgo.NewSignal(""),
		urlResult:      mgo.NewSignal[*netx.URLParts](nil),
		urlAutoPaused:  mgo.NewSignal(false),
		cidrIn:         mgo.NewSignal(""),
		cidrOut:        mgo.NewSignal(""),
		cidrErr:        mgo.NewSignal(""),
		cidrInfo:       mgo.NewSignal[*netx.CIDRInfo](nil),
		cidrAutoPaused: mgo.NewSignal(false),

		qrIn:            mgo.NewSignal(""),
		qrOut:           mgo.NewSignal(""),
		qrErr:           mgo.NewSignal(""),
		qrAutoPaused:    mgo.NewSignal(false),
		qrLevel:         mgo.NewSignal(1),
		qrDark:          mgo.NewSignal("#000000"),
		qrLight:         mgo.NewSignal("#ffffff"),
		qrTplName:       mgo.NewSignal("text"),
		qrHidden:        mgo.NewSignal(false),
		qrSSID:          mgo.NewSignal(""),
		qrPass:          mgo.NewSignal(""),
		qrAuth:          mgo.NewSignal("WPA"),
		qrName:          mgo.NewSignal(""),
		qrOrg:           mgo.NewSignal(""),
		qrTitle:         mgo.NewSignal(""),
		qrPhone:         mgo.NewSignal(""),
		qrEmail:         mgo.NewSignal(""),
		qrAddr:          mgo.NewSignal(""),
		qrURL:           mgo.NewSignal(""),
		qrNote:          mgo.NewSignal(""),
		qrNumber:        mgo.NewSignal(""),
		qrMsg:           mgo.NewSignal(""),
		qrLat:           mgo.NewSignal(""),
		qrLng:           mgo.NewSignal(""),
		qrPNGErr:        mgo.NewSignal(""),
		qrPNGSig:        mgo.NewSignal(0),
		qrSave:          mgo.NewSignal(""),
		qrDecB64:        mgo.NewSignal(""),
		qrDecOut:        mgo.NewSignal(""),
		qrDecErr:        mgo.NewSignal(""),
		qrDecAutoPaused: mgo.NewSignal(false),

		jwtIn:         mgo.NewSignal(""),
		jwtSecret:     mgo.NewSignal(""),
		jwtOut:        mgo.NewSignal(""),
		jwtErr:        mgo.NewSignal(""),
		jwtDecoded:    mgo.NewSignal[*jwtx.Token](nil),
		jwtSigState:   mgo.NewSignal(""),
		jwtMode:       mgo.NewSignal(""),
		jwtAutoPaused: mgo.NewSignal(false),
		jwtAlg:        mgo.NewSignal(0),
		jwtVerifyAlg:  mgo.NewSignal(0),
		jwtClaims:     mgo.NewSignal(""),
		jwtPriv:       mgo.NewSignal(""),
		jwtSignOut:    mgo.NewSignal(""),
		jwtSignErr:    mgo.NewSignal(""),
		jwtKeyOut:     mgo.NewSignal(""),
		jwtSub:        mgo.NewSignal(""),
		jwtIss:        mgo.NewSignal(""),
		jwtAud:        mgo.NewSignal(""),
		jwtJti:        mgo.NewSignal(""),
		jwtTTL:        mgo.NewSignal("3600"),
		jwtExtra:      mgo.NewSignal(""),
		jwtStatus:     mgo.NewSignal(""),

		timeIn:      mgo.NewSignal(""),
		timeOut:     mgo.NewSignal(""),
		snowIn:      mgo.NewSignal(""),
		snowOut:     mgo.NewSignal(""),
		cronIn:      mgo.NewSignal(""),
		cronOut:     mgo.NewSignal(""),
		cronErr:     mgo.NewSignal(""),
		dateA:       mgo.NewSignal(""),
		dateB:       mgo.NewSignal(""),
		dateOffset:  mgo.NewSignal(""),
		dateOut:     mgo.NewSignal(""),
		dateErr:     mgo.NewSignal(""),
		timeZone:    mgo.NewSignal(1),
		timeZoneOut: mgo.NewSignal(""),
		timeZonesOn: mgo.NewSignal(false),

		hashIn:         mgo.NewSignal(""),
		hashOut:        mgo.NewSignal(""),
		hashRev:        mgo.NewSignal(0),
		hashAutoPaused: mgo.NewSignal(false),
		pwLen:          mgo.NewSignal(float64(16)),
		pwUpper:        mgo.NewSignal(true),
		pwLower:        mgo.NewSignal(true),
		pwDigit:        mgo.NewSignal(true),
		pwSym:          mgo.NewSignal(true),
		pwNoAmb:        mgo.NewSignal(false),
		pwOut:          mgo.NewSignal(""),
		pwScore:        mgo.NewSignal(""),
		pwErr:          mgo.NewSignal(""),

		crackIn:       mgo.NewSignal(""),
		crackDict:     mgo.NewSignal(true),
		crackDigits:   mgo.NewSignal(false),
		crackLower:    mgo.NewSignal(false),
		crackAlnum:    mgo.NewSignal(false),
		crackOut:      mgo.NewSignal(""),
		crackErr:      mgo.NewSignal(""),
		crackRunning:  mgo.NewSignal(false),
		crackAborting: mgo.NewSignal(false),

		md5decryptKey: mgo.NewSignal(md5KeyInit),

		ghIn:           mgo.NewSignal(""),
		ghPrefix:       mgo.NewSignal(""),
		ghKindOut:      mgo.NewSignal(""),
		ghMirrorsOut:   mgo.NewSignal(""),
		ghGitOut:       mgo.NewSignal(""),
		ghErr:          mgo.NewSignal(""),
		ghSpeedOut:     mgo.NewSignal(""),
		ghSpeedErr:     mgo.NewSignal(""),
		ghHostsOut:     mgo.NewSignal(""),
		ghHostsErr:     mgo.NewSignal(""),
		ghRunning:      mgo.NewSignal(false),
		ghSpeedRunning: mgo.NewSignal(false),
		ghHostsRunning: mgo.NewSignal(false),

		ghQuery:       mgo.NewSignal(""),
		ghTreeRev:     mgo.NewSignal(0),
		ghDlRev:       mgo.NewSignal(0),
		ghDownloads:   map[string]string{},
		ghRelOpen:     map[string]bool{},
		ghAvatars:     map[string]mgo.ImageSource{},
		ghAvatarTried: map[string]bool{},
		ghBrowseMsg:   mgo.NewSignal(""),
		ghBrowseErr:   mgo.NewSignal(""),

		docker: newDockerState(),

		netscan: newNetscanState(),

		vaultRev:        mgo.NewSignal(0),
		vaultUiRev:      mgo.NewSignal(0),
		vaultErr:        mgo.NewSignal(""),
		vaultPassIn:     mgo.NewSignal(""),
		vaultNewPass:    mgo.NewSignal(""),
		vaultNewPass2:   mgo.NewSignal(""),
		vaultSearch:     mgo.NewSignal(""),
		vaultRevealed:   map[string]bool{},
		vaultFormOpen:   mgo.NewSignal(false),
		vaultFTitle:     mgo.NewSignal(""),
		vaultFUser:      mgo.NewSignal(""),
		vaultFPass:      mgo.NewSignal(""),
		vaultFURL:       mgo.NewSignal(""),
		vaultFNote:      mgo.NewSignal(""),
		vaultFormErr:    mgo.NewSignal(""),
		vaultImportOpen: mgo.NewSignal(false),
		vaultImportSrc:  mgo.NewSignal(0),
		vaultImportPass: mgo.NewSignal(""),

		idKind:      mgo.NewSignal(string(idgen.ULID)),
		idCount:     mgo.NewSignal(float64(5)),
		idLength:    mgo.NewSignal(float64(idgen.DefaultNanoLen)),
		idOut:       mgo.NewSignal(""),
		idErr:       mgo.NewSignal(""),
		idRows:      mgo.NewSignal[*[]string](nil),
		idLowerULID: mgo.NewSignal(false),

		barcodeIn:         mgo.NewSignal(""),
		barcodeSym:        mgo.NewSignal(string(barcodex.Code128)),
		barcodeModule:     mgo.NewSignal(float64(2)),
		barcodeHeight:     mgo.NewSignal(float64(80)),
		barcodeOut:        mgo.NewSignal(""),
		barcodeErr:        mgo.NewSignal(""),
		barcodeMeta:       mgo.NewSignal(""),
		barcodeAutoPaused: mgo.NewSignal(false),
		barcodePNGSig:     mgo.NewSignal(0),
		barcodeMsg:        mgo.NewSignal(""),

		certIn:         mgo.NewSignal(""),
		certOut:        mgo.NewSignal(""),
		certErr:        mgo.NewSignal(""),
		certInfos:      mgo.NewSignal[*[]certx.CertInfo](nil),
		certAutoPaused: mgo.NewSignal(false),

		rePattern:    mgo.NewSignal(""),
		reInput:      mgo.NewSignal(""),
		reRepl:       mgo.NewSignal(""),
		reOut:        mgo.NewSignal(""),
		reErr:        mgo.NewSignal(""),
		reCode:       mgo.NewSignal(""),
		rePCRE:       mgo.NewSignal(false),
		reIgnoreCase: mgo.NewSignal(false),
		reMultiline:  mgo.NewSignal(false),
		reDotAll:     mgo.NewSignal(false),
		reView:       mgo.NewSignal(&regexViewState{}),
		rePick:       mgo.NewSignal(0),

		diffA:           mgo.NewSignal(""),
		diffB:           mgo.NewSignal(""),
		diffOut:         mgo.NewSignal(""),
		diffUni:         mgo.NewSignal(""),
		diffSum:         mgo.NewSignal(""),
		diffWord:        mgo.NewSignal(""),
		diffIgnoreSpace: mgo.NewSignal(false),
		diffIgnoreCase:  mgo.NewSignal(false),
		diffView:        mgo.NewSignal(&diffViewState{}),
		diffAutoPaused:  mgo.NewSignal(false),

		recipeIn:         mgo.NewSignal(""),
		recipeRev:        mgo.NewSignal(0),
		recipeErr:        mgo.NewSignal(""),
		recipeShare:      mgo.NewSignal(""),
		recipeSummary:    mgo.NewSignal(""),
		recipeAutoPaused: mgo.NewSignal(false),

		mockCount:  mgo.NewSignal("10"),
		mockSeed:   mgo.NewSignal("42"),
		mockLocale: mgo.NewSignal(0),
		mockFormat: mgo.NewSignal(0),
		mockOut:    mgo.NewSignal(""),
		mockErr:    mgo.NewSignal(""),
		mockMeta:   mgo.NewSignal(""),

		compIn:         mgo.NewSignal(""),
		compOut:        mgo.NewSignal(""),
		compErr:        mgo.NewSignal(""),
		compDir:        mgo.NewSignal(""),
		compAutoPaused: mgo.NewSignal(false),

		unitCat:        mgo.NewSignal(0),
		unitFrom:       mgo.NewSignal(0),
		unitValue:      mgo.NewSignal("100"),
		unitOut:        mgo.NewSignal(""),
		unitErr:        mgo.NewSignal(""),
		unitRows:       mgo.NewSignal[*[]unitRow](nil),
		unitSource:     mgo.NewSignal(""),
		unitAutoPaused: mgo.NewSignal(false),

		colorIn:         mgo.NewSignal("#2563eb"),
		colorOut:        mgo.NewSignal(""),
		colorErr:        mgo.NewSignal(""),
		colorRows:       mgo.NewSignal[*[]colorRow](nil),
		colorContrasts:  mgo.NewSignal[*[]colorContrastRow](nil),
		colorAutoPaused: mgo.NewSignal(false),

		textIn:          mgo.NewSignal(""),
		textOut:         mgo.NewSignal(""),
		textFind:        mgo.NewSignal(""),
		textRepl:        mgo.NewSignal(""),
		textIgnoreCase:  mgo.NewSignal(false),
		textOp:          mgo.NewSignal(""),
		textMode:        mgo.NewSignal(0),
		textMore:        mgo.NewSignal(textMoreOps[0]),
		textOpAll:       mgo.NewSignal(textPrimary[0]),
		textReplaceOpen: mgo.NewSignal(false),
		textAutoPaused:  mgo.NewSignal(false),

		baseIn:         mgo.NewSignal(""),
		baseFrom:       mgo.NewSignal(0),
		baseOut:        mgo.NewSignal(""),
		baseErr:        mgo.NewSignal(""),
		baseRows:       mgo.NewSignal[*[]baseRow](nil),
		baseAutoPaused: mgo.NewSignal(false),

		cryptoHmacMsg:    mgo.NewSignal(""),
		cryptoHmacKey:    mgo.NewSignal(""),
		cryptoHmacAlgo:   mgo.NewSignal(0),
		cryptoHmacOut:    mgo.NewSignal(""),
		cryptoHmacHex:    mgo.NewSignal(""),
		cryptoHmacB64:    mgo.NewSignal(""),
		cryptoHmacErr:    mgo.NewSignal(""),
		cryptoHmacPaused: mgo.NewSignal(false),
		cryptoPass:       mgo.NewSignal(""),
		cryptoAesIn:      mgo.NewSignal(""),
		cryptoAesOut:     mgo.NewSignal(""),
		cryptoAesErr:     mgo.NewSignal(""),
		cryptoAesMode:    mgo.NewSignal(""),
		cryptoAesPaused:  mgo.NewSignal(false),

		imgInfo:       mgo.NewSignal(""),
		imgResInfo:    mgo.NewSignal(""),
		imgMsg:        mgo.NewSignal(""),
		imgErr:        mgo.NewSignal(""),
		imgFmt:        mgo.NewSignal(0),
		imgQuality:    mgo.NewSignal("82"),
		imgMaxW:       mgo.NewSignal("0"),
		imgMaxH:       mgo.NewSignal("0"),
		imgAutoPaused: mgo.NewSignal(false),
		imgRev:        mgo.NewSignal(0),

		diffNote: mgo.NewSignal(""),
		shotErr:  mgo.NewSignal(""),
		shotMsg:  mgo.NewSignal(""),
	}
	a.history = loadHistory()
	a.historyRev.Set(1)
	a.favTools = loadToolList(favStoreKey, maxFavTools)
	a.recentTools = loadToolList(recentStoreKey, maxRecentTools)
	a.initRecipe()
	a.runID()
	a.armFocusOnEnter(initialID)
	if initialID != pageHome {
		a.recordRecent(initialID)
	}
	if initialID == "hash" {
		a.ensurePassword()
	}
	return a
}

// t 按当前界面语言渲染文案。
func (a *App) t(key string, args ...any) string {
	return i18n.T(a.lang.Peek(), key, args...)
}

// ApplyLocale 响应 MyGo 的 Locale 变化（系统语言变化或 SetLocale 调用）。
func (a *App) ApplyLocale(tag string) {
	a.switchLanguage(i18n.Parse(tag))
}

// WindowTitle 返回当前语言的窗口标题。
func WindowTitle(version string) string {
	return i18n.T(i18n.Parse(mygo.App.Locale()), "common.window_title") + " " + version
}

// errText 把错误按当前界面语言渲染。
func (a *App) errText(err error) string {
	return i18n.FormatError(a.lang.Peek(), err)
}

// View 是窗口根视图。只运行一次；主题 / 密度 / 语言变化时整体重建根布局。
func (a *App) View() {
	a.applyTheme()
	mgo.DynamicOn(a.themeRev.Get, func(int) {
		a.root()
	})
}

func (a *App) themeToken() *ant.AntToken {
	var opts []ant.ThemeOption
	if a.compact.Peek() {
		opts = append(opts, ant.WithDensity(ant.Compact))
	}
	if a.dark.Peek() {
		return ant.Dark(opts...)
	}
	return ant.Light(opts...)
}

func (a *App) applyTheme() {
	ant.Apply(a.themeToken())
}

func (a *App) toggleTheme() {
	a.dark.Set(!a.dark.Peek())
	if a.dark.Peek() {
		_ = platform.StoreSet("theme", "dark")
	} else {
		_ = platform.StoreSet("theme", "light")
	}
	a.applyTheme()
	a.themeRev.Set(a.themeRev.Peek() + 1)
}

func (a *App) toggleDensity() { a.setCompact(!a.compact.Peek()) }

// setCompact 应用给定密度并持久化；设置页的 Switch 已自行改信号，直接调它而不翻转。
func (a *App) setCompact(compact bool) {
	if a.compact.Peek() != compact {
		a.compact.Set(compact)
	}
	if compact {
		_ = platform.StoreSet("density", "compact")
	} else {
		_ = platform.StoreSet("density", "comfortable")
	}
	a.applyTheme()
	a.themeRev.Set(a.themeRev.Peek() + 1)
}

func (a *App) toggleLanguage() {
	next := i18n.En
	if a.lang.Peek() == i18n.En {
		next = i18n.ZhHans
	}
	a.switchLanguage(next)
}

func (a *App) switchLanguage(next i18n.Lang) {
	if a.lang.Peek() == next {
		return
	}
	mygo.App.SetLocale(string(next))
	a.lang.Set(next)
	if next == i18n.En {
		ant.SetLocale(antLocaleEn())
	} else {
		ant.SetLocale(antLocaleZh())
	}
	a.refreshOutputs()
	a.refreshDesktopUI()
	a.themeRev.Set(a.themeRev.Peek() + 1)
}

// refreshOutputs 在切换语言后重算带自然语言的结果与错误，避免残留旧语言。
func (a *App) refreshOutputs() {
	a.suppressHis = true
	defer func() { a.suppressHis = false }()
	if (a.jsonOut.Peek() != "" || a.jsonErr.Peek() != "") && a.lastJSONOp != "" {
		a.runJSON(a.lastJSONOp)
	}
	if a.escIn.Peek() == "" {
		// 清空输入后 180 ms 防抖尚未执行就切语言时，不能再拿旧 lastEscOp
		// 对空输入重跑出伪结果 / 伪错误。
		a.escOut.Set("")
		a.escErr.Set("")
		a.escSmart.Set(&escapeSmartState{})
		a.escPickErrRaw = nil
		a.bumpEscRev()
	} else if a.escPickErrRaw != nil {
		a.escErr.Set(a.errText(a.escPickErrRaw))
	} else if (a.escOut.Peek() != "" || a.escErr.Peek() != "") && a.lastEscOp != "" {
		a.runEscape(a.lastEscOp)
	}
	if a.shotErrRaw != nil {
		a.shotErr.Set(a.errText(a.shotErrRaw))
	}
	if a.shotMsgKey != "" {
		a.shotMsg.Set(a.t(a.shotMsgKey))
	}
	if a.homeDropErrRaw != nil {
		a.homeDropErr.Set(a.errText(a.homeDropErrRaw))
	}
	if (a.convOut.Peek() != "" || a.convErr.Peek() != "") && a.lastConvOp != "" {
		a.runConvertNow(a.lastConvOp)
	}
	if a.nameOut.Peek() != "" || a.nameErr.Peek() != "" {
		a.runNaming()
	}
	if a.urlOut.Peek() != "" || a.urlErr.Peek() != "" {
		a.runURL()
	}
	if a.cidrOut.Peek() != "" || a.cidrErr.Peek() != "" {
		a.runCIDR()
	}
	// 二维码的 SVG / PNG 是语言无关的数据输出，切语言时只重译错误文案，
	// 不重跑主生成：否则模板 / 批量 / 保存动作的错误会被主二维码重算悄悄清掉。
	if a.qrErrRaw != nil {
		a.qrErr.Set(a.errText(a.qrErrRaw))
	}
	if a.qrPNGErrRaw != nil {
		a.qrPNGErr.Set(a.errText(a.qrPNGErrRaw))
	}
	if a.mockOut.Peek() != "" || a.mockErr.Peek() != "" {
		if a.mockRan {
			a.runMock()
		}
	}
	if a.compOut.Peek() != "" || a.compErr.Peek() != "" {
		if a.lastCompOp != "" {
			a.runCompose(a.lastCompOp)
		}
	}
	if (a.jwtOut.Peek() != "" || a.jwtErr.Peek() != "") && a.lastJWT != "" {
		a.runJWT(a.lastJWT)
	}
	if a.jwtSignErrRaw != nil {
		a.jwtSignErr.Set(a.errText(a.jwtSignErrRaw))
	}
	if a.timeOut.Peek() != "" {
		a.runTime()
	}
	if a.timeZoneOut.Peek() != "" || (a.timeZonesOn.Peek() && a.timeOut.Peek() != "") {
		a.runTimeZones()
	}
	if a.snowOut.Peek() != "" {
		a.runSnow()
	}
	if a.cronOut.Peek() != "" || a.cronErr.Peek() != "" {
		a.runCron()
	}
	if a.dateOut.Peek() != "" || a.dateErr.Peek() != "" {
		a.runDate()
	}
	if a.hashOut.Peek() != "" {
		a.runHash()
	}
	if a.pwOut.Peek() != "" || a.pwScore.Peek() != "" || a.pwErr.Peek() != "" {
		a.refreshPasswordTexts()
	}
	if a.crackStatus != "" || a.crackErrRaw != nil || a.crackRunning.Peek() {
		a.refreshCrackTexts()
	}
	if a.ghErrRaw != nil || a.ghKindOut.Peek() != "" || a.ghMirrorsOut.Peek() != "" || a.ghBrowseErrR != nil ||
		a.ghTreeNeedsRefresh() ||
		a.ghBrowseMsgKey != "" || a.ghSpeedReady || a.ghSpeedErrRaw != nil || a.ghHostsReady || a.ghHostsErrRaw != nil {
		a.refreshGhTexts()
	}
	a.refreshDockerOutputs()
	a.refreshNetscanOutputs()
	if a.idErr.Peek() != "" {
		a.runID()
	}
	if a.barcodeErrRaw != nil || a.barcodeOut.Peek() != "" || a.barcodeMeta.Peek() != "" {
		a.refreshBarcodeTexts()
	}
	if a.baseOut.Peek() != "" || a.baseErr.Peek() != "" {
		a.baseAutoGen++
		a.runBaseNow(false)
	}
	if a.qrDecErrRaw != nil {
		a.qrDecErr.Set(a.errText(a.qrDecErrRaw))
	}
	if a.certOut.Peek() != "" || a.certErr.Peek() != "" {
		a.runCert(false)
	}
	rv := a.reView.Peek()
	if a.reOut.Peek() != "" || a.reErr.Peek() != "" || (rv != nil && rv.Mode != "") {
		if a.lastRegex == "" {
			a.lastRegex = "find"
		}
		a.runRegex(a.lastRegex)
	}
	if a.diffSum.Peek() != "" || a.diffNote.Peek() != "" || a.diffOut.Peek() != "" || a.diffUni.Peek() != "" {
		a.runDiff()
	}
	if len(a.recipeResults) > 0 {
		a.updateRecipeSummary()
	}
	if a.homeAnalyzed && !a.homeAutoPaused.Peek() {
		a.runHomeAnalysisNow()
	}
	if len(a.imgBytes) > 0 || len(a.imgResult) > 0 {
		a.refreshImageInfo()
	}
	if a.imgErrRaw != nil {
		a.imgErr.Set(a.errText(a.imgErrRaw))
	}
	if a.vaultErrRaw != nil {
		a.vaultErr.Set(a.errText(a.vaultErrRaw))
	}
	if a.vaultFormErrR != nil {
		a.vaultFormErr.Set(a.errText(a.vaultFormErrR))
	}
	if a.cryptoHmacErrRaw != nil || a.cryptoHmacHex.Peek() != "" || a.cryptoHmacB64.Peek() != "" {
		a.refreshCryptoTexts()
	}
	if a.cryptoAesErrRaw != nil {
		a.cryptoAesErr.Set(a.errText(a.cryptoAesErrRaw))
	}
	if a.unitOut.Peek() != "" || a.unitErr.Peek() != "" {
		a.runUnit()
	}
	if a.colorOut.Peek() != "" || a.colorErr.Peek() != "" {
		a.runColor(false)
	}
}

// root 构建根布局：根据窗口宽度在桌面双栏（侧栏 + 内容）与移动单栏之间切换。
func (a *App) root() {
	lang := a.lang.Peek()
	c := mgo.Current()
	width := c.Size()
	// 阈值切换只在跨过断点时重建布局；拖动窗口过程中不反复销毁页面。
	// 首帧宽度尚未就绪（0）时沿用启动时由浏览器视口推算出的结果，避免闪一下桌面布局。
	mgo.DynamicOn(func() bool {
		w := width.Get().Width
		if w <= 0 {
			return a.mobileNow
		}
		return w < mobileBreakpoint
	}, func(mobile bool) {
		a.mobileNow = mobile
		a.shell(lang)
	})
	a.commandPalette()
}

// toolKeywords 是命令面板的跨语言检索关键词（中文名、英文名、拼音、别名）。
var toolKeywords = map[string]string{
	"home":      "home 首页 总览 粘贴 识别 历史 记录 搜索 清理 history search recent paste detect zonglan shibie lishi jilu",
	"json":      "json 格式化 压缩 校验 jq 结构体 接口 format minify validate struct typescript geshihua",
	"escape":    "escape unescape 转义 去转义 编码 解码 base64 url html zhuan yi bian ma",
	"convert":   "convert 转换 格式 yaml csv sql 互转 zhuanhuan geshi",
	"urlparams": "urlparams query url 参数表 query 参数 拆解 拼回 编辑 canshu cishu",
	"base":      "base radix 进制 二进制 八进制 十进制 十六进制 三十六 大数 转换 jinzhi erjinzhi shiliujinzhi",
	"text":      "text word count 文本 字数 统计 去重 排序 大小写 全半角 替换 清理 换行 段落 wenben zishu tongji quchong paixu daxie quanbanjiao",
	"diff":      "diff 对比 文本 compare 差异 duibi wenben",
	"regex":     "regex 正则 匹配 替换 match replace zhengze",
	"naming":    "naming case 命名 风格 下划线 驼峰 snake camel pascal kebab mingming",
	"net":       "url cidr 解析 子网 掩码 ip 网段 链接 query lianjie ziwang",
	"cidr":      "cidr 子网 掩码 网段 ip 范围 网络 subnet mask zi wangduan",
	"github":    "github 加速 镜像 ghproxy clone release 下载 hosts 搜索 仓库 分页 api token gitclone jiasu jingxiang mirror sousuo cangku",
	"docker":    "docker 镜像 容器 image container 拉取 pull 重命名 rename tag 搜索 仓库 registry hub wsl xiangji rongqi laqu chongmingming sousuo",
	"netscan":   "netscan scan ping 网络扫描 局域网 存活 主机 在线设备 端口 端口扫描 开放端口 wangluo cunhuo zhuji duankou saomiao",
	"qr":        "qr qrcode 二维码 扫码 erweima",
	"jwt":       "jwt token 令牌 解析 验签 签发 hs256 rs256 es256 公钥 私钥 pem lingpai qianfa",
	"time":      "time timestamp unix 时间 时间戳 cron 雪花 snowflake objectid shijian shijianchuo sjc",
	"snowflake": "snowflake 雪花 id objectid 反解 时间 生成 xuehua",
	"cron":      "cron crontab 定时 任务 表达式 执行时间 下次 next runs",
	"datecalc":  "date 日期 计算 天数 相差 加减 offset duration riqi tianshu",
	"hash":      "hash md5 sha 哈希 uuid password 密码 随机 强度 反查 crack reverse lookup haxi mima fancha",
	"password":  "password 密码 生成 随机 强度 口令 generator mima shengcheng suiji",
	"md5crack":  "md5 crack reverse lookup 反查 解密 破解 弱口令 fancha",
	"vault":     "vault password box 密码箱 密码管理 保险箱 凭据 账号 mima xiang mimaguanli mibao",
	"crypto":    "crypto hmac aes gcm encrypt decrypt cipher 加密 解密 签名 对称 密钥 口令 jiami jiemi qianming",
	"id":        "id uuid ulid nanoid 标识 唯一 随机 生成 uuidv7 biaozhi shengcheng",
	"barcode":   "barcode 条形码 条码 code128 ean13 ean-13 商品码 扫码 tiaoxingma tiaoma",
	"cert":      "cert certificate x509 pem 证书 指纹 有效期 到期 san 域名 tls ssl zhengshu",
	"recipe":    "recipe pipeline 流水线 配方 串联 链 chain workflow liushuixian peifang",
	"mock":      "mock fake data 假数据 测试数据 姓名 手机号 身份证 邮箱 random faker jiashuju ceshi",
	"compose":   "docker compose dockerfile docker run 容器 container yaml rongqi",
	"unit":      "unit converter 单位 换算 长度 重量 温度 面积 存储 danwei huansuan",
	"color":     "color hex rgb hsl hsv 颜色 色值 调色 取色 yanse sezhi",
	"image":     "image 图片 压缩 缩放 favicon ico jpeg png resize compress tupian yasuo",
	"shot":      "screenshot 截图 截屏 标注 抓屏 微信式 快捷键 热键 hotkey jietu jieping kuaijiejian",
}

// commandPalette 挂载 Ctrl/Cmd+K 命令面板：工具跳转、当前工具主操作（Ctrl/Cmd+Enter）、
// 收藏切换与主题 / 密度 / 语言切换。条目动态读取选中页与收藏 / 最近状态：
// 收藏工具排在前面并带 ★ 标记，最近使用的排在其次，空查询时优先命中。
func (a *App) commandPalette() {
	lang := a.lang.Peek()
	tr := func(key string) string { return i18n.T(lang, key) }
	mgo.Shortcut(mgo.Cmd, mgo.KeyK, func() { a.pal.Open.Set(true) })
	mgo.Shortcut(mgo.Cmd, mgo.KeyEnter, func() {
		if a.pal.Open.Peek() {
			return
		}
		a.runPrimary()
	})
	a.pal.Label = tr("common.cmd_label")
	a.pal.Placeholder = tr("common.cmd_placeholder")
	a.pal.EmptyText = tr("common.cmd_empty")
	command.Palette(a.pal, a.commandItems, func(id string) {
		switch {
		case strings.HasPrefix(id, "nav:"):
			a.navigate(strings.TrimPrefix(id, "nav:"))
		case id == "action:theme":
			a.toggleTheme()
		case id == "action:density":
			a.toggleDensity()
		case id == "action:language":
			a.toggleLanguage()
		case id == "action:fav":
			a.toggleFavorite(a.selected.Peek())
		case id == "action:primary":
			a.runPrimary()
		}
	})
}

// commandItems 生成命令面板条目（在面板打开期间随信号变化刷新）。
func (a *App) commandItems() []command.Item {
	lang := a.lang.Peek()
	tr := func(key string) string { return i18n.T(lang, key) }
	sel := a.selected.Get()
	_ = a.favRev.Get()
	_ = a.recentRev.Get()

	items := []command.Item{
		{ID: "nav:" + pageHome, Title: tr("common.home_nav"), Detail: tr("detect.empty.hint"), Keywords: toolKeywords["home"]},
	}
	if e, ok := registry.Get(sel); ok {
		title := tr("common.cmd_fav_add")
		if a.isFavorite(sel) {
			title = tr("common.cmd_fav_remove")
		}
		items = append(items, command.Item{
			ID: "action:fav", Title: title, Detail: tr(e.NameKey),
			Keywords: "favorite star pin 收藏 置顶 取消 shoucang",
		})
		if hasPrimaryAction(sel) {
			items = append(items, command.Item{
				ID: "action:primary", Title: tr("common.cmd_primary"), Detail: tr(e.NameKey),
				Keywords: "run execute primary 执行 运行 主操作 zhixing",
			})
		}
	}
	entries := registry.All()
	all := make([]string, 0, len(entries))
	byID := make(map[string]registry.Entry, len(entries))
	for _, e := range entries {
		all = append(all, e.ID)
		byID[e.ID] = e
	}
	recent := recentWithoutFavorites(a.recentTools, a.favTools)
	favSet := make(map[string]bool, len(a.favTools))
	for _, id := range a.favTools {
		favSet[id] = true
	}
	for _, id := range orderToolIDs(all, a.favTools, recent) {
		e := byID[id]
		detail := tr(e.SummaryKey)
		keywords := e.ID + " " + toolKeywords[e.ID]
		if favSet[id] {
			detail = tr("common.group_favorites") + " · " + detail
		} else if a.inRecent(id) {
			detail = tr("common.group_recent") + " · " + detail
		}
		items = append(items, command.Item{
			ID:       "nav:" + e.ID,
			Title:    tr(e.NameKey),
			Detail:   detail,
			Keywords: keywords,
		})
	}
	items = append(items,
		command.Item{ID: "action:theme", Title: tr("common.cmd_toggle_theme"), Keywords: "theme dark light 主题 暗色 亮色"},
		command.Item{ID: "action:density", Title: tr("common.cmd_toggle_density"), Keywords: "density compact comfortable 密度 紧凑 标准"},
		command.Item{ID: "action:language", Title: tr("common.cmd_toggle_language"), Keywords: "language english chinese 语言 中文 英文 i18n"},
		command.Item{ID: "nav:" + pageSettings, Title: tr("common.settings_nav"), Keywords: "settings preferences hotkey tray 设置 偏好 快捷键 热键 托盘 唤醒"},
	)
	return items
}

// inRecent 报告工具是否在最近使用列表中。
func (a *App) inRecent(id string) bool {
	for _, x := range a.recentTools {
		if x == id {
			return true
		}
	}
	return false
}

// page 根据选中的页 ID 渲染内容。
func (a *App) page(id string) {
	switch id {
	case "json":
		a.jsonPage()
	case "escape":
		a.escapePage()
	case "convert":
		a.convertPage()
	case "base":
		a.basePage()
	case "urlparams":
		a.urlParamsPage()
	case "text":
		a.textPage()
	case "naming":
		a.namingPage()
	case "recipe":
		a.recipePage()
	case "net":
		a.netPage()
	case "cidr":
		a.cidrPage()
	case "github":
		a.ghPageView()
	case "docker":
		a.dockerPageView()
	case "netscan":
		a.netscanPageView()
	case "qr":
		a.qrPage()
	case "jwt":
		a.jwtPage()
	case "time":
		a.timePage()
	case "snowflake":
		a.snowflakePage()
	case "cron":
		a.cronPage()
	case "datecalc":
		a.dateCalcPage()
	case "hash":
		a.hashPage()
	case "password":
		a.passwordPage()
	case "md5crack":
		a.md5CrackPage()
	case "vault":
		a.vaultPage()
	case "crypto":
		a.cryptoPage()
	case "id":
		a.idPage()
	case "barcode":
		a.barcodePage()
	case "cert":
		a.certPage()
	case "regex":
		a.regexPage()
	case "diff":
		a.diffPage()
	case "mock":
		a.mockPage()
	case "compose":
		a.composePage()
	case "unit":
		a.unitPage()
	case "color":
		a.colorPage()
	case "image":
		a.imagePage()
	case "shot":
		a.shotPage()
	case pageSettings:
		a.settingsPage()
	default:
		a.homePage()
	}
}

// openWith 把当前内容带到指定工具页并切换过去。
// 带入内容后的即时计算属于导航 / 回填，不重复写入历史；用户在该页再点显式
// 按钮或 Ctrl/Cmd+Enter 才记录一次。
func (a *App) openWith(toolID, text string) {
	oldSuppress := a.suppressHis
	a.suppressHis = true
	defer func() { a.suppressHis = oldSuppress }()
	switch toolID {
	case "json":
		a.jsonIn.Set(text)
		// 首页「识别为 JSON → 格式化」是一次明确动作，直达后立即给结果，
		// 不再要求用户在工具页重复点一次格式化。
		a.runJSON("format")
	case "escape":
		a.openWithEscape(text)
	case "convert":
		a.openWithConvert(text)
	case "urlparams":
		a.queryAutoGen++
		a.escQueryIn.Set(text)
		a.parseQueryNow()
	case "base":
		a.openWithBase(text)
	case "text":
		a.openWithText(text)
	case "crypto":
		a.openWithCrypto(text)
	case "naming":
		a.openWithNaming(text)
	case "recipe":
		a.openWithRecipe(text)
	case "net":
		a.urlIn.Set(text)
		a.runURL()
	case "cidr":
		a.cidrIn.Set(text)
		a.runCIDR()
	case "github":
		a.ghIn.Set(strings.TrimSpace(text))
		a.runGh()
	case "qr":
		a.openWithQR(text)
	case "jwt":
		a.openWithJWT(text)
	case "time":
		a.openWithTime(text)
	case "snowflake":
		a.snowIn.Set(text)
		a.runSnow()
	case "cron":
		a.cronIn.Set(text)
		a.runCron()
	case "datecalc":
		// 日期计算没有可直接带入的单一文本，切换到该页即可。
	case "hash":
		a.hashAutoGen++
		a.hashIn.Set(text)
		a.runHash()
	case "password":
		// 生成器不接受任意文本作为输入，切换到该页即可。
	case "md5crack":
		a.crackIn.Set(strings.TrimSpace(text))
		a.runCrack()
	case "barcode":
		a.openWithBarcode(text)
	case "cert":
		a.openWithCert(text)
	case "regex":
		a.openWithRegex(text)
	case "diff":
		a.openWithDiff(text)
	case "compose":
		a.openWithCompose(text)
	case "unit":
		a.openWithUnit(text)
	case "color":
		a.openWithColor(text)
	default:
		// image / mock / shot 等页面不接受任意文本作为输入，切换到该页即可。
	}
	a.navigate(toolID)
}

// openWithTime 带入时间文本，清空旧换算 / 时区结果并立即重算（不写历史）。
func (a *App) openWithTime(text string) {
	a.timeAutoGen++
	a.timeAutoPaused.Set(false)
	a.timeIn.Set(text)
	a.timeOut.Set("")
	a.timeZoneOut.Set("")
	if strings.TrimSpace(text) != "" {
		a.runTimeAll()
	}
}

// openWithRegex 带入正则输入，清掉旧匹配 / 错误 / 生成代码；若已有表达式则
// 立即重算一次，避免新输入旁边还挂着旧快照。
func (a *App) openWithRegex(text string) {
	a.regexAutoGen++
	a.reInput.Set(text)
	a.reOut.Set("")
	a.reErr.Set("")
	a.reCode.Set("")
	a.reCodeSnap = regexCodeSnapshot{}
	a.reView.Set(&regexViewState{})
	a.rePick.Set(0)
	if a.rePattern.Peek() != "" {
		mode := a.lastRegex
		if mode == "" {
			mode = "find"
		}
		oldSuppress := a.suppressHis
		a.suppressHis = true
		a.runRegexNow(mode)
		a.suppressHis = oldSuppress
	}
}

// openWithDiff 带入左侧文本，清掉旧对比；右侧已有内容时立即重新比较。
func (a *App) openWithDiff(text string) {
	a.diffAutoGen++
	a.diffA.Set(text)
	a.diffAutoPaused.Set(false)
	if strings.TrimSpace(a.diffB.Peek()) != "" {
		oldSuppress := a.suppressHis
		a.suppressHis = true
		a.runDiffNow()
		a.suppressHis = oldSuppress
		return
	}
	a.clearDiffResult()
}

// navigate 切换页面并回到内容顶部，避免从长页面切换后停在中途。
// Web 端同时把当前工具写入地址栏 ?tool=，刷新或分享链接可直接回到该工具。
func (a *App) navigate(id string) {
	if a.selected.Peek() != id {
		a.armFocusOnEnter(id)
	}
	if id == pageSettings {
		// 设置页显示登记状态前先自愈：开关开着但 Run 值被外部删掉时补写，避免只看到「未登记」。
		a.ensureAutostartRegistered()
	}
	a.selected.Set(id)
	a.recordRecent(id)
	if _, ok := registry.Get(id); ok {
		_ = platform.StoreSet(lastToolKey, id)
	}
	if id == pageHome || id == pageSettings {
		platform.SetURLParam("tool", "")
	} else {
		platform.SetURLParam("tool", id)
	}
	if id != "recipe" {
		platform.SetURLParam("recipe", "")
	}
	a.navOpen.Set(false)
	a.scroll.ScrollTo(0, 0)
	if id == "hash" {
		a.ensurePassword()
	}
}

// newHistoryItem 根据一次输入生成历史条目：Preview 为首行截断（列表展示），
// Text 保存完整输入（最多 4096 字符），供“重新打开”恢复多行输入。
func newHistoryItem(toolID, input string, at time.Time) (historyItem, bool) {
	if !historyAllowed(toolID) {
		return historyItem{}, false
	}
	full := strings.TrimSpace(input)
	if full == "" {
		return historyItem{}, false
	}
	preview := full
	if i := strings.IndexByte(preview, '\n'); i >= 0 {
		preview = preview[:i]
	}
	if r := []rune(preview); len(r) > 80 {
		preview = string(r[:80]) + "…"
	}
	text := full
	if r := []rune(text); len(r) > 4096 {
		text = string(r[:4096]) + "…"
	}
	return historyItem{ToolID: toolID, Preview: preview, Text: text, At: at}, true
}

// pushHistory 记录一次处理（只保留最近 100 条，会话内）。
func (a *App) pushHistory(toolID, input string) {
	if a.suppressHis {
		return
	}
	it, ok := newHistoryItem(toolID, input, time.Now())
	if !ok {
		return
	}
	cur := a.history
	next := make([]historyItem, 0, len(cur)+1)
	next = append(next, it)
	if len(cur) >= 99 {
		cur = cur[:99]
	}
	next = append(next, cur...)
	a.history = next
	saveHistory(next)
	a.historyRev.Set(a.historyRev.Peek() + 1)
}

// copyText 把文本写入系统剪贴板（浏览器端需要用户手势，由按钮点击触发），
// 成功后用顶部轻提示给出“已复制”反馈（1.5 秒自动消失）。
func (a *App) copyText(text string) {
	if text == "" {
		return
	}
	a.lastCopyAt = time.Now()
	copied := false
	func() {
		defer func() { _ = recover() }()
		mygo.Clipboard.WriteText(text)
		copied = true
	}()
	if copied {
		ant.Message(a.t("common.copied"), ant.MessageType(ant.StatusSuccess), ant.MessageDuration(1500*time.Millisecond))
	}
}

// maxShowBytes 是界面里单块结果的最大展示长度；超出截断显示但复制仍为完整内容。
const maxShowBytes = 200 << 10

// clip 截断过长的展示文本（按 UTF-8 字符边界）。
func (a *App) clip(text string) string {
	if len(text) <= maxShowBytes {
		return text
	}
	cut := maxShowBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + a.t("common.clip_truncated")
}

// resultCard 渲染一个带「复制」按钮的结果卡片（读信号，随信号变化重建）。
func (a *App) resultCard(title string, out *mgo.Signal[string]) {
	lang := a.lang.Peek()
	mgo.Dynamic(func() {
		val := out.Get()
		if strings.TrimSpace(val) == "" {
			return
		}
		a.section(title, func() {
			a.codeBlock(a.clip(val))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
				a.linkButton(i18n.T(lang, "common.copy_result"), func() { a.copyText(out.Peek()) })
			})
		})
	})
}

// errorAlert 在结果区上方显示错误（读信号，随信号变化重建）。
func (a *App) errorAlert(errSig *mgo.Signal[string]) {
	lang := a.lang.Peek()
	mgo.Dynamic(func() {
		if e := errSig.Get(); e != "" {
			ant.Alert(i18n.T(lang, "common.error_title"), ant.AlertType(ant.StatusError), ant.AlertDescription(e)).Role(mgo.RoleAlert)
		}
	})
}
