//go:build !js

package ui

import (
	"strings"
	"time"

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
	a.vaultImportOpen.Set(false)
	a.vaultResetImport()
	a.vaultNotices = nil
	a.vaultErrRaw = nil
	a.vaultErr.Set("")
	a.vaultRev.Set(a.vaultRev.Peek() + 1)
}

// vaultOpenForm 打开新增（id 为空）或编辑（按 ID 载入）表单。
func (a *App) vaultOpenForm(id string) {
	// 新增 / 编辑表单与导入卡片互斥，避免两个主按钮同时竞争列表上方位置。
	if a.vaultImportOpen.Peek() {
		a.vaultCloseImport()
	}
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

// vaultStartRestore 在尚未创建本地密码箱时打开「从 TOL 备份恢复」卡片。
func (a *App) vaultStartRestore() {
	a.vaultImportSrc.Set(vaultImportSrcTOL)
	a.vaultImportOpen.Set(true)
	a.vaultResetImport()
	a.vaultErrRaw = nil
	a.vaultErr.Set("")
	a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
	a.vaultRev.Set(a.vaultRev.Peek() + 1)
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

// 文件对话框桩：测试替换为内存实现，不弹真实对话框、不写磁盘。
var (
	vaultPickFileData = platform.PickFileData
	vaultSaveFile     = platform.SaveFile
)

// vaultImportFilters 按来源给文件对话框的过滤器（来源决定过滤器与报错措辞，解析仍按表头别名对列）。
func vaultImportFilters(src int) []platform.FileFilter {
	switch src {
	case vaultImportSrcTOL:
		return []platform.FileFilter{{Name: "TOL", Exts: []string{"enc"}}}
	case vaultImportSrcBitwarden:
		return []platform.FileFilter{{Name: "Bitwarden", Exts: []string{"csv", "json"}}}
	default:
		return []platform.FileFilter{{Name: "CSV", Exts: []string{"csv"}}}
	}
}

// vaultToggleImport 打开 / 关闭导入卡片；打开时关闭新增表单并清空上次的选择。
func (a *App) vaultToggleImport() {
	open := !a.vaultImportOpen.Peek()
	a.vaultImportOpen.Set(open)
	if open {
		a.vaultCloseForm()
		a.vaultResetImport()
	}
	a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
}

// vaultCloseImport 关闭导入卡片并清空选择与主口令。
func (a *App) vaultCloseImport() {
	a.vaultImportOpen.Set(false)
	a.vaultResetImport()
	a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
}

func (a *App) vaultResetImport() {
	a.vaultImportName = ""
	a.vaultImportData = nil
	a.vaultImportErrRaw = nil
	a.vaultImportPass.Set("")
}

// vaultSetImportSource 切换来源：清掉已选文件与主口令，避免拿错文件配错来源。
func (a *App) vaultSetImportSource() {
	a.vaultResetImport()
	a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
}

// vaultPickImportFile 弹出文件对话框；读文件失败在卡片内报错，取消不变。
func (a *App) vaultPickImportFile() {
	vaultPickFileData(a.t("vault.import_pick_title"), vaultImportFilters(a.vaultImportSrc.Peek()), func(name string, data []byte, err error) {
		a.vaultImportErrRaw = err
		if err == nil && len(data) > 0 {
			a.vaultImportName = name
			a.vaultImportData = data
		}
		a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
	})
}

// vaultDoImport 解析所选文件（TOL 备份按备份主口令解码；CSV / JSON 走通用解析），
// 与现有条目合并去重后立即写加密文件，再用绿色提示汇报结果。
func (a *App) vaultDoImport() {
	if len(a.vaultImportData) == 0 {
		return
	}
	var (
		entries []vaultx.Entry
		skipped int
		otp     int
		err     error
	)
	if a.vaultImportSrc.Peek() == vaultImportSrcTOL {
		entries, _, err = vaultx.Decode(a.vaultImportPass.Peek(), a.vaultImportData)
	} else {
		var res vaultx.ImportResult
		res, err = vaultx.ParseImport(a.vaultImportData)
		entries, skipped, otp = res.Entries, res.Skipped, res.OTP
	}
	if err != nil {
		a.vaultImportErrRaw = err
		a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
		return
	}
	merged, added, dup, overflow := vaultx.Merge(a.vaultEntries, entries)
	if added == 0 && dup == 0 && overflow == 0 {
		a.vaultImportErrRaw = i18n.E("err.vault.import_empty")
		a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
		return
	}
	targetPass := a.vaultPass
	if !a.vaultUnlocked {
		// 恢复到没有本地密码箱的机器：备份解码成功即以同一主口令重新写入当前文件
		// 并直接解锁，不必先创建一个空密码箱。
		targetPass = a.vaultImportPass.Peek()
	}
	if err := platform.VaultSave(targetPass, merged); err != nil {
		a.vaultImportErrRaw = err
		a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
		return
	}
	if !a.vaultUnlocked {
		a.vaultUnlocked = true
		a.vaultPass = targetPass
		a.vaultNewPass.Set("")
		a.vaultNewPass2.Set("")
		a.vaultErrRaw = nil
		a.vaultErr.Set("")
	}
	a.vaultEntries = merged
	a.vaultDeleteID = ""
	a.vaultSearch.Set("")
	a.vaultNotices = []vaultNotice{{Key: "vault.import_summary", Args: []any{added, dup, skipped}}}
	if otp > 0 {
		a.vaultNotices = append(a.vaultNotices, vaultNotice{Key: "vault.import_otp_warn", Args: []any{otp}})
	}
	if overflow > 0 {
		a.vaultNotices = append(a.vaultNotices, vaultNotice{Key: "vault.import_overflow", Args: []any{vaultx.MaxEntries, overflow}})
	}
	a.vaultImportOpen.Set(false)
	a.vaultResetImport()
	a.vaultRev.Set(a.vaultRev.Peek() + 1)
}

// vaultExport 把当前密码箱编码为备份文件（与密码箱文件同格式）并通过系统保存框写出；
// 用户取消不提示。
func (a *App) vaultExport() {
	data, err := vaultx.Encode(a.vaultPass, a.vaultEntries)
	if err != nil {
		a.vaultErrRaw = err
		a.vaultErr.Set(a.errText(err))
		return
	}
	name := "tol-vault-" + time.Now().Format("20060102-1504") + ".enc"
	path, err := vaultSaveFile(a.t("vault.export_title"), name, data)
	if err != nil {
		a.vaultErrRaw = err
		a.vaultErr.Set(a.errText(err))
		return
	}
	if path == "" {
		return
	}
	a.vaultNotices = []vaultNotice{{Key: "vault.export_done", Args: []any{len(a.vaultEntries), path}}}
	a.vaultRev.Set(a.vaultRev.Peek() + 1)
}
