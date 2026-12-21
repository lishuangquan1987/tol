// Package cli 实现 tol 的命令行子命令，复用 internal/tools 中的纯函数。
// 仅在桌面构建（非 js）里由 main 调用；Web 构建不会编译入口调用。
package cli

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/composex"
	"github.com/lishuangquan1987/tol/internal/tools/convertx"
	"github.com/lishuangquan1987/tol/internal/tools/diffx"
	"github.com/lishuangquan1987/tol/internal/tools/escape"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
	"github.com/lishuangquan1987/tol/internal/tools/imgx"
	"github.com/lishuangquan1987/tol/internal/tools/jsonx"
	"github.com/lishuangquan1987/tol/internal/tools/mockx"
	"github.com/lishuangquan1987/tol/internal/tools/qrx"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
	"github.com/lishuangquan1987/tol/internal/tools/regexx"
	"github.com/lishuangquan1987/tol/internal/tools/timex"
)

// 可注入依赖（测试替换为桩）：在线反查与桌面偏好里的 md5decrypt key。
var (
	lookupMD5     = platform.LookupMD5
	md5DecryptKey = platform.ReadMD5DecryptKey
)

// diffLimit 是 diff 子命令的资源上限（测试可调小以覆盖 limited 分支）。
var diffLimit = diffx.DefaultLimit()

const (
	// maxCLIInputBytes 是 CLI 从 stdin / -i 文件读入文本的总上限（64 MiB），
	// 与 platform.MaxReadFileBytes 对齐，避免无界 ReadAll 吃光内存。
	maxCLIInputBytes = 64 << 20
	// maxCLIGithubLinkBytes 是 `tol github` 从 stdin 管道读取链接的上限。
	maxCLIGithubLinkBytes = 1 << 20
	// maxCLIGithubAPIBytes 是 GitHub 搜索 / Releases API 响应体的总上限。
	maxCLIGithubAPIBytes = 4 << 20
)

// cliInputLimit 是运行时生效的输入文件 / stdin 上限；生产恒为
// maxCLIInputBytes，测试可临时调小以覆盖超限分支。
var cliInputLimit int64 = maxCLIInputBytes

// Run 执行命令行：args 为 os.Args[1:]，返回进程退出码。
func Run(args []string, version string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, i18n.T(i18n.ZhHans, "cli.usage"))
		return 2
	}
	if args[0] == "help" || args[0] == "--help" || args[0] == "-help" {
		fmt.Println(i18n.T(i18n.ZhHans, "cli.usage"))
		return 0
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Println("tol " + version)
		return 0
	}
	var err error
	rest := args[1:]
	// 子命令 --help：打印该子命令用法并成功退出，不能把 --help 当作输入/参数。
	if wantsHelp(rest) {
		if key := subcommandUsage(args[0], rest); key != "" {
			fmt.Println(i18n.T(i18n.ZhHans, key))
			return 0
		}
	}
	switch args[0] {
	case "json":
		err = cmdJSON(rest)
	case "escape":
		err = cmdEscape(rest)
	case "convert":
		err = cmdConvert(rest)
	case "diff":
		err = cmdDiff(rest)
	case "regex":
		err = cmdRegex(rest)
	case "hash":
		err = cmdHash(rest)
	case "github":
		err = cmdGithub(rest)
	case "time":
		err = cmdTime(rest)
	case "recipe":
		err = cmdRecipe(rest)
	case "mock":
		err = cmdMock(rest)
	case "compose":
		err = cmdCompose(rest)
	case "image":
		err = cmdImage(rest)
	case "qr":
		err = cmdQR(rest)
	default:
		err = i18n.E("cli.unknown", args[0])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tol:", i18n.FormatError(i18n.ZhHans, err))
		return 1
	}
	return 0
}

type parsed struct {
	pos   []string
	flags map[string]string
	bools map[string]bool
	err   error
}

