package qrx

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/lishuangquan1987/tol/internal/gbk"
	"github.com/lishuangquan1987/tol/internal/i18n"
	qrcodegen "github.com/lishuangquan1987/tol/internal/tools/qrcodegen"
)

// MaxDecodePixels 是二维码解码允许的最大图片像素数（4000 万）。在完整解码
// （分配整张图的像素缓冲）之前先用 image.DecodeConfig 读取头部并校验，超过时
// 返回本地化的 err.qr.decode_too_large，避免超大截图 / 像素炸弹耗尽内存。
const MaxDecodePixels = 40_000_000

// Decode 从图片字节（PNG / JPEG / GIF）中识别二维码并返回内容。
func Decode(data []byte) ([]string, error) {
	if len(data) == 0 {
		return nil, i18n.E("err.qr.decode_empty")
	}
	// 先只读图片头做像素预算检查，再完整解码。
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, i18n.E("err.qr.decode_image", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, i18n.E("err.qr.decode_image", "invalid image dimensions")
	}
	// 用除法比较避免极端宽高相乘时 int64 溢出绕过预算。
	if cfg.Width > MaxDecodePixels/cfg.Height {
		return nil, i18n.E("err.qr.decode_too_large", cfg.Width, cfg.Height, MaxDecodePixels/1_000_000)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, i18n.E("err.qr.decode_image", err)
	}
	return DecodeImage(img)
}

