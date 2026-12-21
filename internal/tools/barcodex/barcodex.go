// Package barcodex 生成常用一维条形码（Code 128 自动切换 B/C 与 EAN-13），
// 输出模块序列、SVG 与 PNG。纯 Go 实现，不引第三方条码库。
package barcodex

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Symbology 是支持的条码制式。
type Symbology string

const (
	// Code128 支持可打印 ASCII（32–126），自动在 B/C 字符集间切换，数字串更紧凑。
	Code128 Symbology = "code128"
	// EAN13 支持 12 位（自动补校验位）或 13 位（校验位必须正确）数字。
	EAN13 Symbology = "ean13"
)

// MaxCode128Bytes 是 Code 128 内容的字节上限。Code 128 不适合承载超长文本：
// 过长内容既难被普通扫码枪可靠识别，也会让位图宽度与内存暴涨。
const MaxCode128Bytes = 512

// MaxPNGPixels 是 PNG 位图允许的最大像素数（800 万）。Code 128 达到 512 字符上限
// 时模块数约 5700，若同时用高模块宽度 / 高度会生成数千万像素的 RGBA（上百 MB），
// 因此 PNG 在分配位图前按总像素预算拒绝并提示降低尺寸；SVG 是矢量输出，不受此限。
const MaxPNGPixels = 8_000_000

// Symbologies 返回全部制式（界面下拉顺序）。
var Symbologies = []Symbology{Code128, EAN13}

// IsSymbology 报告字符串是否是支持的制式。
func IsSymbology(s string) bool {
	for _, v := range Symbologies {
		if string(v) == s {
			return true
		}
	}
	return false
}

// Pattern 是编码后的条码结构：Modules 中 true 为黑条、false 为空白（不含静区）。
type Pattern struct {
	Modules    []bool
	QuietLeft  int
	QuietRight int
}

// code128Patterns 是 Code 128 的 107 个符号图案（0–105 为 11 位，106 停止符为 13 位）。
// 每位 1 表示黑条、0 表示空白，均以黑条开始。
var code128Patterns = [107]string{
	"11011001100", "11001101100", "11001100110", "10010011000", "10010001100",
	"10001001100", "10011001000", "10011000100", "10001100100", "11001001000",
	"11001000100", "11000100100", "10110011100", "10011011100", "10011001110",
	"10111001100", "10011101100", "10011100110", "11001110010", "11001011100",
	"11001001110", "11011100100", "11001110100", "11101101110", "11101001100",
	"11100101100", "11100100110", "11101100100", "11100110100", "11100110010",
	"11011011000", "11011000110", "11000110110", "10100011000", "10001011000",
	"10001000110", "10110001000", "10001101000", "10001100010", "11010001000",
	"11000101000", "11000100010", "10110111000", "10110001110", "10001101110",
	"10111011000", "10111000110", "10001110110", "11101110110", "11010001110",
	"11000101110", "11011101000", "11011100010", "11011101110", "11101011000",
	"11101000110", "11100010110", "11101101000", "11101100010", "11100011010",
	"11101111010", "11001000010", "11110001010", "10100110000", "10100001100",
	"10010110000", "10010000110", "10000101100", "10000100110", "10110010000",
	"10110000100", "10011010000", "10011000010", "10000110100", "10000110010",
	"11000010010", "11001010000", "11110111010", "11000010100", "10001111010",
	"10100111100", "10010111100", "10010011110", "10111100100", "10011110100",
	"10011110010", "11110100100", "11110010100", "11110010010", "11011011110",
	"11011110110", "11110110110", "10101111000", "10100011110", "10001011110",
	"10111101000", "10111100010", "11110101000", "11110100010", "10111011110",
	"10111101110", "11101011110", "11110101110", "11010000100", "11010010000",
	"11010011100", "1100011101011",
}

const (
	code128StartB = 104
	code128StartC = 105
	code128CodeB  = 100
	code128CodeC  = 99
	code128Stop   = 106
)

// eanLP 是 EAN-13 左侧奇校验码（L）。
var eanLP = [10]string{
	"0001101", "0011001", "0010011", "0111101", "0100011",
	"0110001", "0101111", "0111011", "0110111", "0001011",
}

// eanRR 是 EAN-13 右侧偶校验码（R）。
var eanRR = [10]string{
	"1110010", "1100110", "1101100", "1000010", "1011100",
	"1001110", "1010000", "1000100", "1001000", "1110100",
}

