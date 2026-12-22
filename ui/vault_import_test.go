package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/vaultx"
)

const chromeCSV = "name,url,username,password\nGitHub,https://github.com/,alice,s3cret\nGitLab,https://gitlab.com/,bob,pw2\n"

// 密码箱导入 / 备份完整流程：空库迁移提示 → 导入卡片默认 TOL 备份 → 切 Chrome 选文件导入 →
// 重复导入全部去重 → 备份写出可被 Decode 解开 → 导入备份口令错误 / 正确 → 锁定清理。
// 文件对话框与保存框都替换为内存桩，绝不弹真实对话框、不写磁盘。
func TestVaultImportAndExportFlow(t *testing.T) {
	setupTempVaultConfig(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.selected.Set("vault")
	tt := mgo.NewTester(a.View, 1440, 1600)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }

	// 创建密码箱。
	a.vaultNewPass.Set("correct-horse-battery")
	a.vaultNewPass2.Set("correct-horse-battery")
	a.vaultCreate()
	if !a.vaultUnlocked {
		t.Fatalf("vault create failed: %q", a.vaultErr.Peek())
	}
	tt.Frame()
	if !tt.HasText(tr("vault.empty_import_hint")) || !tt.HasText(tr("vault.import")) || !tt.HasText(tr("vault.export")) {
		t.Fatalf("empty vault should offer import/export: %s", testerTexts(tt))
	}

	// 打开导入卡片：默认 TOL 备份，导入按钮置灰。
	if err := tt.Click(tr("vault.import")); err != nil {
		t.Fatalf("click import: %v", err)
	}
	tt.Frame()
	if a.vaultImportSrc.Peek() != vaultImportSrcTOL || !tt.HasText(tr("vault.import_pass")) || !tt.HasText(tr("vault.import_card")) {
		t.Fatalf("import card should default to TOL backup: %s", testerTexts(tt))
	}
	// 在备份主口令里连续输入：卡片不重建、焦点不丢，导入按钮随输入变为可用。
	if err := tt.Focus(tr("vault.import_pass")); err != nil {
		t.Fatalf("focus passphrase: %v", err)
	}
	tt.Type("abc")
	tt.Frame()
	if a.vaultImportPass.Peek() != "abc" || !tt.Focused(tr("vault.import_pass")) {
		t.Fatalf("typing the backup passphrase must keep focus: pass=%q", a.vaultImportPass.Peek())
	}
	a.vaultResetImport()
	tt.Frame()

	// 切到 Chrome / Edge：主口令输入消失；选文件后显示文件名并可导入。
	if err := tt.Click(tr("vault.import_src.chrome")); err != nil {
		t.Fatalf("click chrome source: %v", err)
	}
	tt.Frame()
	if tt.HasText(tr("vault.import_pass")) {
		t.Fatalf("non-backup source should hide the passphrase field: %s", testerTexts(tt))
	}
	var gotExts []string
	oldPick := vaultPickFileData
	vaultPickFileData = func(_ string, filters []platform.FileFilter, done func(string, []byte, error)) {
		for _, f := range filters {
			gotExts = append(gotExts, f.Exts...)
		}
		done("chrome-passwords.csv", []byte(chromeCSV), nil)
	}
	defer func() { vaultPickFileData = oldPick }()
	a.vaultPickImportFile()
	tt.Frame()
	if strings.Join(gotExts, ",") != "csv" || !tt.HasText(tr("vault.import_picked", "chrome-passwords.csv")) {
		t.Fatalf("file picked: filters=%v texts=%s", gotExts, testerTexts(tt))
	}
	if err := tt.Click(tr("vault.import_do_aria")); err != nil {
		t.Fatalf("click import do: %v", err)
	}
	tt.Frame()
	if len(a.vaultEntries) != 2 || a.vaultImportOpen.Peek() {
		t.Fatalf("import should merge 2 entries and close the card: n=%d open=%v err=%v", len(a.vaultEntries), a.vaultImportOpen.Peek(), a.vaultImportErrRaw)
	}
	if !tt.HasText(tr("vault.import_summary", 2, 0, 0)) || !tt.HasText("GitHub") {
		t.Fatalf("import summary missing: %s", testerTexts(tt))
	}
	// 合并结果已写入加密文件。
	if entries, err := platform.VaultLoad("correct-horse-battery"); err != nil || len(entries) != 2 {
		t.Fatalf("vault file after import: n=%d err=%v", len(entries), err)
	}

	// 再次导入同一文件：全部去重，条目不变，汇总说明重复数。
	a.vaultToggleImport()
	a.vaultImportSrc.Set(vaultImportSrcChrome)
	vaultPickFileData = func(_ string, _ []platform.FileFilter, done func(string, []byte, error)) {
		done("chrome-passwords.csv", []byte(chromeCSV), nil)
	}
	a.vaultPickImportFile()
	tt.Frame()
	a.vaultDoImport()
	tt.Frame()
	if len(a.vaultEntries) != 2 || !tt.HasText(tr("vault.import_summary", 0, 2, 0)) {
		t.Fatalf("second import should be all duplicates: n=%d texts=%s", len(a.vaultEntries), testerTexts(tt))
	}

	// 备份：保存框收到与密码箱同格式的加密字节，提示路径。
	var backup []byte
	var backupName string
	oldSave := vaultSaveFile
	vaultSaveFile = func(_ string, name string, data []byte) (string, error) {
		backupName, backup = name, append([]byte(nil), data...)
		return `C:\tmp\` + name, nil
	}
	defer func() { vaultSaveFile = oldSave }()
	if err := tt.Click(tr("vault.export")); err != nil {
		t.Fatalf("click export: %v", err)
	}
	tt.Frame()
	if backup == nil || !strings.HasPrefix(backupName, "tol-vault-") || !strings.HasSuffix(backupName, ".enc") {
		t.Fatalf("backup not written: name=%q len=%d", backupName, len(backup))
	}
	if entries, _, err := vaultx.Decode("correct-horse-battery", backup); err != nil || len(entries) != 2 {
		t.Fatalf("backup should decode with the master passphrase: n=%d err=%v", len(entries), err)
	}
	if strings.Contains(string(backup), "alice") || strings.Contains(string(backup), "s3cret") {
		t.Fatal("backup must not contain plaintext credentials")
	}
	if !tt.HasText(tr("vault.export_done", 2, `C:\tmp\`+backupName)) {
		t.Fatalf("export notice missing: %s", testerTexts(tt))
	}

	// 导入备份：卡片记住上次来源，这里切回 TOL；口令错误红色提示留在卡片；正确口令则合并（这里全部重复）。
	if err := tt.Click(tr("vault.import")); err != nil {
		t.Fatalf("reopen import: %v", err)
	}
	tt.Frame()
	if a.vaultImportSrc.Peek() != vaultImportSrcChrome {
		t.Fatalf("import card should remember the last source: %d", a.vaultImportSrc.Peek())
	}
	if err := tt.Click(tr("vault.import_src.tol")); err != nil {
		t.Fatalf("switch back to TOL source: %v", err)
	}
	tt.Frame()
	if a.vaultImportSrc.Peek() != vaultImportSrcTOL || !tt.HasText(tr("vault.import_pass")) {
		t.Fatalf("TOL source should show the passphrase field: %s", testerTexts(tt))
	}
	vaultPickFileData = func(_ string, filters []platform.FileFilter, done func(string, []byte, error)) {
		if strings.Join(filters[0].Exts, ",") != "enc" {
			t.Errorf("TOL source filter = %v, want enc", filters[0].Exts)
		}
		done(backupName, backup, nil)
	}
	a.vaultPickImportFile()
	a.vaultImportPass.Set("wrong-passphrase")
	tt.Frame()
	a.vaultDoImport()
	tt.Frame()
	if a.vaultImportErrRaw == nil || !strings.Contains(testerTexts(tt), tr("err.vault.locked")) {
		t.Fatalf("wrong backup passphrase should stay in the card with the locked error: %v %s", a.vaultImportErrRaw, testerTexts(tt))
	}
	a.vaultImportPass.Set("correct-horse-battery")
	a.vaultDoImport()
	tt.Frame()
	if len(a.vaultEntries) != 2 || a.vaultImportOpen.Peek() || !tt.HasText(tr("vault.import_summary", 0, 2, 0)) {
		t.Fatalf("backup restore should merge duplicates and close: n=%d open=%v texts=%s", len(a.vaultEntries), a.vaultImportOpen.Peek(), testerTexts(tt))
	}

	// 读文件失败（过大 / 不是文件）留在卡片内；取消（空数据）不变。
	vaultPickFileData = func(_ string, _ []platform.FileFilter, done func(string, []byte, error)) {
		done("big.csv", nil, i18n.E("err.platform.file_too_large", platform.MaxReadFileBytes>>20))
	}
	a.vaultToggleImport()
	a.vaultImportSrc.Set(vaultImportSrcChrome)
	a.vaultPickImportFile()
	tt.Frame()
	if a.vaultImportErrRaw == nil || a.vaultImportName != "" {
		t.Fatalf("read failure should set an error and keep no file: %v %q", a.vaultImportErrRaw, a.vaultImportName)
	}
	vaultPickFileData = func(_ string, _ []platform.FileFilter, done func(string, []byte, error)) { done("", nil, nil) }
	a.vaultResetImport()
	a.vaultPickImportFile()
	if a.vaultImportName != "" || a.vaultImportErrRaw != nil {
		t.Fatal("cancelled pick should change nothing")
	}

	// 锁定清空导入状态与绿色提示。
	a.vaultLock()
	tt.Frame()
	if a.vaultImportOpen.Peek() || a.vaultImportName != "" || a.vaultImportData != nil || len(a.vaultNotices) != 0 || tt.HasText(tr("vault.export_done", 2, `C:\tmp\`+backupName)) {
		t.Fatalf("lock should clear import state and notices: open=%v name=%q notices=%v", a.vaultImportOpen.Peek(), a.vaultImportName, a.vaultNotices)
	}
}