// boolCLIFlags 是不接受取值的开关；解析器不再把紧随其后的位置参数误吞成 flag 值。
var boolCLIFlags = map[string]bool{
	"sort":    true,
	"favicon": true,
	"hidden":  true,
	"online":  true,
}

// wantsHelp 只识别长的帮助开关：-h 在 `hash crack -h <md5>` 里是哈希参数，
// 不能当作帮助。
func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "--help" || a == "-help" {
			return true
		}
	}
	return false
}

// subcommandUsage 返回子命令（含二级子命令）对应的用法文案 key；未知命令返回空。
func subcommandUsage(cmd string, rest []string) string {
	switch cmd {
	case "json":
		return "cli.json_usage"
	case "escape":
		return "cli.escape_usage"
	case "convert":
		return "cli.convert_usage"
	case "diff":
		return "cli.diff_usage"
	case "regex":
		return "cli.regex_usage"
	case "hash":
		if len(rest) > 0 && rest[0] == "crack" {
			return "cli.hash_crack_usage"
		}
		return "cli.hash_usage"
	case "github":
		if len(rest) > 0 {
			switch rest[0] {
			case "search":
				return "cli.github_search_usage"
			case "releases":
				return "cli.github_releases_usage"
			}
		}
		return "cli.github_usage"
	case "time":
		return "cli.time_usage"
	case "recipe":
		return "cli.recipe_usage"
	case "mock":
		return "cli.mock_usage"
	case "compose":
		return "cli.compose_usage"
	case "image":
		return "cli.image_usage"
	case "qr":
		return "cli.qr_usage"
	}
	return ""
}

func looksNegativeNumber(s string) bool {
	if len(s) < 2 || s[0] != '-' {
		return false
	}
	return (s[1] >= '0' && s[1] <= '9') || s[1] == '.'
}

func parseArgs(args []string) parsed {
	p := parsed{flags: map[string]string{}, bools: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			p.pos = append(p.pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 && a != "-" {
			name := strings.TrimLeft(a, "-")
			if k, v, ok := strings.Cut(name, "="); ok {
				if boolCLIFlags[k] {
					if b, err := strconv.ParseBool(v); err == nil {
						p.bools[k] = b
						continue
					} else if p.err == nil {
						p.err = i18n.E("cli.bad_bool", k, v)
					}
					continue
				}
				p.flags[k] = v
				continue
			}
			if boolCLIFlags[name] {
				p.bools[name] = true
				continue
			}
			if i+1 < len(args) && (args[i+1] == "-" || !strings.HasPrefix(args[i+1], "-") || looksNegativeNumber(args[i+1])) {
				p.flags[name] = args[i+1]
				i++
			} else {
				p.bools[name] = true
			}
			continue
		}
		p.pos = append(p.pos, a)
	}
	return p
}

func (p parsed) flag(name, def string) string {
	if v, ok := p.flags[name]; ok {
		return v
	}
	return def
}

// intFlag 解析整数参数：缺失取默认值，非法数字或缺少取值返回明确错误，不再静默回落。
func (p parsed) intFlag(name string, def int) (int, error) {
	if p.bools[name] {
		return 0, i18n.E("cli.missing_value", name)
	}
	raw, ok := p.flags[name]
	if !ok {
		return def, nil
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, i18n.E("cli.bad_number", name, raw)
	}
	return v, nil
}

func (p parsed) int64Flag(name string, def int64) (int64, error) {
	if p.bools[name] {
		return 0, i18n.E("cli.missing_value", name)
	}
	raw, ok := p.flags[name]
	if !ok {
		return def, nil
	}
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0, i18n.E("cli.bad_number", name, raw)
	}
	return v, nil
}

func rangeFlag(name string, v, min, max int) error {
	if v < min || v > max {
		return i18n.E("cli.bad_range", name, strconv.Itoa(v))
	}
	return nil
}

