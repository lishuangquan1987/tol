//go:build !js

package platform

import (
	"os"
	"path/filepath"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/vaultx"
)

// VaultFilePath 返回密码箱全局文件路径（用户配置目录 / tol / vault.enc）。
func VaultFilePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tol", "vault.enc"), nil
}

// VaultExists 报告密码箱文件是否已存在（区分首次创建与解锁）。
func VaultExists() bool {
	p, err := VaultFilePath()
	if err != nil {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.Size() > 0
}

// VaultLoad 用主口令解锁并返回全部条目。口令错误 / 文件损坏返回 vaultx.ErrLocked；
// 文件不存在或为空视为空密码箱（首次使用）；旧格式成功解锁后尽力透明迁移。
func VaultLoad(pass string) ([]vaultx.Entry, error) {
	if pass == "" {
		return nil, i18n.E("err.vault.pass_empty")
	}
	p, err := VaultFilePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return []vaultx.Entry{}, nil
		}
		return nil, i18n.E("err.vault.read", err)
	}
	entries, legacy, err := vaultx.Decode(pass, data)
	if err != nil {
		return nil, err
	}
	if legacy {
		_ = VaultSave(pass, entries)
	}
	return entries, nil
}

// VaultSave 加密并整体覆盖写入全部条目。加密在 vaultx 纯函数完成，本层只负责
// 路径与原子写入（同目录随机临时文件 0600、fsync 后改名）。
func VaultSave(pass string, entries []vaultx.Entry) error {
	data, err := vaultx.Encode(pass, entries)
	if err != nil {
		return err
	}
	p, err := VaultFilePath()
	if err != nil {
		return err
	}
	return writeVaultAtomic(p, data)
}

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
