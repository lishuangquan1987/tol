//go:build js && wasm

package ui

import (
	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/vaultx"
)

// tLang 返回当前界面语言。
func (a *App) tLang() i18n.Lang { return a.lang.Peek() }

// Web 构建桩：密码箱依赖本地加密文件与系统对话框，浏览器端不可用。
// vault 页已被 platform.IsDesktop() 分流显示降级提示。
func (a *App) vaultUnlock() {}

func (a *App) vaultCreate() {}

func (a *App) vaultLock() {}

func (a *App) vaultOpenForm(id string) {}

func (a *App) vaultCloseForm() {}

func (a *App) vaultSaveEntry() {}

func (a *App) vaultDelete(id string) {}

func (a *App) vaultAskDelete(id string) {}

func (a *App) vaultCancelDelete() {}

func (a *App) vaultConfirmDelete(id string) {}

func (a *App) vaultClearSearch() {}

func (a *App) vaultToggleReveal(key string) {}

func (a *App) vaultToggleImport() {}

func (a *App) vaultCloseImport() {}

func (a *App) vaultSetImportSource() {}

func (a *App) vaultPickImportFile() {}

func (a *App) vaultDoImport() {}

func (a *App) vaultStartRestore() {}

func (a *App) vaultExport() {}

var _ = vaultx.ErrLocked
