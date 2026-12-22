// Package idgen 生成常用的分布式 / 随机标识：UUID v4（纯随机）、UUID v7（时间有序）、
// ULID（Crockford Base32 时间有序）与 NanoID（可配置长度的 URL 安全随机串）。
package idgen

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Kind 是标识类型。
type Kind string

const (
	// UUIDv4 是 RFC 9562 随机 UUID（原「哈希与生成」页的「生成 UUID」入口，拆页后归到这里）。
	UUIDv4 Kind = "uuid4"
	// UUIDv7 是 RFC 9562 时间有序 UUID（毫秒时间戳 + 随机位）。
	UUIDv7 Kind = "uuid7"
	// ULID 是 26 位 Crockford Base32 标识（48 位毫秒时间戳 + 80 位随机数）。
	ULID Kind = "ulid"
	// NanoID 是 URL 安全随机串（默认 21 位，64 字符字母表）。
	NanoID Kind = "nanoid"
)

// Kinds 返回全部类型（界面下拉顺序）。
var Kinds = []Kind{UUIDv4, UUIDv7, ULID, NanoID}

// IsKind 报告字符串是否是支持的类型。
func IsKind(s string) bool {
	for _, k := range Kinds {
		if string(k) == s {
			return true
		}
	}
	return false
}

// 数量与长度边界。
const (
	MinCount       = 1
	MaxCount       = 100
	MinNanoLength  = 1
	MaxNanoLength  = 128
	DefaultNanoLen = 21
	DefaultAlpha   = "_-0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
)

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// Options 是生成参数。
type Options struct {
	Kind   Kind
	Count  int
	Length int    // 仅 NanoID 使用；0 表示默认 21
	Alpha  string // 仅 NanoID 使用；空表示默认 URL 安全字母表
	// Lowercase 为 true 时把 ULID 输出转为小写（NanoID 字母表与 UUID v7 已自带大小写，不受影响）。
	Lowercase bool
}

// Generate 用系统加密随机源生成一批标识。
func Generate(opt Options) ([]string, error) {
	return GenerateAt(opt, time.Now(), rand.Reader)
}

// GenerateAt 使用指定时间与随机源生成标识（便于测试确定性）。
func GenerateAt(opt Options, now time.Time, r io.Reader) ([]string, error) {
	if !IsKind(string(opt.Kind)) {
		return nil, i18n.E("err.id.kind", string(opt.Kind))
	}
	if opt.Count < MinCount || opt.Count > MaxCount {
		return nil, i18n.E("err.id.count", MinCount, MaxCount)
	}
	alpha := opt.Alpha
	length := opt.Length
	if opt.Kind == NanoID {
		if length == 0 {
			length = DefaultNanoLen
		}
		if length < MinNanoLength || length > MaxNanoLength {
			return nil, i18n.E("err.id.length", MinNanoLength, MaxNanoLength)
		}
		if alpha == "" {
			alpha = DefaultAlpha
		}
		if !utf8.ValidString(alpha) {
			return nil, i18n.E("err.id.alphabet_utf8")
		}
		// 字母表长度按 Unicode 字符（rune）计，支持中文 / emoji 等多字节字母表。
		if n := utf8.RuneCountInString(alpha); n < 2 || n > 255 {
			return nil, i18n.E("err.id.alphabet")
		}
	}
	out := make([]string, 0, opt.Count)
	ms := now.UnixMilli()
	for i := 0; i < opt.Count; i++ {
		var id string
		var err error
		switch opt.Kind {
		case UUIDv4:
			id, err = uuidV4(r)
		case UUIDv7:
			id, err = uuidV7(ms, r)
		case ULID:
			id, err = ulid(ms, r)
			if err == nil && opt.Lowercase {
				id = strings.ToLower(id)
			}
		case NanoID:
			id, err = nanoID(length, alpha, r)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

func formatUUID(h string) string {
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// uuidV4 生成随机 UUID：16 个随机字节，版本位 0100、变体位 10xx。
func uuidV4(r io.Reader) (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return "", i18n.E("err.id.random", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return formatUUID(hex.EncodeToString(b[:])), nil
}

func uuidV7(ms int64, r io.Reader) (string, error) {
	var b [16]byte
	u := uint64(ms)
	b[0] = byte(u >> 40)
	b[1] = byte(u >> 32)
	b[2] = byte(u >> 24)
	b[3] = byte(u >> 16)
	b[4] = byte(u >> 8)
	b[5] = byte(u)
	if _, err := io.ReadFull(r, b[6:]); err != nil {
		return "", i18n.E("err.id.random", err)
	}
	// 版本 7（0111）与 RFC 4122 变体（10xx）。
	b[6] = (b[6] & 0x0f) | 0x70
	b[8] = (b[8] & 0x3f) | 0x80
	return formatUUID(hex.EncodeToString(b[:])), nil
}

func ulid(ms int64, r io.Reader) (string, error) {
	var b [16]byte
	u := uint64(ms)
	b[0] = byte(u >> 40)
	b[1] = byte(u >> 32)
	b[2] = byte(u >> 24)
	b[3] = byte(u >> 16)
	b[4] = byte(u >> 8)
	b[5] = byte(u)
	if _, err := io.ReadFull(r, b[6:]); err != nil {
		return "", i18n.E("err.id.random", err)
	}
	// 把 128 位按 5 位一组从高位到低位编码成 26 个 Crockford 字符（首字符含 2 个前导 0）。
	n := new(big.Int).SetBytes(b[:])
	var out [26]byte
	mask := big.NewInt(31)
	for i := 25; i >= 0; i-- {
		d := new(big.Int).And(n, mask).Int64()
		out[i] = crockford[d]
		n.Rsh(n, 5)
	}
	return string(out[:]), nil
}

func nanoID(length int, alphabet string, r io.Reader) (string, error) {
	// 按 rune 采样（长度也按 rune 计），避免把多字节字母表按字节索引切成非法 UTF-8。
	// 拒绝采样避免取模偏差：只接受 < 256 - (256 % n) 的随机字节。
	choices := []rune(alphabet)
	alphaLen := len(choices)
	limit := 256 - (256 % alphaLen)
	out := make([]rune, 0, length)
	buf := make([]byte, 32)
	for len(out) < length {
		n, err := r.Read(buf)
		for _, c := range buf[:n] {
			if int(c) < limit {
				out = append(out, choices[int(c)%len(choices)])
				if len(out) == length {
					break
				}
			}
		}
		if len(out) == length {
			break
		}
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return "", i18n.E("err.id.random", err)
		}
	}
	return string(out), nil
}

// Format 生成可直接展示的一行一个结果（与界面一致）。
func Format(ids []string) string { return strings.Join(ids, "\n") }

// KindLabelKey 返回类型对应的文案 key。
func KindLabelKey(k Kind) string {
	switch k {
	case UUIDv4:
		return "id.kind_uuid4"
	case UUIDv7:
		return "id.kind_uuid7"
	case ULID:
		return "id.kind_ulid"
	case NanoID:
		return "id.kind_nanoid"
	}
	return fmt.Sprintf("id.kind_%s", k)
}
