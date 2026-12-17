// Package gbk 提供精简的 GBK ↔ UTF-8 转换（不依赖 x/text，控制 wasm 体积）。
// 双字节区映射表由 x/text 的 GBK 表离线生成（见 table.go）。
package gbk

import (
	"bytes"
	"compress/flate"
	"errors"
	"io"
	"strings"
	"sync"
	"unicode/utf8"
)

var (
	decOnce  sync.Once
	decTable []rune
)

func buildDec() {
	decTable = make([]rune, 23940)
	prev := rune(0)
	i := 0
	r := flate.NewReader(bytes.NewReader([]byte(gbkDeltaDeflated)))
	data, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil {
		return
	}
	for pos := 0; pos < len(data) && i < len(decTable); {
		z := 0
		shift := 0
		for {
			if pos >= len(data) {
				break
			}
			c := int(data[pos])
			pos++
			z |= (c & 0x7F) << shift
			if c < 0x80 {
				break
			}
			shift += 7
		}
		if z == 0 {
			decTable[i] = 0
		} else {
			z--
			var d rune
			if z%2 == 0 {
				d = rune(z / 2)
			} else {
				d = -rune((z + 1) / 2)
			}
			prev += d
			decTable[i] = prev
		}
		i++
	}
}

// Decode 把 GBK 字节解码为 UTF-8；非法字节替换为 U+FFFD。
func Decode(data []byte) []byte {
	decOnce.Do(buildDec)
	if utf8.Valid(data) && !hasGBKHigh(data) {
		return data
	}
	out := make([]byte, 0, len(data)*2)
	for i := 0; i < len(data); i++ {
		c := data[i]
		if c < 0x80 {
			out = append(out, c)
			continue
		}
		if c == 0x80 {
			out = utf8.AppendRune(out, '€')
			continue
		}
		if i+1 >= len(data) {
			out = utf8.AppendRune(out, utf8.RuneError)
			break
		}
		t := data[i+1]
		if t < 0x40 || t > 0xFE || t == 0x7F {
			out = utf8.AppendRune(out, utf8.RuneError)
			continue
		}
		idx := (int(c)-0x81)*190 + int(t-0x40)
		if t > 0x7F {
			idx--
		}
		if idx < 0 || idx >= len(decTable) {
			out = utf8.AppendRune(out, utf8.RuneError)
			continue
		}
		r := decTable[idx]
		if r == 0 {
			out = utf8.AppendRune(out, utf8.RuneError)
		} else {
			out = utf8.AppendRune(out, r)
		}
		i++
	}
	return out
}

// hasGBKHigh 判断是否含 GBK 高字节（用于决定是否需要转码）。
func hasGBKHigh(data []byte) bool {
	for _, b := range data {
		if b >= 0x80 {
			return true
		}
	}
	return false
}

// DecodeString 把按 GBK 解释的字节串解码为 UTF-8 文本。
func DecodeString(s string) string { return string(Decode([]byte(s))) }

var (
	once     sync.Once
	encTable map[rune]uint16
)

func buildEnc() {
	decOnce.Do(buildDec)
	encTable = make(map[rune]uint16, 24000)
	encTable['€'] = 0x80
	idx := 0
	for lead := 0x81; lead <= 0xFE; lead++ {
		for trail := 0x40; trail <= 0xFE; trail++ {
			if trail == 0x7F {
				continue
			}
			r := decTable[idx]
			if r != 0 {
				encTable[r] = uint16(lead)<<8 | uint16(trail)
			}
			idx++
		}
	}
}

// ErrNotRepresentable 表示文本中有 GBK 无法表示的字符。
var ErrNotRepresentable = errors.New("gbk: rune not representable")

// Encode 把 UTF-8 文本编码为 GBK 字节；无法表示的字符返回错误。
func Encode(s string) ([]byte, error) {
	once.Do(buildEnc)
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r < 0x80 {
			out = append(out, byte(r))
			continue
		}
		if r == utf8.RuneError {
			return nil, ErrNotRepresentable
		}
		code, ok := encTable[r]
		if !ok {
			return nil, ErrNotRepresentable
		}
		if code <= 0xFF {
			out = append(out, byte(code))
		} else {
			out = append(out, byte(code>>8), byte(code))
		}
	}
	return out, nil
}

// ValidGBK 粗略判断字节串是否全部由合法 GBK 序列组成。
func ValidGBK(data []byte) bool {
	for i := 0; i < len(data); i++ {
		c := data[i]
		if c < 0x80 {
			continue
		}
		if c == 0x80 {
			continue
		}
		if i+1 >= len(data) {
			return false
		}
		t := data[i+1]
		if t < 0x40 || t > 0xFE || t == 0x7F {
			return false
		}
		i++
	}
	return true
}

var _ = strings.Builder{}
