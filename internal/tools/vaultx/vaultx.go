// Package vaultx 实现本地密码箱：条目列表经 AES-256-GCM 加密后存全局
// 单文件，主口令派生密钥。纯函数 + 文件读写，不含 UI。
package vaultx

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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

// vaultFile 是加密文件的明文结构（序列化后再整体加密）。
type vaultFile struct {
	Sentinel string  `json:"sentinel"` // 固定哨兵：验证口令
	Entries  []Entry `json:"entries"`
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
	plain, err := cryptox.DecryptGCM(pass, string(data))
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
	plain, err := json.Marshal(vf)
	if err != nil {
		return err
	}
	enc, err := cryptox.EncryptGCM(pass, string(plain))
	if err != nil {
		return err
	}
	p, err := FilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	// 原子写：临时文件 + 改名，避免写一半损坏密码箱
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(enc), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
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
