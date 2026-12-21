// Package vaultx 实现本地密码箱：条目列表经 AES-256-GCM 加密后存全局
// 单文件，主口令经 PBKDF2-HMAC-SHA256 + 随机盐派生密钥。纯函数 + 文件读写，不含 UI。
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
	"os"
	"path/filepath"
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

// FilePath 返回密码箱全局文件路径（用户配置目录 / tol / vault.enc）。
func FilePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tol", "vault.enc"), nil
}

// Exists 报告密码箱文件是否已存在（区分首次创建与解锁）。
func Exists() bool {
	p, err := FilePath()
	if err != nil {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.Size() > 0
}

// Load 用主口令解锁并返回全部条目。口令错误 / 文件损坏返回 ErrLocked。
// 文件不存在视为空密码箱（首次使用）。
func Load(pass string) ([]Entry, error) {
	if pass == "" {
		return nil, i18n.E("err.vault.pass_empty")
	}
	p, err := FilePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return []Entry{}, nil // 首次使用：空密码箱
		}
		return nil, i18n.E("err.vault.read", err)
	}
	if len(data) == 0 {
		return []Entry{}, nil
	}
	plain, legacy, err := decodeVault(pass, string(data))
	if err != nil {
		return nil, ErrLocked
	}
	var vf vaultFile
	if err := json.Unmarshal([]byte(plain), &vf); err != nil {
		return nil, ErrLocked
	}
	if vf.Sentinel != sentinel {
		return nil, ErrLocked
	}
	if legacy {
		// 旧格式成功解锁后尽力透明迁移到 v2；写失败不影响本次读取。
		_ = writeVault(pass, vf)
	}
	return vf.Entries, nil
}

// Save 用主口令加密并写入全部条目（整体覆盖写）。
func Save(pass string, entries []Entry) error {
	if pass == "" {
		return i18n.E("err.vault.pass_empty")
	}
	if len(entries) > MaxEntries {
		return i18n.E("err.vault.too_many", MaxEntries)
	}
	for _, e := range entries {
		if err := validateEntry(e); err != nil {
			return err
		}
	}
	vf := vaultFile{Sentinel: sentinel, Entries: entries}
	return writeVault(pass, vf)
}

// writeVault 加密并原子写入 v2 信封。
func writeVault(pass string, vf vaultFile) error {
	plain, err := json.Marshal(vf)
	if err != nil {
		return err
	}
	enc, err := encodeVault(pass, plain)
	if err != nil {
		return err
	}
	p, err := FilePath()
	if err != nil {
		return err
	}
	return writeVaultAtomic(p, []byte(enc))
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

// writeVaultAtomic 用同目录随机临时文件 0600 写入、fsync 后原子改名。
func writeVaultAtomic(p string, data []byte) error {
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".vault-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	renamed := false
	defer func() {
		if !renamed {
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		return err
	}
	renamed = true
	// 目录 fsync 在 Unix 保证改名落盘；Windows 不支持打开目录时忽略。
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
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