// DecodeImage 从已解码的图像中识别二维码。支持屏幕截图这类清晰、可旋转的图片。
func DecodeImage(img image.Image) ([]string, error) {
	if img == nil {
		return nil, i18n.E("err.qr.decode_empty")
	}
	// 太大的图先缩小，避免在 WebAssembly 里逐像素扫描太慢。
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, i18n.E("err.qr.decode_image", "empty image")
	}
	if maxSide := maxInt(w, h); maxSide > 1600 {
		scale := 1600.0 / float64(maxSide)
		nw := maxInt(1, int(float64(w)*scale))
		nh := maxInt(1, int(float64(h)*scale))
		img = scaleNearest(img, nw, nh)
		b = img.Bounds()
		w, h = b.Dx(), b.Dy()
	}
	lum := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bb, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			lum[y*w+x] = uint8((r*299 + g*587 + bb*114) / 1000 >> 8)
		}
	}
	// 先试全局 Otsu 阈值；失败再试自适应阈值，适配照片与不均匀光照。
	methods := []func([]uint8, int, int) []bool{otsuBinarize, adaptiveBinarize}
	var lastErr error
	for _, binFn := range methods {
		bin := binFn(lum, w, h)
		texts, err := decodeBinary(bin, w, h)
		if err == nil && len(texts) > 0 {
			return texts, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, i18n.E("err.qr.decode_not_found")
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// otsuBinarize 用 Otsu 最大类间方差法求全局阈值；true 表示黑色模块。
func otsuBinarize(lum []uint8, w, h int) []bool {
	var hist [256]int
	for _, v := range lum {
		hist[v]++
	}
	total := len(lum)
	var sum float64
	for i := 0; i < 256; i++ {
		sum += float64(i) * float64(hist[i])
	}
	var sumB, wB float64
	maxVar := -1.0
	threshold := 128
	for t := 0; t < 256; t++ {
		wB += float64(hist[t])
		if wB == 0 {
			continue
		}
		wF := float64(total) - wB
		if wF == 0 {
			break
		}
		sumB += float64(t) * float64(hist[t])
		mB := sumB / wB
		mF := (sum - sumB) / wF
		v := wB * wF * (mB - mF) * (mB - mF)
		if v > maxVar {
			maxVar = v
			threshold = t
		}
	}
	out := make([]bool, len(lum))
	for i, v := range lum {
		out[i] = int(v) <= threshold
	}
	return out
}

// adaptiveBinarize 用积分图做局部均值阈值（窗口约 1/8 图宽），适合光照不均的照片。
func adaptiveBinarize(lum []uint8, w, h int) []bool {
	integral := make([]int, (w+1)*(h+1))
	for y := 0; y < h; y++ {
		rowSum := 0
		for x := 0; x < w; x++ {
			rowSum += int(lum[y*w+x])
			integral[(y+1)*(w+1)+x+1] = integral[y*(w+1)+x+1] + rowSum
		}
	}
	win := maxInt(15, minInt(w, h)/8)
	if win%2 == 0 {
		win++
	}
	half := win / 2
	out := make([]bool, len(lum))
	for y := 0; y < h; y++ {
		y0, y1 := maxInt(0, y-half), minInt(h-1, y+half)
		for x := 0; x < w; x++ {
			x0, x1 := maxInt(0, x-half), minInt(w-1, x+half)
			sum := integral[(y1+1)*(w+1)+x1+1] - integral[y0*(w+1)+x1+1] - integral[(y1+1)*(w+1)+x0] + integral[y0*(w+1)+x0]
			area := (x1 - x0 + 1) * (y1 - y0 + 1)
			mean := float64(sum) / float64(area)
			out[y*w+x] = float64(lum[y*w+x]) < mean*0.92
		}
	}
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func absF(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// matchFinder 检查 5 段游程（黑 白 黑 白 黑）是否符合 1:1:3:1:1 比例。
func matchFinder(lens [5]int) bool {
	total := lens[0] + lens[1] + lens[2] + lens[3] + lens[4]
	if total < 7 || lens[0] == 0 || lens[1] == 0 || lens[2] == 0 || lens[3] == 0 || lens[4] == 0 {
		return false
	}
	u := float64(total) / 7.0
	tol := u * 0.75
	if absF(float64(lens[0])-u) > tol || absF(float64(lens[1])-u) > tol || absF(float64(lens[3])-u) > tol || absF(float64(lens[4])-u) > tol {
		return false
	}
	return absF(float64(lens[2])-3*u) <= tol*2
}

type finderCand struct {
	x, y, ms float64
	count    int
}

func addFinder(cands *[]finderCand, x, y, ms float64) {
	for i := range *cands {
		c := &(*cands)[i]
		dist := math.Hypot(c.x-x, c.y-y)
		if dist <= math.Max(2*ms, 4) {
			n := float64(c.count)
			c.x = (c.x*n + x) / (n + 1)
			c.y = (c.y*n + y) / (n + 1)
			c.ms = (c.ms*n + ms) / (n + 1)
			c.count++
			return
		}
	}
	*cands = append(*cands, finderCand{x: x, y: y, ms: ms, count: 1})
}

func verticalCheck(bin []bool, w, h int, x, startY int) (float64, int, bool) {
	if x < 0 || x >= w || startY < 0 || startY >= h || !bin[startY*w+x] {
		return 0, 0, false
	}
	y := startY
	cUp := 0
	for y >= 0 && bin[y*w+x] {
		cUp++
		y--
	}
	wUp := 0
	for y >= 0 && !bin[y*w+x] {
		wUp++
		y--
	}
	bUp := 0
	for y >= 0 && bin[y*w+x] {
		bUp++
		y--
	}
	yy := startY + 1
	cDown := 0
	for yy < h && bin[yy*w+x] {
		cDown++
		yy++
	}
	wDown := 0
	for yy < h && !bin[yy*w+x] {
		wDown++
		yy++
	}
	bDown := 0
	for yy < h && bin[yy*w+x] {
		bDown++
		yy++
	}
	centerTotal := cUp + cDown
	lens := [5]int{bUp, wUp, centerTotal, wDown, bDown}
	if !matchFinder(lens) {
		return 0, 0, false
	}
	centerY := float64(startY-cUp+1) + float64(centerTotal)/2.0
	total := lens[0] + lens[1] + lens[2] + lens[3] + lens[4]
	return centerY, total, true
}

func findFinders(bin []bool, w, h int) []finderCand {
	var cands []finderCand
	for y := 0; y < h; y++ {
		// 收集这一行的游程
		type run struct {
			black      bool
			start, len int
		}
		var runs []run
		x := 0
		for x < w {
			c := bin[y*w+x]
			x0 := x
			for x < w && bin[y*w+x] == c {
				x++
			}
			runs = append(runs, run{black: c, start: x0, len: x - x0})
		}
		for i := 0; i+4 < len(runs); i++ {
			if !runs[i].black || runs[i+1].black || !runs[i+2].black || runs[i+3].black || !runs[i+4].black {
				continue
			}
			lens := [5]int{runs[i].len, runs[i+1].len, runs[i+2].len, runs[i+3].len, runs[i+4].len}
			if !matchFinder(lens) {
				continue
			}
			cx := float64(runs[i+2].start) + float64(runs[i+2].len)/2
			xi := int(cx)
			if xi < 0 || xi >= w {
				continue
			}
			cy, total, ok := verticalCheck(bin, w, h, xi, y)
			if !ok {
				continue
			}
			addFinder(&cands, cx, cy, float64(total)/7.0)
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].count > cands[j].count })
	if len(cands) > 16 {
		cands = cands[:16]
	}
	return cands
}

type point struct{ x, y float64 }

type finderTriple struct {
	tl, tr, bl point
	ms         float64
	area       float64
}

func chooseTriple(cands []finderCand) (finderTriple, bool) {
	var best finderTriple
	found := false
	for i := 0; i < len(cands); i++ {
		for j := i + 1; j < len(cands); j++ {
			for k := j + 1; k < len(cands); k++ {
				pts := [3]point{{cands[i].x, cands[i].y}, {cands[j].x, cands[j].y}, {cands[k].x, cands[k].y}}
				msAvg := (cands[i].ms + cands[j].ms + cands[k].ms) / 3
				// 找到直角顶点
				bestV := -1
				bestCos := 1.0
				for v := 0; v < 3; v++ {
					a, b := pts[(v+1)%3], pts[(v+2)%3]
					ux, uy := a.x-pts[v].x, a.y-pts[v].y
					vx, vy := b.x-pts[v].x, b.y-pts[v].y
					la, lb := math.Hypot(ux, uy), math.Hypot(vx, vy)
					if la < 1 || lb < 1 {
						continue
					}
					c := math.Abs(ux*vx+uy*vy) / (la * lb)
					if c < bestCos {
						bestCos = c
						bestV = v
					}
				}
				if bestV < 0 || bestCos > 0.25 {
					continue
				}
				tl := pts[bestV]
				p1, p2 := pts[(bestV+1)%3], pts[(bestV+2)%3]
				l1 := math.Hypot(p1.x-tl.x, p1.y-tl.y)
				l2 := math.Hypot(p2.x-tl.x, p2.y-tl.y)
				if l1 < 7*msAvg || l2 < 7*msAvg {
					continue
				}
				if absF(l1-l2)/math.Max(l1, l2) > 0.2 {
					continue
				}
				// 模块尺寸一致性
				mss := [3]float64{cands[i].ms, cands[j].ms, cands[k].ms}
				mn, mx := mss[0], mss[0]
				for _, m := range mss[1:] {
					if m < mn {
						mn = m
					}
					if m > mx {
						mx = m
					}
				}
				if mx > mn*1.35 {
					continue
				}
				cross := (p1.x-tl.x)*(p2.y-tl.y) - (p1.y-tl.y)*(p2.x-tl.x)
				tr, bl := p1, p2
				if cross < 0 {
					tr, bl = p2, p1
					cross = -cross
				}
				area := cross / 2
				if !found || area > best.area {
					found = true
					best = finderTriple{tl: tl, tr: tr, bl: bl, ms: msAvg, area: area}
				}
			}
		}
	}
	return best, found
}

func sampleMatrix(bin []bool, w, h int, t finderTriple) ([][]bool, int) {
	dTop := math.Hypot(t.tr.x-t.tl.x, t.tr.y-t.tl.y)
	dLeft := math.Hypot(t.bl.x-t.tl.x, t.bl.y-t.tl.y)
	avgDist := (dTop + dLeft) / 2
	// 估计模块数（两定位点中心相距 dim-7 个模块）
	estimate := avgDist/t.ms + 7
	v := int(math.Round((estimate - 17) / 4))
	if v < 1 {
		v = 1
	}
	if v > 40 {
		v = 40
	}
	dim := 4*v + 17
	mods := float64(dim - 7)
	if mods <= 0 {
		return nil, 0
	}
	ux, uy := (t.tr.x-t.tl.x)/mods, (t.tr.y-t.tl.y)/mods
	vx, vy := (t.bl.x-t.tl.x)/mods, (t.bl.y-t.tl.y)/mods
	m := make([][]bool, dim)
	for r := 0; r < dim; r++ {
		m[r] = make([]bool, dim)
		for c := 0; c < dim; c++ {
			x := t.tl.x + (float64(c)+0.5-3.5)*ux + (float64(r)+0.5-3.5)*vx
			y := t.tl.y + (float64(c)+0.5-3.5)*uy + (float64(r)+0.5-3.5)*vy
			m[r][c] = samplePoint(bin, w, h, x, y, ux, uy, vx, vy)
		}
	}
	return m, dim
}

func samplePoint(bin []bool, w, h int, x, y, ux, uy, vx, vy float64) bool {
	samples := [5]bool{}
	pts := [5][2]float64{{x, y}, {x + ux*0.22, y + uy*0.22}, {x - ux*0.22, y - uy*0.22}, {x + vx*0.22, y + vy*0.22}, {x - vx*0.22, y - vy*0.22}}
	dark := 0
	for i, p := range pts {
		xi, yi := int(math.Round(p[0])), int(math.Round(p[1]))
		if xi >= 0 && xi < w && yi >= 0 && yi < h && bin[yi*w+xi] {
			samples[i] = true
			dark++
		}
	}
	return dark >= 3
}

func decodeBinary(bin []bool, w, h int) ([]string, error) {
	cands := findFinders(bin, w, h)
	if len(cands) < 3 {
		return nil, i18n.E("err.qr.decode_not_found")
	}
	t, ok := chooseTriple(cands)
	if !ok {
		return nil, i18n.E("err.qr.decode_not_found")
	}
	m, dim := sampleMatrix(bin, w, h, t)
	if m == nil {
		return nil, i18n.E("err.qr.decode_not_found")
	}
	version := (dim - 17) / 4
	if version < 1 || version > 40 {
		return nil, i18n.E("err.qr.decode_not_found")
	}
	level, mask, ok := readFormat(m, dim)
	if !ok {
		return nil, i18n.E("err.qr.decode_format")
	}
	groups, ok := qrcodegen.Layout(version, levelOf(level))
	if !ok {
		return nil, i18n.E("err.qr.decode_format")
	}
	funcMask := buildFunctionMask(dim, version)
	codewords := readCodewords(m, dim, funcMask, mask)
	// 计算总码字数并校验
	totalCW := 0
	for _, g := range groups {
		totalCW += g.NumBlocks * g.NumCodewords
	}
	if len(codewords) < totalCW {
		return nil, i18n.E("err.qr.decode_damaged")
	}
	codewords = codewords[:totalCW]
	dataBytes, err := deinterleaveAndCorrect(codewords, groups, version, level)
	if err != nil {
		return nil, err
	}
	text, err := decodeSegments(dataBytes, version)
	if err != nil {
		return nil, err
	}
	if text == "" {
		return nil, i18n.E("err.qr.decode_empty_result")
	}
	return []string{text}, nil
}

// 预计算 32 个格式信息码字（5 位数据 + 10 位 BCH 校验）。
var formatCodewords = func() [32]int {
	var out [32]int
	for data := 0; data < 32; data++ {
		v := data << 10
		rem := v
		for bit := 14; bit >= 10; bit-- {
			if rem&(1<<bit) != 0 {
				rem ^= 0x537 << (bit - 10)
			}
		}
		out[data] = v | rem
	}
	return out
}()

func bitDiffer(a, b int) int {
	d := a ^ b
	n := 0
	for d != 0 {
		n += d & 1
		d >>= 1
	}
	return n
}

func decodeFormatWord(raw int) (level string, mask int, ok bool) {
	masked := raw ^ 0x5412
	bestData := -1
	bestDist := 99
	for data, cw := range formatCodewords {
		d := bitDiffer(masked, cw)
		if d < bestDist {
			bestDist = d
			bestData = data
		}
	}
	if bestDist > 3 || bestData < 0 {
		return "", 0, false
	}
	levelBits := (bestData >> 3) & 3
	mask = bestData & 7
	switch levelBits {
	case 0:
		level = "M"
	case 1:
		level = "L"
	case 2:
		level = "H"
	case 3:
		level = "Q"
	}
	return level, mask, true
}

func readFormat(m [][]bool, dim int) (string, int, bool) {
	// 副本 1：围绕左上定位图案
	raw1 := 0
	read := func(x, y int) {
		bit := 0
		if y >= 0 && y < dim && x >= 0 && x < dim && m[y][x] {
			bit = 1
		}
		raw1 = (raw1 << 1) | bit
	}
	for i := 0; i < 6; i++ {
		read(i, 8)
	}
	read(7, 8)
	read(8, 8)
	read(8, 7)
	for j := 5; j >= 0; j-- {
		read(8, j)
	}
	if lvl, mask, ok := decodeFormatWord(raw1); ok {
		return lvl, mask, true
	}
	// 副本 2：右上 + 左下
	raw2 := 0
	read2 := func(x, y int) {
		bit := 0
		if y >= 0 && y < dim && x >= 0 && x < dim && m[y][x] {
			bit = 1
		}
		raw2 = (raw2 << 1) | bit
	}
	for i := dim - 1; i >= dim-7; i-- {
		read2(8, i)
	}
	for j := dim - 8; j < dim; j++ {
		read2(j, 8)
	}
	if lvl, mask, ok := decodeFormatWord(raw2); ok {
		return lvl, mask, true
	}
	// 兜底：反转位序再试（不同标准表述的位序差异）
	rev := func(v int) int {
		r := 0
		for i := 0; i < 15; i++ {
			r = (r << 1) | (v & 1)
			v >>= 1
		}
		return r
	}
	if lvl, mask, ok := decodeFormatWord(rev(raw1)); ok {
		return lvl, mask, true
	}
	if lvl, mask, ok := decodeFormatWord(rev(raw2)); ok {
		return lvl, mask, true
	}
	return "", 0, false
}

// buildFunctionMask 标记所有功能图形所在的模块（true 表示非数据区）。
func buildFunctionMask(dim, version int) [][]bool {
	fm := make([][]bool, dim)
	for i := range fm {
		fm[i] = make([]bool, dim)
	}
	markRect := func(r0, c0, r1, c1 int) {
		for r := r0; r <= r1; r++ {
			for c := c0; c <= c1; c++ {
				if r >= 0 && r < dim && c >= 0 && c < dim {
					fm[r][c] = true
				}
			}
		}
	}
	// 三个定位图案 + 分隔符 + 格式信息区
	markRect(0, 0, 8, 8)
	markRect(0, dim-8, 8, dim-1)
	markRect(dim-8, 0, dim-1, 8)
	// 时序图案
	markRect(6, 0, 6, dim-1)
	markRect(0, 6, dim-1, 6)
	// 暗模块
	fm[dim-8][8] = true
	// 对齐图案
	centers := qrcodegen.AlignmentCenters(version)
	for _, r := range centers {
		for _, c := range centers {
			if (r == 6 && c == 6) || (r == 6 && c == dim-7) || (r == dim-7 && c == 6) {
				continue
			}
			markRect(r-2, c-2, r+2, c+2)
		}
	}
	// 版本信息（版本 >= 7）
	if version >= 7 {
		markRect(0, dim-11, 5, dim-9)
		markRect(dim-11, 0, dim-9, 5)
	}
	return fm
}

func maskAt(mask, r, c int) bool {
	switch mask {
	case 0:
		return (r+c)%2 == 0
	case 1:
		return r%2 == 0
	case 2:
		return c%3 == 0
	case 3:
		return (r+c)%3 == 0
	case 4:
		return (r/2+c/3)%2 == 0
	case 5:
		return (r*c)%2+(r*c)%3 == 0
	case 6:
		return ((r*c)%2+(r*c)%3)%2 == 0
	case 7:
		return ((r+c)%2+(r*c)%3)%2 == 0
	}
	return false
}

func readCodewords(m [][]bool, dim int, fm [][]bool, mask int) []byte {
	var bits []byte
	up := true
	for col := dim - 1; col > 0; col -= 2 {
		if col == 6 {
			col--
		}
		for i := 0; i < dim; i++ {
			r := i
			if up {
				r = dim - 1 - i
			}
			for j := 0; j < 2; j++ {
				c := col - j
				if c < 0 || fm[r][c] {
					continue
				}
				bit := m[r][c] != maskAt(mask, r, c)
				bits = append(bits, boolBit(bit))
			}
		}
		up = !up
	}
	out := make([]byte, len(bits)/8)
	for i := 0; i+8 <= len(bits); i += 8 {
		var b byte
		for j := 0; j < 8; j++ {
			b <<= 1
			b |= bits[i+j]
		}
		out[i/8] = b
	}
	return out
}

func boolBit(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// ---------- Reed-Solomon 纠错（GF(256)，本原多项式 0x11D） ----------

var (
	gfExp [512]byte
	gfLog [256]byte
)

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		gfExp[i] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11D
		}
	}
	for i := 255; i < 512; i++ {
		gfExp[i] = gfExp[i-255]
	}
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

func gfDiv(a, b byte) byte {
	if a == 0 {
		return 0
	}
	return gfExp[(int(gfLog[a])-int(gfLog[b])+255)%255]
}

func gfInv(a byte) byte {
	if a == 0 {
		return 0
	}
	return gfExp[255-int(gfLog[a])]
}

func gfPow(a byte, e int) byte {
	if a == 0 {
		return 0
	}
	e %= 255
	if e < 0 {
		e += 255
	}
	return gfExp[(int(gfLog[a])*e)%255]
}

// rsCorrect 对有 nsym 个校验字节的码字（data+ecc）做纠错，返回纠正后的数据部分。
func rsCorrect(codeword []byte, dataLen int) ([]byte, bool) {
	n := len(codeword)
	nsym := n - dataLen
	if nsym <= 0 {
		return codeword[:dataLen], true
	}
	// 计算校验子 S_k = R(alpha^k)
	syn := make([]byte, nsym)
	hasErr := false
	for k := 0; k < nsym; k++ {
		a := gfExp[k%255]
		var s byte
		for _, c := range codeword {
			s = gfMul(s, a) ^ c
		}
		syn[k] = s
		if s != 0 {
			hasErr = true
		}
	}
	if !hasErr {
		return codeword[:dataLen], true
	}
	// Berlekamp-Massey 求错误位置多项式 C(x) = 1 + C1 x + ...
	C := []byte{1}
	B := []byte{1}
	L := 0
	m := 1
	b := byte(1)
	for nn := 0; nn < nsym; nn++ {
		d := syn[nn]
		for i := 1; i <= L && i < len(C); i++ {
			d ^= gfMul(C[i], syn[nn-i])
		}
		if d == 0 {
			m++
			continue
		}
		T := append([]byte(nil), C...)
		coef := gfMul(d, gfInv(b))
		if len(C) < len(B)+m {
			C = append(C, make([]byte, len(B)+m-len(C))...)
		}
		for i := 0; i < len(B); i++ {
			C[i+m] ^= gfMul(coef, B[i])
		}
		if 2*L <= nn {
			L = nn + 1 - L
			B = T
			b = d
			m = 1
		} else {
			m++
		}
	}
	if L == 0 || L > nsym/2 {
		return nil, false
	}
	// Chien 搜索：找 C(x) = 0 的根
	errPos := make([]int, 0, L)
	for pos := 0; pos < n; pos++ {
		// x = alpha^{-(n-1-pos)}
		x := gfPow(2, -(n - 1 - pos))
		// 计算 C(x)
		var v byte
		pow := byte(1)
		for i := 0; i < len(C); i++ {
			v ^= gfMul(C[i], pow)
			pow = gfMul(pow, x)
		}
		if v == 0 {
			errPos = append(errPos, pos)
		}
	}
	if len(errPos) != L {
		return nil, false
	}
	// 计算错误估值多项式 Omega(x) = S(x)*C(x) mod x^nsym
	omega := make([]byte, nsym)
	for i := 0; i < nsym; i++ {
		var v byte
		for j := 0; j <= i && j < len(C); j++ {
			v ^= gfMul(C[j], syn[i-j])
		}
		omega[i] = v
	}
	// Λ'(x)：特征 2 下只保留奇数次项
	deriv := make([]byte, len(C))
	for i := 1; i < len(C); i++ {
		if i%2 == 1 {
			deriv[i-1] = C[i]
		}
	}
	out := append([]byte(nil), codeword...)
	for _, pos := range errPos {
		xInv := gfPow(2, -(n - 1 - pos))
		// 计算 Omega(xInv)
		var ov byte
		pow := byte(1)
		for _, c := range omega {
			ov ^= gfMul(c, pow)
			pow = gfMul(pow, xInv)
		}
		// 计算 Λ'(xInv)
		var dv byte
		pow = 1
		for _, c := range deriv {
			dv ^= gfMul(c, pow)
			pow = gfMul(pow, xInv)
		}
		if dv == 0 {
			return nil, false
		}
		X := gfPow(2, n-1-pos)
		// e = X * Omega(X^-1) / Λ'(X^-1)
		mag := gfDiv(gfMul(X, ov), dv)
		out[pos] ^= mag
	}
	// 校验纠正结果
	for k := 0; k < nsym; k++ {
		a := gfExp[k%255]
		var s byte
		for _, c := range out {
			s = gfMul(s, a) ^ c
		}
		if s != 0 {
			return nil, false
		}
	}
	return out[:dataLen], true
}

func deinterleaveAndCorrect(codewords []byte, groups []qrcodegen.BlockGroup, version int, level string) ([]byte, error) {
	type blk struct {
		dataLen int
		eccLen  int
		data    []byte
		ecc     []byte
	}
	var blocks []blk
	for _, g := range groups {
		for i := 0; i < g.NumBlocks; i++ {
			blocks = append(blocks, blk{dataLen: g.NumDataCodewords, eccLen: g.NumCodewords - g.NumDataCodewords})
		}
	}
	maxData, maxECC := 0, 0
	for _, b := range blocks {
		if b.dataLen > maxData {
			maxData = b.dataLen
		}
		if b.eccLen > maxECC {
			maxECC = b.eccLen
		}
	}
	// 数据码字交错：按列依次分给各块
	idx := 0
	for i := 0; i < maxData; i++ {
		for bi := range blocks {
			if i < blocks[bi].dataLen {
				if idx >= len(codewords) {
					return nil, i18n.E("err.qr.decode_damaged")
				}
				blocks[bi].data = append(blocks[bi].data, codewords[idx])
				idx++
			}
		}
	}
	// 校验码字交错
	for i := 0; i < maxECC; i++ {
		for bi := range blocks {
			if i < blocks[bi].eccLen {
				if idx >= len(codewords) {
					return nil, i18n.E("err.qr.decode_damaged")
				}
				blocks[bi].ecc = append(blocks[bi].ecc, codewords[idx])
				idx++
			}
		}
	}
	var out []byte
	for bi, b := range blocks {
		cw := append(append([]byte(nil), b.data...), b.ecc...)
		fixed, ok := rsCorrect(cw, b.dataLen)
		if !ok {
			// 纠错失败时保留未纠正的数据，交给后续解析（可能仍然可读）
			if len(out) == 0 {
				return nil, i18n.E("err.qr.decode_damaged")
			}
			fixed = b.data
		}
		_ = bi
		out = append(out, fixed...)
	}
	return out, nil
}

// ---------- 解析数据段 ----------

type bitReader struct {
	data []byte
	bit  int
}

func (r *bitReader) remaining() int { return len(r.data)*8 - r.bit }

func (r *bitReader) read(n int) (int, bool) {
	if n < 0 || r.remaining() < n {
		return 0, false
	}
	v := 0
	for i := 0; i < n; i++ {
		byteIdx := r.bit / 8
		bitIdx := 7 - r.bit%8
		v = (v << 1) | int((r.data[byteIdx]>>uint(bitIdx))&1)
		r.bit++
	}
	return v, true
}

func decodeSegments(data []byte, version int) (string, error) {
	br := &bitReader{data: data}
	var out strings.Builder
	rangeIdx := 0
	if version >= 10 {
		rangeIdx = 1
	}
	if version >= 27 {
		rangeIdx = 2
	}
	numBits := [3]int{10, 12, 14}
	alnumBits := [3]int{9, 11, 13}
	byteBits := [3]int{8, 16, 16}
	const alnumChars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"
	for br.remaining() >= 4 {
		mode, ok := br.read(4)
		if !ok {
			break
		}
		switch mode {
		case 0: // 结束符
			if out.Len() == 0 {
				return "", i18n.E("err.qr.decode_empty_result")
			}
			return out.String(), nil
		case 1: // 数字
			cnt, ok := br.read(numBits[rangeIdx])
			if !ok {
				return "", i18n.E("err.qr.decode_damaged")
			}
			for cnt >= 3 {
				v, ok := br.read(10)
				if !ok || v >= 1000 {
					return "", i18n.E("err.qr.decode_damaged")
				}
				out.WriteString(pad3(v))
				cnt -= 3
			}
			if cnt == 2 {
				v, ok := br.read(7)
				if !ok || v >= 100 {
					return "", i18n.E("err.qr.decode_damaged")
				}
				out.WriteString(pad2(v))
			} else if cnt == 1 {
				v, ok := br.read(4)
				if !ok || v >= 10 {
					return "", i18n.E("err.qr.decode_damaged")
				}
				out.WriteByte(byte('0' + v))
			}
		case 2: // 字母数字
			cnt, ok := br.read(alnumBits[rangeIdx])
			if !ok {
				return "", i18n.E("err.qr.decode_damaged")
			}
			for cnt >= 2 {
				v, ok := br.read(11)
				if !ok || v >= 45*45 {
					return "", i18n.E("err.qr.decode_damaged")
				}
				out.WriteByte(alnumChars[v/45])
				out.WriteByte(alnumChars[v%45])
				cnt -= 2
			}
			if cnt == 1 {
				v, ok := br.read(6)
				if !ok || v >= 45 {
					return "", i18n.E("err.qr.decode_damaged")
				}
				out.WriteByte(alnumChars[v])
			}
		case 4: // 字节
			cnt, ok := br.read(byteBits[rangeIdx])
			if !ok {
				return "", i18n.E("err.qr.decode_damaged")
			}
			bs := make([]byte, 0, cnt)
			for i := 0; i < cnt; i++ {
				v, ok := br.read(8)
				if !ok {
					return "", i18n.E("err.qr.decode_damaged")
				}
				bs = append(bs, byte(v))
			}
			out.WriteString(decodeBytes(bs))
		case 7: // ECI：读取分配编号并忽略（后续字节按 UTF-8 解释）
			first, ok := br.read(8)
			if !ok {
				return "", i18n.E("err.qr.decode_damaged")
			}
			if first&0x80 != 0 {
				if first&0x40 != 0 {
					if _, ok := br.read(16); !ok {
						return "", i18n.E("err.qr.decode_damaged")
					}
				} else {
					if _, ok := br.read(8); !ok {
						return "", i18n.E("err.qr.decode_damaged")
					}
				}
			}
		case 5: // FNC1（第一位置）：无附加位
		case 9: // FNC1（第二位置）：后跟 8 位应用指示符，必须消费掉
			if _, ok := br.read(8); !ok {
				return "", i18n.E("err.qr.decode_damaged")
			}
		case 8: // 汉字（Shift JIS）模式：暂不支持解码
			// 不静默跳过 13 位/字符的码点（那会返回截断 / 空内容并假装成功）。
			return "", i18n.E("err.qr.decode_unsupported", 8)
		default:
			// 未知 / 不支持的段模式（结构化追加、ECI 之外的模式等）明确报错，
			// 不能把已解析的前缀当作完整结果返回。
			return "", i18n.E("err.qr.decode_unsupported", mode)
		}
	}
	if out.Len() == 0 {
		return "", i18n.E("err.qr.decode_empty_result")
	}
	return out.String(), nil
}

func decodeBytes(bs []byte) string {
	if utf8.Valid(bs) {
		return string(bs)
	}
	if dec := gbk.Decode(bs); utf8.Valid(dec) {
		return string(dec)
	}
	// 最后兜底：把非法 UTF-8 字节按 Latin-1 保留，避免丢失信息
	var b strings.Builder
	for _, c := range bs {
		b.WriteRune(rune(c))
	}
	return b.String()
}

func pad3(v int) string {
	return string([]byte{byte('0' + v/100), byte('0' + (v/10)%10), byte('0' + v%10)})
}

func pad2(v int) string {
	return string([]byte{byte('0' + v/10), byte('0' + v%10)})
}

// scaleNearest 用双线性近似（最近邻权重）缩小图像，避免依赖 x/image。
func scaleNearest(src image.Image, w, h int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := b.Min.Y + y*sh/h
		for x := 0; x < w; x++ {
			sx := b.Min.X + x*sw/w
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}
