//go:build !js

package ui

import (
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/vaultx"
)

// tLang 返回当前界面语言（vault 等页面的行内渲染用）。
func (a *App) tLang() i18n.Lang { return a.lang.Peek() }

// vaultUnlock 校验主口令并载入条目（已有密码箱）。
func (a *App) vaultUnlock() {
	pass := a.vaultPassIn.Peek()
	if pass == "" {
		a.vaultErrRaw = i18n.E("err.vault.pass_empty")
		a.vaultErr.Set(a.errText(a.vaultErrRaw))
		return
	}
	entries, err := platform.VaultLoad(pass)
	if err != nil {
		a.vaultErrRaw = err
		a.vaultErr.Set(a.errText(err))
		return
	}
	a.vaultUnlocked = true
	a.vaultPass = pass
	a.vaultEntries = entries
	a.vaultErrRaw = nil
	a.vaultErr.Set("")
	a.vaultPassIn.Set("")
	a.vaultRev.Set(a.vaultRev.Peek() + 1)
}

// vaultCreate 首次使用：创建主口令并写入空密码箱。
func (a *App) vaultCreate() {
	p1 := a.vaultNewPass.Peek()
	p2 := a.vaultNewPass2.Peek()
	if strings.TrimSpace(p1) == "" {
		a.vaultErrRaw = i18n.E("err.vault.pass_empty")
		a.vaultErr.Set(a.errText(a.vaultErrRaw))
		return
	}
	if n := len([]rune(p1)); n < vaultMinMasterLen {
		a.vaultErrRaw = i18n.E("err.vault.pass_short", vaultMinMasterLen, n)
		a.vaultErr.Set(a.errText(a.vaultErrRaw))
		return
	}
	if p1 != p2 {
		a.vaultErrRaw = i18n.E("err.vault.pass_mismatch")
		a.vaultErr.Set(a.errText(a.vaultErrRaw))
		return
	}
	if err := platform.VaultSave(p1, nil); err != nil {
		a.vaultErrRaw = err
		a.vaultErr.Set(a.errText(err))
		return
	}
	a.vaultUnlocked = true
	a.vaultPass = p1
	a.vaultEntries = nil
	a.vaultErrRaw = nil
	a.vaultErr.Set("")
	a.vaultNewPass.Set("")
	a.vaultNewPass2.Set("")
	a.vaultRev.Set(a.vaultRev.Peek() + 1)
}

// vaultLock 锁定密码箱：清空内存中的口令与条目。
func (a *App) vaultLock() {
	a.vaultUnlocked = false
	a.vaultPass = ""
	a.vaultEntries = nil
	a.vaultRevealed = map[string]bool{}
	a.vaultDeleteID = ""
	a.vaultSearch.Set("")
	a.vaultCloseForm()
	a.vaultErrRaw = nil
	a.vaultErr.Set("")
	a.vaultRev.Set(a.vaultRev.Peek() + 1)
}

// vaultOpenForm 打开新增（id 为空）或编辑（按 ID 载入）表单。
func (a *App) vaultOpenForm(id string) {
	a.vaultEditID = id
	a.vaultFormErr.Set("")
	a.vaultFormErrR = nil
	if id == "" {
		a.vaultFTitle.Set("")
		a.vaultFUser.Set("")
		a.vaultFPass.Set("")
		a.vaultFURL.Set("")
		a.vaultFNote.Set("")
	} else {
		for _, e := range a.vaultEntries {
			if e.ID == id {
				a.vaultFTitle.Set(e.Title)
				a.vaultFUser.Set(e.Username)
				a.vaultFPass.Set(e.Password)
				a.vaultFURL.Set(e.URL)
				a.vaultFNote.Set(e.Note)
				break
			}
		}
	}
	a.vaultFormOpen.Set(true)
}

// vaultCloseForm 关闭表单并清空输入。
func (a *App) vaultCloseForm() {
	a.vaultFormOpen.Set(false)
	a.vaultEditID = ""
	a.vaultFTitle.Set("")
	a.vaultFUser.Set("")
	a.vaultFPass.Set("")
	a.vaultFURL.Set("")
	a.vaultFNote.Set("")
	a.vaultFormErr.Set("")
	a.vaultFormErrR = nil
}

// vaultSaveEntry 校验表单并保存（新增或更新），随后立即写加密文件。
func (a *App) vaultSaveEntry() {
	e := vaultx.Entry{
		ID:       a.vaultEditID,
		Title:    a.vaultFTitle.Peek(),
		Username: a.vaultFUser.Peek(),
		Password: a.vaultFPass.Peek(),
		URL:      a.vaultFURL.Peek(),
		Note:     a.vaultFNote.Peek(),
	}
	entries, err := vaultx.Upsert(a.vaultEntries, e)
	if err != nil {
		a.vaultFormErrR = err
		a.vaultFormErr.Set(a.errText(err))
		return
	}
	if err := platform.VaultSave(a.vaultPass, entries); err != nil {
		a.vaultFormErrR = err
		a.vaultFormErr.Set(a.errText(err))
		return
	}
	a.vaultEntries = entries
	a.vaultFormErrR = nil
	if a.vaultDeleteID == e.ID {
		a.vaultDeleteID = ""
	}
	a.vaultCloseForm()
	a.vaultRev.Set(a.vaultRev.Peek() + 1)
}

// vaultDelete 删除条目并立即写加密文件。
func (a *App) vaultDelete(id string) {
	entries, ok := vaultx.Remove(a.vaultEntries, id)
	if !ok {
		return
	}
	if err := platform.VaultSave(a.vaultPass, entries); err != nil {
		a.vaultErrRaw = err
		a.vaultErr.Set(a.errText(err))
		return
	}
	a.vaultEntries = entries
	a.vaultErrRaw = nil
	a.vaultErr.Set("")
	delete(a.vaultRevealed, id)
	a.vaultRev.Set(a.vaultRev.Peek() + 1)
}

// vaultAskDelete 进入删除确认状态，不立即改动加密文件；UI 中展示确认条。
func (a *App) vaultAskDelete(id string) {
	if id == "" {
		return
	}
	a.vaultDeleteID = id
	a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
}

// vaultCancelDelete 取消待确认删除，保留条目。
func (a *App) vaultCancelDelete() {
	if a.vaultDeleteID == "" {
		return
	}
	a.vaultDeleteID = ""
	a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
}

// vaultConfirmDelete 仅在确认条对应的条目上执行删除；写入失败时由 vaultDelete
// 显示错误并保留旧条目，同时先清掉待确认状态避免界面残留。
func (a *App) vaultConfirmDelete(id string) {
	if a.vaultDeleteID != id {
		return
	}
	a.vaultDeleteID = ""
	a.vaultDelete(id)
}

// vaultClearSearch 清空筛选并取消待确认删除。
func (a *App) vaultClearSearch() {
	a.vaultDeleteID = ""
	a.vaultSearch.Set("")
	a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
}

// vaultToggleReveal 切换某条目密码的明文显示。
func (a *App) vaultToggleReveal(key string) {
	a.vaultRevealed[key] = !a.vaultRevealed[key]
	a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
}
