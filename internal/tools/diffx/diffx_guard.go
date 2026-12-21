package diffx

import (
	"strings"
	"time"
)

// Limit 控制对比的资源上限：避免超大文件或差异极多的输入把界面卡死。
type Limit struct {
	// MaxCells 是 Myers 算法允许访问的编辑图格子数（约等于最大编辑距离的平方）。
	MaxCells int
	// MaxBytes 是本次对比可用的总内存预算（默认 32 MiB）：同时计入行索引切分、
	// Equal / 增删输出行与回溯带快照，防止大输入在切分 / 输出阶段绕过预算。
	MaxBytes int
	// MaxLines 是单侧允许参与拆分的最大逻辑行数（默认 200_000；尾随换行不算
	// 额外一行）；超过时不做整段拆分与 diff，直接返回 limited=true 且 lines
	// 为空的安全结果。
	MaxLines int
	// Timeout 是本次对比的时间预算；超时或超限后返回「全部删除 + 全部新增」的保底结果。
	Timeout time.Duration
}

// DefaultLimit 返回默认上限：8000 万格、32 MiB 总内存、单侧 20 万行、800ms。
func DefaultLimit() Limit {
	return Limit{MaxCells: 80_000_000, MaxBytes: 32 << 20, MaxLines: defaultMaxLines, Timeout: 800 * time.Millisecond}
}

// maxDiffItems 是单侧参与 Myers 搜索的行 / 字符数预检上限：超过后直接走保底结果，
// 避免超大输入在构造 trace / 输出保底序列时占用无界内存。
const maxDiffItems = 1_000_000

const (
	// defaultMaxLines 是默认单侧行数上限：超过后不切分也不比较（4 MiB 空行输入
	// 约 400 万行，旧实现会在切分与输出 Equal 行时分配数百 MiB）。
	defaultMaxLines = 200_000
	// lineCostBytes 保守估算一条 Line（Kind + 两个 string 头，64 位约 40 字节）。
	lineCostBytes = 40
	// lineIndexCostBytes 是 []string 行索引每个元素的 string 头开销（64 位 16 字节）。
	lineIndexCostBytes = 16
)

type limiter struct {
	deadline time.Time
	cells    int
	maxCells int
	bytes    int
	maxBytes int
	maxLines int
	limited  bool
}

func newLimiter(lim Limit) *limiter {
	def := DefaultLimit()
	if lim.MaxCells <= 0 {
		lim.MaxCells = def.MaxCells
	}
	if lim.MaxBytes <= 0 {
		lim.MaxBytes = def.MaxBytes
	}
	if lim.Timeout <= 0 {
		lim.Timeout = def.Timeout
	}
	if lim.MaxLines <= 0 {
		lim.MaxLines = def.MaxLines
	}
	return &limiter{deadline: time.Now().Add(lim.Timeout), maxCells: lim.MaxCells, maxBytes: lim.MaxBytes, maxLines: lim.MaxLines}
}

// reserveBytes 为行索引 / 输出 / trace 预留内存预算；超出时标记 limited。
func (l *limiter) reserveBytes(n int) bool {
	if n < 0 {
		n = 0
	}
	if l.bytes+n > l.maxBytes {
		l.limited = true
		return false
	}
	l.bytes += n
	return true
}

func (l *limiter) reserveLines(n int) bool {
	if n < 0 {
		n = 0
	}
	return l.reserveBytes(n * lineCostBytes)
}

func (l *limiter) over() bool {
	if l.limited {
		return true
	}
	if l.cells > l.maxCells || l.bytes > l.maxBytes || time.Now().After(l.deadline) {
		l.limited = true
	}
	return l.limited
}

// LinesGuard 是带资源上限的行级对比：先按 MaxLines 与内存预算检查行数 / 最坏
// 输出规模，超限时不切分直接返回 (nil, true)；进入比较后超过 MaxCells 或
// Timeout 时提前停下，返回保底差异（剩余部分全部标为删除 + 新增）并置 limited。
func LinesGuard(a, b string, lim Limit) (lines []Line, limited bool) {
	l := newLimiter(lim)
	al, bl, ok := splitLinesGuarded(a, b, l)
	if !ok {
		return nil, true
	}
	return diffSlicesGuardLim(al, bl, l)
}

func countLines(s string) int {
	if s == "" {
		return 0
	}
	// 逻辑行数：尾随换行不额外算一行（如 "a\n" 是 1 行、"\n" 是 1 个空行），
	// 与界面 / 文档“单侧 20 万行”的口径一致。
	n := strings.Count(s, "\n")
	if strings.HasSuffix(s, "\n") {
		n--
	}
	return n + 1
}

