// Package vaultx 实现密码箱的纯函数核心：条目校验 / 搜索 / 增删与
// AES-256-GCM 加密信封编解码（PBKDF2-HMAC-SHA256 + 随机盐）。不直接碰文件系统，
// 文件路径与原子写入归 internal/platform；本包可在无文件系统的 WASM 环境编译。
package vaultx

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/cryptox"
)

// Entry 是密码箱里的一条凭据。
type Entry struct {
	ID        string `json:"id"`        // 随机 ID（增删改的稳定键）
	Title     string `json:"title"`     // 条目名称（必填）
	Username  string `json:"username"`  // 用户名 / 账号
	Password  string `json:"password"`  // 密码 / 密钥
	URL       string `json:"url"`       // 网址
	Note      string `json:"note"`      // 备注
	UpdatedAt string `json:"updatedAt"` // 最后修改时间（RFC3339）
}

// sentinel 是写入文件头的哨兵明文：解锁时用它验证主口令是否正确。
const sentinel = "tol-vault-ok-v1"

// 版本化加密信封参数。v2 用随机盐 + PBKDF2-HMAC-SHA256（600k 次）派生 256 位
// 密钥，再用 AES-256-GCM 认证加密；AAD 绑定版本 / KDF / 迭代次数，篡改头参数
// 会直接认证失败。旧版 base64(nonce||密文||tag) 文件仍可解锁，并在成功后迁移。
const (
	vaultMagic         = "tol-vault-v2"
	vaultVersion       = 2
	vaultKDF           = "pbkdf2-sha256"
	vaultKDFIterations = 600_000
	vaultMinIterations = 100_000
	vaultMaxIterations = 2_000_000
	vaultSaltLen       = 16
)

// vaultFile 是加密文件的明文结构（序列化后再整体加密）。
type vaultFile struct {
	Sentinel string  `json:"sentinel"` // 固定哨兵：验证口令
	Entries  []Entry `json:"entries"`
}