// readAllLimited 读取 r 直到 EOF，但总字节数最多 limit；超限返回 cli.input_too_large。
func readAllLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, i18n.E("cli.input_too_large", limit>>20)
	}
	return data, nil
}

// readFileLimited 读取本地输入文件并套用总大小上限。
func readFileLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readAllLimited(f, limit)
}

// readInputFile 读取 -i / 位置参数/图片/二维码/diff 的本地文件输入：
// 统一套用 cliInputLimit，超限返回 cli.input_too_large（不包成 read_fail），
// 其它 I/O 错误包成 cli.read_fail。
func readInputFile(path string) ([]byte, error) {
	data, err := readFileLimited(path, cliInputLimit)
	if err != nil {
		var ie *i18n.Error
		if errors.As(err, &ie) {
			return nil, err // 体积超限等结构化错误原样上抛
		}
		return nil, i18n.E("cli.read_fail", err)
	}
	return data, nil
}

func readStdin() ([]byte, error) {
	info, err := os.Stdin.Stat()
	if err == nil && info.Mode()&os.ModeCharDevice != 0 {
		return nil, i18n.E("cli.no_input")
	}
	return readAllLimited(os.Stdin, cliInputLimit)
}

func readInput(p parsed, positional string) (string, error) {
	if file := p.flag("i", ""); file != "" {
		data, err := readInputFile(file)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	if positional != "" {
		return positional, nil
	}
	data, err := readStdin()
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func writeOut(p parsed, data []byte) error {
	if out := p.flag("o", ""); out != "" {
		return os.WriteFile(out, data, 0o644)
	}
	_, err := os.Stdout.Write(data)
	return err
}

func cmdJSON(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	op := "format"
	expr := ""
	if len(p.pos) > 0 {
		op = p.pos[0]
	}
	if op == "jq" {
		if len(p.pos) > 1 {
			expr = p.pos[1]
		} else {
			expr = p.flag("expr", "")
		}
		if expr == "" {
			return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.json_usage"))
		}
	}
	src, err := readInput(p, "")
	if err != nil {
		return err
	}
	indent := "  "
	switch p.flag("indent", "2") {
	case "4":
		indent = "    "
	case "tab", "t":
		indent = "\t"
	case "0", "min":
		indent = ""
	}
	opt := jsonx.Options{Indent: indent, SortKeys: p.bools["sort"]}
	var out string
	switch op {
	case "format":
		out, err = jsonx.Format(src, opt)
	case "minify":
		out, err = jsonx.Minify(src)
	case "validate":
		if err = jsonx.Validate(src); err == nil {
			out = "ok"
		}
	case "jq":
		out, err = jsonx.Query(src, expr)
	case "stream_format":
		out, err = jsonx.FormatStream(src, opt)
	case "stream_minify":
		out, err = jsonx.MinifyStream(src)
	case "ndjson":
		out, err = jsonx.FormatNDJSON(src, opt)
	default:
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.json_usage"))
	}
	if err != nil {
		return err
	}
	return writeOut(p, []byte(out+"\n"))
}

func cmdEscape(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	op := "unescape"
	if len(p.pos) > 0 {
		op = p.pos[0]
	}
	src, err := readInput(p, "")
	if err != nil {
		return err
	}
	var out string
	switch op {
	case "unescape":
		layers := escape.UnescapeLayers(src)
		if len(layers) == 0 {
			out = src
		} else {
			out = layers[len(layers)-1]
		}
	case "escape":
		out = escape.EscapeJSON(src)
	case "urlenc":
		out = escape.URLEncode(src)
	case "urldec":
		out, err = escape.URLDecode(src)
	case "b64enc":
		out = escape.Base64Encode(src, false)
	case "b64dec":
		out, err = escape.Base64Decode(src)
	case "htmlenc":
		out = escape.HTMLEscape(src)
	case "htmldec":
		out = escape.HTMLUnescape(src)
	case "gbk2utf8":
		out, err = escape.GBKToUTF8(src)
	case "utf82gbk":
		out, err = escape.UTF8ToGBK(src)
	case "fix", "fixmojibake":
		fixed, ok := escape.FixMojibake(src)
		if ok {
			out = fixed
		} else {
			out = src
		}
	default:
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.escape_usage"))
	}
	if err != nil {
		return err
	}
	return writeOut(p, []byte(out))
}

func cmdConvert(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	op := "to_yaml"
	if len(p.pos) > 0 {
		op = p.pos[0]
	}
	src, err := readInput(p, "")
	if err != nil {
		return err
	}
	var out string
	switch op {
	case "to_yaml":
		out, err = convertx.JSONToYAML(src)
	case "from_yaml", "to_json":
		out, err = convertx.YAMLToJSON(src)
	case "to_csv":
		out, err = convertx.JSONToCSV(src)
	case "from_csv":
		out, err = convertx.CSVToJSON(src)
	case "to_sql":
		out, err = convertx.JSONToSQL(src)
	case "to_xml":
		out, err = convertx.JSONToXML(src)
	case "from_xml":
		out, err = convertx.XMLToJSON(src)
	case "to_ini":
		out, err = convertx.JSONToINI(src)
	case "from_ini":
		out, err = convertx.INIToJSON(src)
	case "to_env":
		out, err = convertx.JSONToENV(src)
	case "from_env":
		out, err = convertx.ENVToJSON(src)
	default:
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.convert_usage"))
	}
	if err != nil {
		return err
	}
	return writeOut(p, []byte(out+"\n"))
}

func cmdDiff(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	fa, fb := p.flag("a", ""), p.flag("b", "")
	if fa == "" || fb == "" {
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.diff_usage"))
	}
	a, err := readInputFile(fa)
	if err != nil {
		return err
	}
	b, err := readInputFile(fb)
	if err != nil {
		return err
	}
	lines, limited := diffx.LinesGuardOpt(string(a), string(b), diffx.Options{}, diffLimit)
	if limited && len(lines) == 0 {
		// 行数 / 预算预检直接拒绝时没有保底差异：不要输出只有两行头部的空差异，
		// 也不要声称“以上是保底结果”。失败时不触碰 -o 目标，避免把已有输出
		// 文件截成空文件。
		return i18n.E("cli.diff_no_result")
	}
	out := diffx.UnifiedFromLines(lines, fa, fb)
	if err := writeOut(p, []byte(out+"\n")); err != nil {
		return err
	}
	if limited {
		// 输出保底差异后以非零退出，避免脚本把被截断的对比当成完整结果。
		return i18n.E("cli.diff_limited")
	}
	return nil
}

func cmdRegex(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	if len(p.pos) == 0 {
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.regex_usage"))
	}
	pattern := p.pos[0]
	src, err := readInput(p, p.flag("text", ""))
	if err != nil {
		return err
	}
	if len(p.pos) > 1 {
		out, err := regexx.Replace(pattern, src, p.pos[1])
		if err != nil {
			return err
		}
		return writeOut(p, []byte(out))
	}
	res, err := regexx.Find(pattern, src)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, m := range res.Matches {
		fmt.Fprintf(&b, "%s\n", m.Text)
	}
	return writeOut(p, []byte(b.String()))
}

func cmdHash(args []string) error {
	// tol hash crack -h <md5> ...：MD5 本地 / 在线反查。
	// 直接在原始参数里定位 "crack"：若先 parseArgs 再传 p.pos[1:]，-h / -online
	// 等 flag 已被第一层解析吞掉，子命令就拿不到了。
	for i, a := range args {
		if a == "crack" {
			rest := make([]string, 0, len(args)-1)
			rest = append(rest, args[:i]...)
			rest = append(rest, args[i+1:]...)
			return cmdHashCrack(rest)
		}
	}
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	src, err := readInput(p, "")
	if err != nil {
		return err
	}
	want := strings.ToUpper(strings.TrimSpace(p.flag("a", p.flag("s", ""))))
	if want == "" && len(p.pos) > 0 {
		// 与用法 / README 的 `tol hash sha256 -i file` 对齐：首个位置参数是
		// 目标算法；未指定时保留输出全部摘要的兼容行为。
		want = strings.ToUpper(strings.TrimSpace(p.pos[0]))
	}
	items := hashx.Hashes(src)
	if want == "" {
		for _, it := range items {
			fmt.Printf("%s: %s\n", it.Name, it.Value)
		}
		return nil
	}
	want = strings.ReplaceAll(want, "SHA", "SHA-")
	if want == "SHA--1" || want == "SHA1" || want == "SHA-1" {
		want = "SHA-1"
	}
	for _, it := range items {
		if strings.EqualFold(it.Name, want) || strings.EqualFold(strings.ReplaceAll(it.Name, "-", ""), strings.ReplaceAll(want, "-", "")) {
			fmt.Println(it.Value)
			return nil
		}
	}
	return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.hash_usage"))
}

// cmdHashCrack 处理 `tol hash crack`：本地字典 / 枚举反查，-online 走桌面在线渠道。
func cmdHashCrack(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	// hash 值：-h / -hash flag 或位置参数
	target := p.flag("h", p.flag("hash", ""))
	if target == "" && len(p.pos) > 0 {
		target = p.pos[0]
	}
	if target == "" {
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.hash_crack_usage"))
	}
	if p.bools["online"] {
		key := ""
		if md5DecryptKey != nil {
			key = strings.TrimSpace(md5DecryptKey())
		}
		res, err := lookupMD5(target, key)
		if err != nil {
			return err
		}
		for _, r := range res {
			fmt.Printf("%s (%s)\n", r.Plaintext, r.Provider)
		}
		return nil
	}
	mode := hashx.CrackMode(p.flag("mode", string(hashx.ModeDict)))
	maxLen, err := p.intFlag("max", 0)
	if err != nil {
		return err
	}
	plain, status, err := hashx.CrackMD5(target, hashx.CrackOptions{Mode: mode, MaxLen: maxLen})
	if err != nil {
		return err
	}
	switch status {
	case hashx.CrackFound:
		fmt.Println(plain)
	case hashx.CrackBudget:
		return i18n.E("hash.crack_budget")
	default:
		return i18n.E("hash.crack_not_found")
	}
	return nil
}

// cmdGithub 处理 `tol github`：search / releases 子命令与镜像链接生成（links）
// 或 git 配置片段（config）。
func cmdGithub(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	// 子命令：search / releases（其余按链接处理）
	if len(p.pos) > 0 {
		switch p.pos[0] {
		case "search":
			return cmdGithubSearch(p)
		case "releases":
			return cmdGithubReleases(p)
		}
	}
	link := ""
	if len(p.pos) > 0 {
		link = p.pos[0]
	}
	if link == "" {
		piped, perr := readPipeOrEmpty()
		if perr != nil {
			return perr
		}
		link = strings.TrimSpace(piped)
	}
	if link == "" {
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.github_usage"))
	}
	switch p.flag("mode", "links") {
	case "links":
		links, err := ghx.Accelerate(link, p.flag("prefix", ""))
		if err != nil {
			return err
		}
		for _, m := range links {
			fmt.Printf("%s: %s\n", m.Name, m.URL)
		}
		return nil
	case "config":
		// prefix 语义与 links 一致：缺省用首个内置镜像
		base := ghx.Mirrors()[0]
		if custom := strings.TrimSpace(p.flag("prefix", "")); custom != "" {
			normalized, err := ghx.NormalizeMirrorPrefix(custom)
			if err != nil {
				return err
			}
			base = normalized
		}
		if _, err := ghx.Parse(link); err != nil {
			return err
		}
		fmt.Print(ghx.GitConfigSnippet(base))
		return nil
	case "search":
		return cmdGithubSearch(p)
	case "releases":
		return cmdGithubReleases(p)
	default:
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.github_usage"))
	}
}

// cmdGithubSearch 处理 `tol github search <关键字>`：搜索仓库并列出。
// rest 从关键字开始（pos[0] 是 search 子命令本身）。
func cmdGithubSearch(p parsed) error {
	rest := p.pos[1:]
	query := ""
	if len(rest) > 0 {
		query = strings.Join(rest, " ")
	}
	if query == "" {
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.github_search_usage"))
	}
	count, err := p.intFlag("n", 10)
	if err != nil {
		return err
	}
	if err := rangeFlag("n", count, 1, 100); err != nil {
		return err
	}
	body, err := ghAPIGet(ghx.SearchAPIURL(query, count, 1))
	if err != nil {
		return err
	}
	repos, err := ghx.ParseRepoSearch(body)
	if err != nil {
		return err
	}
	for _, r := range repos {
		fmt.Printf("★%-6d %s  %s\n", r.Stars, r.FullName, truncateDesc(r.Description, 60))
	}
	return nil
}

// truncateDesc 按 rune 截断仓库描述（不超过 maxRunes 个字符，超出追加省略号），
// 不会把 UTF-8 多字节字符 / 中文 / emoji 从中间截断。
func truncateDesc(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}

// cmdGithubReleases 处理 `tol github releases <owner/repo>`：列出 release
// 与附件。
func cmdGithubReleases(p parsed) error {
	rest := p.pos[1:]
	full := ""
	if len(rest) > 0 {
		full = rest[0]
	}
	if full == "" || !strings.Contains(full, "/") {
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.github_releases_usage"))
	}
	body, err := ghAPIGet(ghx.ReleasesAPIURL(full))
	if err != nil {
		return err
	}
	rels, err := ghx.ParseReleases(body)
	if err != nil {
		return err
	}
	for _, r := range rels {
		name := r.Name
		if name == "" {
			name = r.TagName
		}
		pre := ""
		if r.Prerelease {
			pre = " (pre)"
		}
		fmt.Printf("%s%s  %s\n", r.TagName, pre, name)
		for _, a := range r.Assets {
			fmt.Printf("    %s\n", a.Line())
		}
	}
	return nil
}

// ghAPIGet 通过 GitHub API 取 JSON（CLI 桌面环境直连）。
func ghAPIGet(url string) ([]byte, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, i18n.E("err.ghx.api_rate")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, i18n.E("err.ghx.api_status", resp.StatusCode)
	}
	return readAllLimited(resp.Body, maxCLIGithubAPIBytes)
}

// readPipeOrEmpty 在 stdin 为管道时读入内容（有总上限），终端模式返回空串。
func readPipeOrEmpty() (string, error) {
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice != 0 {
		return "", nil
	}
	data, err := readAllLimited(os.Stdin, maxCLIGithubLinkBytes)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func cmdTime(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	if len(p.pos) == 0 {
		now := time.Now()
		fmt.Printf("%d\n%s\n", now.Unix(), now.Format(time.RFC3339))
		return nil
	}
	switch p.pos[0] {
	case "now":
		now := time.Now()
		fmt.Printf("unix: %d\n%s\n", now.Unix(), timex.Describe(now, time.Local))
	case "unix", "parse":
		val := p.flag("value", "")
		if val == "" && len(p.pos) > 1 {
			val = p.pos[1]
		}
		if val == "" {
			data, err := readStdin()
			if err != nil {
				return err
			}
			val = string(data)
		}
		for _, line := range timex.ConvertLines(val, time.Local, i18n.ZhHans) {
			fmt.Println(line)
		}
	case "snow":
		if len(p.pos) < 2 {
			return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.time_usage"))
		}
		id, err := strconv.ParseUint(p.pos[1], 10, 64)
		if err != nil {
			return i18n.E("cli.bad_args", err)
		}
		info := timex.DecodeSnowflake(id, timex.DefaultSnowflake())
		fmt.Printf("%s\n", timex.Describe(info.Time, time.Local))
	case "cron":
		if len(p.pos) < 2 {
			return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.time_usage"))
		}
		s, err := timex.ParseCron(p.pos[1])
		if err != nil {
			return err
		}
		from := time.Now()
		if len(p.pos) > 2 {
			t, _, err := timex.ParseLoose(p.pos[2])
			if err != nil {
				return err
			}
			from = t
		}
		for _, t := range s.Next(from, 5) {
			fmt.Println(t.Format("2006-01-02 15:04:05 MST"))
		}
	default:
		// 直接把参数当作时间值解析
		val := strings.Join(p.pos, " ")
		for _, line := range timex.ConvertLines(val, time.Local, i18n.ZhHans) {
			fmt.Println(line)
		}
	}
	return nil
}

func cmdRecipe(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	share := ""
	if len(p.pos) > 0 {
		share = p.pos[0]
	} else {
		share = p.flag("recipe", "")
	}
	if share == "" {
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.recipe_usage"))
	}
	steps, err := recipe.Decode(share)
	if err != nil {
		return err
	}
	src, err := readInput(p, "")
	if err != nil {
		return err
	}
	res := recipe.Run(src, steps)
	for _, r := range res {
		if r.Err != nil {
			return r.Err
		}
	}
	return writeOut(p, []byte(res[len(res)-1].Output))
}

func cmdMock(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	opt := mockx.DefaultOptions()
	count, err := p.intFlag("n", 10)
	if err != nil {
		return err
	}
	if err := rangeFlag("n", count, 1, 1000); err != nil {
		return err
	}
	seed, err := p.int64Flag("seed", 42)
	if err != nil {
		return err
	}
	opt.Count = count
	opt.Seed = seed
	opt.Locale = p.flag("locale", "zh")
	opt.Format = p.flag("format", "json")
	out, err := mockx.Generate(opt)
	if err != nil {
		return err
	}
	return writeOut(p, []byte(out+"\n"))
}

func cmdCompose(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	op := "to_run"
	if len(p.pos) > 0 {
		op = p.pos[0]
	}
	src, err := readInput(p, "")
	if err != nil {
		return err
	}
	var out string
	switch op {
	case "to_run", "to-run", "run":
		out, err = composex.ComposeToRun(src)
	case "to_compose", "to-compose", "compose":
		out, err = composex.RunToCompose(src)
	default:
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.compose_usage"))
	}
	if err != nil {
		return err
	}
	return writeOut(p, []byte(out+"\n"))
}

func cmdImage(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	in := p.flag("i", "")
	if in == "" && len(p.pos) > 0 {
		in = p.pos[0]
	}
	if in == "" {
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.image_usage"))
	}
	data, err := readInputFile(in)
	if err != nil {
		return err
	}
	out := p.flag("o", "")
	// 先校验所有数值参数，即使本次走 --favicon 分支也拒绝非法取值。
	q, err := p.intFlag("q", 82)
	if err != nil {
		return err
	}
	if err := rangeFlag("q", q, 1, 100); err != nil {
		return err
	}
	w, err := p.intFlag("w", 0)
	if err != nil {
		return err
	}
	if w < 0 {
		return i18n.E("cli.bad_range", "w", strconv.Itoa(w))
	}
	h, err := p.intFlag("h", 0)
	if err != nil {
		return err
	}
	if h < 0 {
		return i18n.E("cli.bad_range", "h", strconv.Itoa(h))
	}
	if p.bools["favicon"] {
		ico, err := imgx.Favicon(data)
		if err != nil {
			return err
		}
		if out == "" {
			out = "favicon.ico"
		}
		return writeOut(parsed{flags: map[string]string{"o": out}}, ico)
	}
	opt := imgx.Options{Format: p.flag("format", ""), Quality: q, MaxWidth: w, MaxHeight: h}
	res, err := imgx.Resize(data, opt)
	if err != nil {
		return err
	}
	if out == "" {
		// 缺省输出文件名必须与实际编码结果一致：未指定 -format 时，JPEG
		// 输入保持 JPEG（imgx.Resize 的语义），不能把 JPEG 字节写成 .png。
		info, ierr := imgx.Info(res)
		if ierr != nil {
			return ierr
		}
		if info.Format == "jpeg" {
			out = "output.jpg"
		} else {
			out = "output.png"
		}
	}
	return os.WriteFile(out, res, 0o644)
}

func cmdQR(args []string) error {
	p := parseArgs(args)
	if p.err != nil {
		return p.err
	}
	if len(p.pos) == 0 {
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.qr_usage"))
	}
	level := p.flag("level", "M")
	size, err := p.intFlag("size", 480)
	if err != nil {
		return err
	}
	if err := rangeFlag("size", size, 1, 4096); err != nil {
		return err
	}
	switch p.pos[0] {
	case "encode":
		if len(p.pos) < 2 {
			return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.qr_usage"))
		}
		content := p.pos[1]
		if out := p.flag("o", ""); out != "" {
			data, err := qrx.EncodePNG(content, level, size, nil)
			if err != nil {
				return err
			}
			return os.WriteFile(out, data, 0o644)
		}
		svg, err := qrx.SVGColor(content, level, p.flag("dark", "#000000"), p.flag("light", "#ffffff"))
		if err != nil {
			return err
		}
		return writeOut(p, []byte(svg))
	case "decode":
		if len(p.pos) < 2 {
			return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.qr_usage"))
		}
		data, err := readInputFile(p.pos[1])
		if err != nil {
			return err
		}
		out, err := qrx.Decode(data)
		if err != nil {
			return err
		}
		return writeOut(p, []byte(strings.Join(out, "\n")+"\n"))
	case "template":
		if len(p.pos) < 2 {
			return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.qr_usage"))
		}
		kind := p.pos[1]
		var content string
		if len(p.pos) > 2 {
			// 显式内容覆盖模板生成：不需要先满足 wifi / vcard 等必填字段。
			if !qrx.ValidTemplateKind(kind) {
				return i18n.E("err.qr.template", kind)
			}
			content = p.pos[2]
		} else {
			f := qrx.TemplateFields{
				SSID: p.flag("ssid", ""), Password: p.flag("pass", ""), Auth: p.flag("auth", "WPA"), Hidden: p.bools["hidden"],
				Name: p.flag("name", ""), Org: p.flag("org", ""), Title: p.flag("title", ""), Phone: p.flag("phone", ""),
				Email: p.flag("email", ""), Address: p.flag("address", ""), URL: p.flag("url", ""), Note: p.flag("note", ""),
				Number: p.flag("number", ""), Message: p.flag("message", ""), Lat: p.flag("lat", ""), Lng: p.flag("lng", ""),
			}
			var terr error
			content, terr = qrx.Template(kind, f)
			if terr != nil {
				return terr
			}
		}
		if out := p.flag("o", ""); out != "" {
			data, err := qrx.EncodePNG(content, level, size, nil)
			if err != nil {
				return err
			}
			return os.WriteFile(out, data, 0o644)
		}
		return writeOut(p, []byte(content+"\n"))
	case "b64":
		if len(p.pos) < 3 {
			return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.qr_usage"))
		}
		data, err := base64.StdEncoding.DecodeString(p.pos[2])
		if err != nil {
			return err
		}
		out, err := qrx.Decode(data)
		if err != nil {
			return err
		}
		return writeOut(p, []byte(strings.Join(out, "\n")+"\n"))
	default:
		return i18n.E("cli.bad_args", i18n.T(i18n.ZhHans, "cli.qr_usage"))
	}
}