// splitElementCount 返回 splitLines 实际产生的元素数：尾随换行会多产生一个
// 空元素（"a\n" → ["a",""]），预检索引 / 输出成本时把这个元素也算进去，
// 避免低估内存。
func splitElementCount(s string) int {
	if s == "" {
		return 0
	}
	n := countLines(s)
	if strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

// splitLinesGuarded 在真正切分（strings.ReplaceAll / strings.Split）与预分配前
// 检查行数上限与「行索引 + 最坏输出行」的字节预算，避免大输入在切分阶段就
// 分配数百 MiB；通过后把行索引开销计入 limiter。
func splitLinesGuarded(a, b string, l *limiter) ([]string, []string, bool) {
	na, nb := countLines(a), countLines(b)
	if na > l.maxLines || nb > l.maxLines {
		l.limited = true
		return nil, nil, false
	}
	// 预算估算使用切分元素数（含尾随换行产生的空元素），口径比逻辑行数略大，
	// 不会低估实际分配。
	ea, eb := splitElementCount(a), splitElementCount(b)
	indexCost := (ea + eb) * lineIndexCostBytes
	worstOutput := (ea + eb) * lineCostBytes
	if l.bytes+indexCost+worstOutput > l.maxBytes {
		l.limited = true
		return nil, nil, false
	}
	if !l.reserveBytes(indexCost) {
		return nil, nil, false
	}
	al := splitLines(a)
	bl := splitLines(b)
	if actual := (len(al) + len(bl)) * lineIndexCostBytes; actual > indexCost {
		if !l.reserveBytes(actual - indexCost) {
			return nil, nil, false
		}
	}
	return al, bl, true
}

// CharsGuard 是带资源上限的字符级对比。
func CharsGuard(a, b string, lim Limit) (lines []Line, limited bool) {
	ar := make([]string, 0, len(a))
	for _, r := range a {
		ar = append(ar, string(r))
	}
	br := make([]string, 0, len(b))
	for _, r := range b {
		br = append(br, string(r))
	}
	return diffSlicesGuard(ar, br, lim)
}

func diffSlicesGuard(a, b []string, lim Limit) ([]Line, bool) {
	l := newLimiter(lim)
	if !l.reserveBytes((len(a) + len(b)) * lineIndexCostBytes) {
		return nil, true
	}
	return diffSlicesGuardLim(a, b, l)
}

// diffSlicesGuardLim 使用已初始化且计入了行索引开销的 limiter；输出行（含
// Equal 行）在分配前按最坏数量从预算中预留，超限时安全返回 nil, true。
func diffSlicesGuardLim(a, b []string, l *limiter) ([]Line, bool) {
	n, m := len(a), len(b)
	if n+m > maxDiffItems {
		if !l.reserveLines(n + m) {
			return nil, true
		}
		return fallbackLines(a, b), true
	}
	pre := 0
	for pre < n && pre < m && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < n-pre && suf < m-pre && a[n-1-suf] == b[m-1-suf] {
		suf++
	}
	outCap := n + m - pre - suf
	if !l.reserveLines(outCap) {
		return nil, true
	}
	out := make([]Line, 0, outCap)
	for i := 0; i < pre; i++ {
		out = append(out, Line{Equal, a[i], ""})
	}
	mid, limited := myersLimited(a[pre:n-suf], b[pre:m-suf], l)
	out = append(out, mid...)
	for i := n - suf; i < n; i++ {
		out = append(out, Line{Equal, a[i], ""})
	}
	return out, limited
}

func fallbackLines(a, b []string) []Line {
	out := make([]Line, 0, len(a)+len(b))
	for _, s := range a {
		out = append(out, Line{Del, s, ""})
	}
	for _, s := range b {
		out = append(out, Line{Add, s, ""})
	}
	return out
}

// traceBand 只保存第 d 轮开始前有效带 [start, start+len(xs)-1] 内的 v 值，
// 内存 O(d) 而不是 O(n+m)，整次搜索的 trace 占用从 O(D·N) 降为 O(D²)。
type traceBand struct {
	start int
	xs    []int
}

func (b traceBand) at(k int) int {
	i := k - b.start
	if i < 0 || i >= len(b.xs) {
		return 0
	}
	return b.xs[i]
}

// myersLimited 与 myers 相同，但带资源上限；超限时返回删除全部 + 新增全部的保底序列。
func myersLimited(a, b []string, l *limiter) ([]Line, bool) {
	n, m := len(a), len(b)
	if n == 0 {
		out := make([]Line, 0, m)
		for _, s := range b {
			out = append(out, Line{Add, s, ""})
		}
		return out, false
	}
	if m == 0 {
		out := make([]Line, 0, n)
		for _, s := range a {
			out = append(out, Line{Del, s, ""})
		}
		return out, false
	}
	fallback := func() ([]Line, bool) {
		out := make([]Line, 0, n+m)
		for _, s := range a {
			out = append(out, Line{Del, s, ""})
		}
		for _, s := range b {
			out = append(out, Line{Add, s, ""})
		}
		return out, true
	}
	// 先把 N+M 纳入预算预检：输入极大时直接保底，避免拆分与输出本身失控。
	if n+m > maxDiffItems {
		if !l.reserveLines(n + m) {
			return nil, true
		}
		return fallback()
	}
	max := n + m
	// 按 MaxCells 估算可承受的最大编辑距离 D（(D+1)^2 格）。
	maxD := max
	if l.maxCells > 0 {
		est := 1
		for est*est <= l.maxCells {
			est++
		}
		if d := est - 1; d < maxD {
			maxD = d
		}
	}
	offset := maxD
	v := make([]int, 2*maxD+3)
	// trace[d] 保存第 d 轮开始前的有效带（d>=1，宽度 2d-1）；回溯只用这些值。
	trace := make([]traceBand, maxD+1)
	dFound := 0
	found := false
	for d := 0; d <= maxD && !found; d++ {
		if l.over() {
			return fallback()
		}
		l.cells += 2*d + 1
		if d > 0 {
			width := 2*d - 1
			// int 在 64 位平台占 8 字节，按 8 字节精确计入内存预算。
			if l.bytes+width*8 > l.maxBytes {
				return fallback()
			}
			l.bytes += width * 8
			xs := make([]int, width)
			copy(xs, v[offset-(d-1):offset+d])
			trace[d] = traceBand{start: -(d - 1), xs: xs}
		}
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				dFound = d
				found = true
				break
			}
		}
	}
	if !found {
		return fallback()
	}
	x, y := n, m
	rev := make([]Line, 0, n+m)
	for d := dFound; d > 0; d-- {
		vPrev := trace[d]
		k := x - y
		var prevK int
		if k == -d || (k != d && vPrev.at(k-1) < vPrev.at(k+1)) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := vPrev.at(prevK)
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
			rev = append(rev, Line{Equal, a[x], ""})
		}
		if x == prevX {
			y--
			rev = append(rev, Line{Add, b[y], ""})
		} else {
			x--
			rev = append(rev, Line{Del, a[x], ""})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, Line{Equal, a[x], ""})
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev, false
}