// vaultEnvelope 是 v2 加密文件的外层明文信封；条目内容只在 Ciphertext 里。
type vaultEnvelope struct {
	Magic      string `json:"magic"`
	Version    int    `json:"version"`
	KDF        string `json:"kdf"`
	Iterations int    `json:"iterations"`
	Salt       string `json:"salt"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

// MaxEntries / MaxFieldLen 是资源上限：防止异常输入撑爆加密文件。
const (
	MaxEntries  = 500
	MaxFieldLen = 4096
	MaxNoteLen  = 8192
)

// ErrLocked 是口令错误 / 文件损坏时的统一错误（UI 按语言渲染）。
var ErrLocked = i18n.E("err.vault.locked")

// Encode 校验条目列表并加密为 v2 信封字节；不触碰文件系统。
func Encode(pass string, entries []Entry) ([]byte, error) {
	if pass == "" {
		return nil, i18n.E("err.vault.pass_empty")
	}
	if len(entries) > MaxEntries {
		return nil, i18n.E("err.vault.too_many", MaxEntries)
	}
	for _, e := range entries {
		if err := validateEntry(e); err != nil {
			return nil, err
		}
	}
	vf := vaultFile{Sentinel: sentinel, Entries: entries}
	plain, err := json.Marshal(vf)
	if err != nil {
		return nil, err
	}
	enc, err := encodeVault(pass, plain)
	if err != nil {
		return nil, err
	}
	return []byte(enc), nil
}

// Decode 用主口令解密 v2 / 旧版信封字节并返回条目。legacy=true 表示旧格式，
// 调用方可尽力重新 Encode 迁移；空字节视为空密码箱。
func Decode(pass string, data []byte) (entries []Entry, legacy bool, err error) {
	if pass == "" {
		return nil, false, i18n.E("err.vault.pass_empty")
	}
	if len(data) == 0 {
		return []Entry{}, false, nil
	}
	plain, legacy, err := decodeVault(pass, string(data))
	if err != nil {
		return nil, false, ErrLocked
	}
	var vf vaultFile
	if err := json.Unmarshal([]byte(plain), &vf); err != nil || vf.Sentinel != sentinel {
		return nil, false, ErrLocked
	}
	return vf.Entries, legacy, nil
}

func vaultAAD(version int, kdf string, iterations int) []byte {
	return []byte(fmt.Sprintf("tol-vault:%d:%s:%d", version, kdf, iterations))
}

func encodeVault(pass string, plain []byte) (string, error) {
	salt := make([]byte, vaultSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, pass, salt, vaultKDFIterations, 32)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nil, nonce, plain, vaultAAD(vaultVersion, vaultKDF, vaultKDFIterations))
	env := vaultEnvelope{
		Magic:      vaultMagic,
		Version:    vaultVersion,
		KDF:        vaultKDF,
		Iterations: vaultKDFIterations,
		Salt:       base64.StdEncoding.EncodeToString(salt),
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(sealed),
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// decodeVault 解析 v2 信封或旧版 cryptox 密文。legacy=true 表示旧格式。
func decodeVault(pass, raw string) (plain []byte, legacy bool, err error) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "{") {
		var env vaultEnvelope
		if e := json.Unmarshal([]byte(trimmed), &env); e != nil {
			return nil, false, ErrLocked
		}
		if env.Magic != vaultMagic || env.Version != vaultVersion || env.KDF != vaultKDF ||
			env.Iterations < vaultMinIterations || env.Iterations > vaultMaxIterations {
			return nil, false, ErrLocked
		}
		salt, e1 := base64.StdEncoding.DecodeString(env.Salt)
		nonce, e2 := base64.StdEncoding.DecodeString(env.Nonce)
		sealed, e3 := base64.StdEncoding.DecodeString(env.Ciphertext)
		if e1 != nil || e2 != nil || e3 != nil || len(salt) != vaultSaltLen || len(sealed) == 0 {
			return nil, false, ErrLocked
		}
		key, e := pbkdf2.Key(sha256.New, pass, salt, env.Iterations, 32)
		if e != nil {
			return nil, false, ErrLocked
		}
		block, e := aes.NewCipher(key)
		if e != nil {
			return nil, false, ErrLocked
		}
		gcm, e := cipher.NewGCM(block)
		if e != nil {
			return nil, false, ErrLocked
		}
		if len(nonce) != gcm.NonceSize() {
			return nil, false, ErrLocked
		}
		plain, e = gcm.Open(nil, nonce, sealed, vaultAAD(env.Version, env.KDF, env.Iterations))
		if e != nil {
			return nil, false, ErrLocked
		}
		return plain, false, nil
	}
	// 兼容旧版 cryptox 密文：base64(nonce || 密文 || tag)。
	legacyPlain, e := cryptox.DecryptGCM(pass, trimmed)
	if e != nil {
		return nil, false, ErrLocked
	}
	return []byte(legacyPlain), true, nil
}

// NewID 生成条目 ID（随机 hex）。
func NewID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// Upsert 新增或更新一条（按 ID 匹配；无 ID 自动生成），并打上修改时间。
func Upsert(entries []Entry, e Entry) ([]Entry, error) {
	if err := validateEntry(e); err != nil {
		return nil, err
	}
	if e.ID == "" {
		e.ID = NewID()
	}
	if e.UpdatedAt == "" {
		e.UpdatedAt = time.Now().Format(time.RFC3339)
	}
	for i := range entries {
		if entries[i].ID == e.ID {
			entries[i] = e
			return entries, nil
		}
	}
	if len(entries) >= MaxEntries {
		return nil, i18n.E("err.vault.too_many", MaxEntries)
	}
	return append(entries, e), nil
}

// Remove 按 ID 删除一条；找不到返回原切片与 false。
func Remove(entries []Entry, id string) ([]Entry, bool) {
	for i := range entries {
		if entries[i].ID == id {
			return append(entries[:i], entries[i+1:]...), true
		}
	}
	return entries, false
}

// Search 按关键字过滤条目（匹配标题 / 用户名 / URL / 备注，大小写不敏感）。
func Search(entries []Entry, keyword string) []Entry {
	kw := lower(keyword)
	if kw == "" {
		return entries
	}
	var out []Entry
	for _, e := range entries {
		if contains(lower(e.Title), kw) || contains(lower(e.Username), kw) ||
			contains(lower(e.URL), kw) || contains(lower(e.Note), kw) {
			out = append(out, e)
		}
	}
	return out
}

func lower(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

func contains(s, sub string) bool {
	if sub == "" {
		return true
	}
	return stringsIndex(s, sub) >= 0
}

func stringsIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func validateEntry(e Entry) error {
	if e.Title == "" {
		return i18n.E("err.vault.title_required")
	}
	if len(e.Title) > MaxFieldLen || len(e.Username) > MaxFieldLen ||
		len(e.Password) > MaxFieldLen || len(e.URL) > MaxFieldLen {
		return i18n.E("err.vault.field_too_long", MaxFieldLen)
	}
	if len(e.Note) > MaxNoteLen {
		return i18n.E("err.vault.note_too_long", MaxNoteLen)
	}
	return nil
}