// eanParity 是首位数字对应的左侧 6 位 L/G 排列（L 奇校验、G 为 R 反转）。
var eanParity = [10]string{
	"LLLLLL", "LLGLGG", "LLGGLG", "LLGGGL", "LGLLGG",
	"LGGLLG", "LGGGLL", "LGLGLG", "LGLGGL", "LGGLGL",
}

// Encode 按制式把内容编码成模块序列。
func Encode(content string, sym Symbology) (Pattern, error) {
	switch sym {
	case Code128:
		return encodeCode128(content)
	case EAN13:
		return encodeEAN13(content)
	default:
		return Pattern{}, i18n.E("err.barcode.symbology", string(sym))
	}
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func digitRun(s string) int {
	n := 0
	for n < len(s) && isDigit(s[n]) {
		n++
	}
	return n
}

func encodeCode128(s string) (Pattern, error) {
	if s == "" {
		return Pattern{}, i18n.E("err.barcode.empty")
	}
	if len(s) > MaxCode128Bytes {
		return Pattern{}, i18n.E("err.barcode.too_long", MaxCode128Bytes, len(s))
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 32 || s[i] > 126 {
			return Pattern{}, i18n.E("err.barcode.code128_ascii", i+1)
		}
	}
	var values []int
	allDigits := digitRun(s) == len(s)
	if allDigits && len(s) >= 2 && len(s)%2 == 0 {
		values = append(values, code128StartC)
		for i := 0; i < len(s); i += 2 {
			values = append(values, int(s[i]-'0')*10+int(s[i+1]-'0'))
		}
	} else {
		values = append(values, code128StartB)
		setB := true
		for i := 0; i < len(s); {
			if !setB {
				if i+1 < len(s) && isDigit(s[i]) && isDigit(s[i+1]) {
					values = append(values, int(s[i]-'0')*10+int(s[i+1]-'0'))
					i += 2
					continue
				}
				values = append(values, code128CodeB)
				setB = true
				continue
			}
			if isDigit(s[i]) {
				if r := digitRun(s[i:]); r >= 4 {
					if r%2 == 1 {
						values = append(values, int(s[i]-32))
						i++
					}
					values = append(values, code128CodeC)
					setB = false
					continue
				}
			}
			values = append(values, int(s[i]-32))
			i++
		}
	}
	sum := values[0]
	for i := 1; i < len(values); i++ {
		sum += values[i] * i
	}
	values = append(values, sum%103, code128Stop)

	var b strings.Builder
	for _, v := range values {
		b.WriteString(code128Patterns[v])
	}
	return Pattern{Modules: bitsFromString(b.String()), QuietLeft: 10, QuietRight: 10}, nil
}

// EAN13CheckDigit 计算前 12 位数字的校验位（第 13 位）。
func EAN13CheckDigit(first12 string) (int, error) {
	if len(first12) != 12 {
		return 0, i18n.E("err.barcode.ean_digits")
	}
	sum := 0
	for i := 0; i < 12; i++ {
		if !isDigit(first12[i]) {
			return 0, i18n.E("err.barcode.ean_digits")
		}
		d := int(first12[i] - '0')
		if i%2 == 0 {
			sum += d
		} else {
			sum += 3 * d
		}
	}
	return (10 - sum%10) % 10, nil
}

func encodeEAN13(content string) (Pattern, error) {
	if len(content) != 12 && len(content) != 13 {
		return Pattern{}, i18n.E("err.barcode.ean_digits")
	}
	for i := 0; i < len(content); i++ {
		if !isDigit(content[i]) {
			return Pattern{}, i18n.E("err.barcode.ean_digits")
		}
	}
	code := content
	if len(code) == 12 {
		check, _ := EAN13CheckDigit(code)
		code += strconv.Itoa(check)
	} else {
		want, _ := EAN13CheckDigit(code[:12])
		if got := int(code[12] - '0'); got != want {
			return Pattern{}, i18n.E("err.barcode.ean_checksum", want)
		}
	}
	// EAN-13 首位数字不单独占符号，而是通过左侧 6 位的 L/G 奇偶排列表达。
	var b strings.Builder
	b.WriteString("101")
	for i := 1; i <= 6; i++ {
		d := code[i] - '0'
		if eanParity[code[0]-'0'][i-1] == 'G' {
			b.WriteString(reverseString(eanRR[d]))
		} else {
			b.WriteString(eanLP[d])
		}
	}
	b.WriteString("01010")
	for i := 7; i <= 12; i++ {
		b.WriteString(eanRR[code[i]-'0'])
	}
	b.WriteString("101")
	return Pattern{Modules: bitsFromString(b.String()), QuietLeft: 11, QuietRight: 7}, nil
}

func reverseString(s string) string {
	b := []byte(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}

func bitsFromString(s string) []bool {
	out := make([]bool, len(s))
	for i := 0; i < len(s); i++ {
		out[i] = s[i] == '1'
	}
	return out
}

func normalizeSize(module, height int) (int, int) {
	if module <= 0 {
		module = 2
	}
	if module > 12 {
		module = 12
	}
	if height <= 0 {
		height = 80
	}
	if height < 24 {
		height = 24
	}
	if height > 400 {
		height = 400
	}
	return module, height
}

// NormalizeSize 暴露实际生效的模块宽度 / 高度，供界面元信息与真实输出保持一致。
func NormalizeSize(module, height int) (int, int) { return normalizeSize(module, height) }

// barRuns 把模块序列按连续的 1/0 分段，返回每段的起始模块与长度以及是否为黑条。
func barRuns(p Pattern) []struct {
	Start, Len int
	Bar        bool
} {
	total := p.QuietLeft + len(p.Modules) + p.QuietRight
	var runs []struct {
		Start, Len int
		Bar        bool
	}
	i := 0
	for i < total {
		bar := i >= p.QuietLeft && i < p.QuietLeft+len(p.Modules) && p.Modules[i-p.QuietLeft]
		j := i + 1
		for j < total {
			next := j >= p.QuietLeft && j < p.QuietLeft+len(p.Modules) && p.Modules[j-p.QuietLeft]
			if next != bar {
				break
			}
			j++
		}
		runs = append(runs, struct {
			Start, Len int
			Bar        bool
		}{Start: i, Len: j - i, Bar: bar})
		i = j
	}
	return runs
}

// SVG 生成矢量条码（白底黑条，静区已包含在宽度内）。
func SVG(content string, sym Symbology, module, height int) (string, error) {
	pat, err := Encode(content, sym)
	if err != nil {
		return "", err
	}
	module, height = normalizeSize(module, height)
	total := pat.QuietLeft + len(pat.Modules) + pat.QuietRight
	w := total * module
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="`)
	b.WriteString(strconv.Itoa(w))
	b.WriteString(`" height="`)
	b.WriteString(strconv.Itoa(height))
	b.WriteString(`" viewBox="0 0 `)
	b.WriteString(strconv.Itoa(w))
	b.WriteByte(' ')
	b.WriteString(strconv.Itoa(height))
	b.WriteString(`" shape-rendering="crispEdges"><rect width="`)
	b.WriteString(strconv.Itoa(w))
	b.WriteString(`" height="`)
	b.WriteString(strconv.Itoa(height))
	b.WriteString(`" fill="#ffffff"/>`)
	for _, r := range barRuns(pat) {
		if !r.Bar {
			continue
		}
		b.WriteString(`<rect x="`)
		b.WriteString(strconv.Itoa(r.Start * module))
		b.WriteString(`" y="0" width="`)
		b.WriteString(strconv.Itoa(r.Len * module))
		b.WriteString(`" height="`)
		b.WriteString(strconv.Itoa(height))
		b.WriteString(`" fill="#000000"/>`)
	}
	b.WriteString(`</svg>`)
	return b.String(), nil
}

// PNG 生成位图条码（白底黑条，静区已包含在宽度内）。
func PNG(content string, sym Symbology, module, height int) ([]byte, error) {
	pat, err := Encode(content, sym)
	if err != nil {
		return nil, err
	}
	module, height = normalizeSize(module, height)
	total := pat.QuietLeft + len(pat.Modules) + pat.QuietRight
	width := total * module
	if int64(width)*int64(height) > MaxPNGPixels {
		return nil, i18n.E("err.barcode.too_large", width, height, MaxPNGPixels/1_000_000)
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	white := color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	black := color.RGBA{A: 0xff}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, white)
		}
	}
	for _, r := range barRuns(pat) {
		if !r.Bar {
			continue
		}
		for y := 0; y < height; y++ {
			for x := r.Start * module; x < (r.Start+r.Len)*module; x++ {
				img.SetRGBA(x, y, black)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