// LinesGuardOpt 是带资源上限且支持忽略大小写 / 空白的行级对比。
func LinesGuardOpt(a, b string, opt Options, lim Limit) ([]Line, bool) {
	if !opt.IgnoreCase && !opt.IgnoreSpace {
		return LinesGuard(a, b, lim)
	}
	l := newLimiter(lim)
	al, bl, ok := splitLinesGuarded(a, b, l)
	if !ok {
		return nil, true
	}
	// 预留给映射后的输出（与 ops 等长的 Line）以及归一化键（大小不超过原文）。
	if !l.reserveBytes((len(al)+len(bl))*lineCostBytes) || !l.reserveBytes(len(a)+len(b)) {
		return nil, true
	}
	ka := make([]string, len(al))
	for i, line := range al {
		ka[i] = normalizeLine(line, opt)
	}
	kb := make([]string, len(bl))
	for i, line := range bl {
		kb[i] = normalizeLine(line, opt)
	}
	ops, limited := diffSlicesGuardLim(ka, kb, l)
	ia, ib := 0, 0
	out := make([]Line, 0, len(ops))
	for _, op := range ops {
		switch op.Kind {
		case Equal:
			out = append(out, Line{Kind: Equal, Text: al[ia], RightText: bl[ib]})
			ia++
			ib++
		case Del:
			out = append(out, Line{Del, al[ia], ""})
			ia++
		case Add:
			out = append(out, Line{Add, bl[ib], ""})
			ib++
		}
	}
	return out, limited
}

// WordsGuard 是带资源上限的词级对比；超时 / 超格数时同样返回整段删除 +
// 整段新增的保底序列并置 limited。原文大小写与空白处理口径与 Words 一致。
func WordsGuard(a, b string, opt Options, lim Limit) ([]Line, bool) {
	ad, bd, ka, kb := wordDiffInputs(a, b, opt)
	ops, limited := diffSlicesGuard(ka, kb, lim)
	return expandWordOps(ops, ad, bd), limited
}
