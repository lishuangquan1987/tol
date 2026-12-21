package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

// setupTempVaultConfig 把用户配置目录指向 t.TempDir，确保测试绝不读写真实密码箱。
func setupTempVaultConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	p, err := platform.VaultFilePath()
	if err != nil {
		t.Fatalf("vault path: %v", err)
	}
	if !strings.HasPrefix(filepath.Clean(p), filepath.Clean(dir)+string(filepath.Separator)) {
		t.Fatalf("vault path %q is not under temp dir %q; refusing to touch real vault", p, dir)
	}
	return dir
}

func TestVaultUXFlow(t *testing.T) {
	setupTempVaultConfig(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	a.selected.Set("vault")
	tt.Frame()
	texts := strings.Join(tt.Texts(), " | ")
	for _, want := range []string{"密码箱", "创建密码箱", "主口令", "确认主口令", "至少 8 个字符", "生成强口令"} {
		if !strings.Contains(texts, want) {
			t.Errorf("vault create UI missing %q", want)
		}
	}

	// 创建页主口令强度与最短长度提示（动态）。
	a.vaultNewPass.Set("abc")
	tt.Frame()
	texts = strings.Join(tt.Texts(), " | ")
	if !strings.Contains(texts, "强度：") || !strings.Contains(texts, "至少 8 个字符（当前 3 个）") {
		t.Errorf("vault create strength hint missing: %s", texts)
	}
	a.vaultNewPass2.Set("abc")
	a.vaultCreate()
	if a.vaultUnlocked || !strings.Contains(a.vaultErr.Peek(), "主口令至少需要 8 个字符") || !strings.Contains(a.vaultErr.Peek(), "当前 3 个") || platform.VaultExists() {
		t.Fatalf("short master pass: unlocked=%v err=%q exists=%v", a.vaultUnlocked, a.vaultErr.Peek(), platform.VaultExists())
	}
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), " | "), "主口令至少需要 8 个字符（当前 3 个）") {
		t.Errorf("short master error should be rendered")
	}

	// 两次不一致 → 报错且不创建；一致后创建并进入空列表。
	a.vaultNewPass.Set("MasterPass1!")
	a.vaultNewPass2.Set("MasterPass2!")
	a.vaultCreate()
	if a.vaultUnlocked || !strings.Contains(a.vaultErr.Peek(), "两次输入的主口令不一致") || platform.VaultExists() {
		t.Fatalf("mismatch master pass: unlocked=%v err=%q exists=%v", a.vaultUnlocked, a.vaultErr.Peek(), platform.VaultExists())
	}
	a.vaultNewPass2.Set("MasterPass1!")
	a.vaultCreate()
	if !a.vaultUnlocked || a.vaultErr.Peek() != "" || a.vaultPass != "MasterPass1!" || a.vaultNewPass.Peek() != "" || a.vaultNewPass2.Peek() != "" || !platform.VaultExists() {
		t.Fatalf("create vault: unlocked=%v err=%q passSet=%v needsClear=%v exists=%v", a.vaultUnlocked, a.vaultErr.Peek(), a.vaultPass != "", a.vaultNewPass.Peek() != "", platform.VaultExists())
	}
	tt.Frame()
	texts = strings.Join(tt.Texts(), " | ")
	for _, want := range []string{"暂无条目", "新增", "锁定"} {
		if !strings.Contains(texts, want) {
			t.Errorf("unlocked empty vault UI missing %q", want)
		}
	}

	// 新增表单：强度条、可见「生成强密码」，点击生成 20 位强密码后保存。
	a.vaultOpenForm("")
	a.vaultFTitle.Set("GitHub")
	a.vaultFUser.Set("me@example.com")
	a.vaultFPass.Set("abc")
	a.vaultFURL.Set("https://github.com")
	a.vaultFNote.Set("work account")
	tt.Frame()
	texts = strings.Join(tt.Texts(), " | ")
	for _, want := range []string{"生成强密码", "强度：", "可点右侧按钮生成 20 位强密码"} {
		if !strings.Contains(texts, want) {
			t.Errorf("vault form missing %q", want)
		}
	}
	if err := tt.Click("生成强密码"); err != nil {
		t.Fatalf("click generate entry password: %v", err)
	}
	tt.Frame()
	genPass := a.vaultFPass.Peek()
	if len(genPass) != 20 || len(a.vaultEntries) != 0 {
		t.Fatalf("generated entry pass len=%d entries=%d", len(genPass), len(a.vaultEntries))
	}
	a.vaultSaveEntry()
	if len(a.vaultEntries) != 1 || a.vaultFormOpen.Peek() || a.vaultFormErr.Peek() != "" {
		t.Fatalf("save first entry: entries=%d formOpen=%v err=%q", len(a.vaultEntries), a.vaultFormOpen.Peek(), a.vaultFormErr.Peek())
	}
	githubID := a.vaultEntries[0].ID
	tt.Frame()
	texts = strings.Join(tt.Texts(), " | ")
	for _, want := range []string{"GitHub", "me@example.com", "https://github.com", "work account", "共 1 条", "复制账号", "复制密码", "复制网址", "显示密码"} {
		if !strings.Contains(texts, want) {
			t.Errorf("saved entry UI missing %q", want)
		}
	}
	if strings.Contains(texts, genPass) {
		t.Errorf("entry password should be masked by default")
	}

	// 显示 / 隐藏密码：显式切换，锁定后复位。
	a.vaultToggleReveal(githubID)
	tt.Frame()
	texts = strings.Join(tt.Texts(), " | ")
	if !strings.Contains(texts, genPass) || !strings.Contains(texts, "隐藏密码") {
		t.Errorf("revealed password not shown or hide button missing")
	}
	a.vaultToggleReveal(githubID)
	tt.Frame()
	if strings.Contains(strings.Join(tt.Texts(), " | "), genPass) {
		t.Errorf("password should be hidden again")
	}

	// 第二条 + 搜索计数 / 无匹配 / 清空筛选。
	a.vaultOpenForm("")
	a.vaultFTitle.Set("GitLab")
	a.vaultFUser.Set("ops@example.com")
	a.vaultFPass.Set("GitLabPass9!")
	a.vaultSaveEntry()
	if len(a.vaultEntries) != 2 {
		t.Fatalf("second entry not saved: %d", len(a.vaultEntries))
	}
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), " | "), "共 2 条") {
		t.Errorf("vault count missing after second entry")
	}
	a.vaultSearch.Set("hub")
	tt.Frame()
	texts = strings.Join(tt.Texts(), " | ")
	if !strings.Contains(texts, "匹配 1 / 共 2 条") || !strings.Contains(texts, "GitHub") || strings.Contains(texts, "GitLab") {
		t.Errorf("vault search filter / count wrong: %s", texts)
	}
	a.vaultSearch.Set("zzz")
	tt.Frame()
	texts = strings.Join(tt.Texts(), " | ")
	if !strings.Contains(texts, "没有匹配「zzz」的条目。") || !strings.Contains(texts, "清空筛选") {
		t.Errorf("vault no-match state missing: %s", texts)
	}
	if err := tt.Click("清空筛选"); err != nil {
		t.Fatalf("click clear filter: %v", err)
	}
	tt.Frame()
	texts = strings.Join(tt.Texts(), " | ")
	if a.vaultSearch.Peek() != "" || !strings.Contains(texts, "共 2 条") || !strings.Contains(texts, "GitHub") || !strings.Contains(texts, "GitLab") {
		t.Errorf("clear filter failed: search=%q", a.vaultSearch.Peek())
	}

	// 删除确认：先取消保留，再确认才删除并写回加密文件。
	a.vaultAskDelete(githubID)
	tt.Frame()
	texts = strings.Join(tt.Texts(), " | ")
	if !strings.Contains(texts, "确认删除「GitHub」？此操作不可撤销。") || len(a.vaultEntries) != 2 {
		t.Fatalf("delete confirm prompt missing or entry removed early: entries=%d", len(a.vaultEntries))
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click cancel delete: %v", err)
	}
	tt.Frame()
	if a.vaultDeleteID != "" || len(a.vaultEntries) != 2 || strings.Contains(strings.Join(tt.Texts(), " | "), "确认删除「") {
		t.Fatalf("cancel delete failed: pending=%q entries=%d", a.vaultDeleteID, len(a.vaultEntries))
	}
	a.vaultAskDelete(githubID)
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil {
		t.Fatalf("click confirm delete: %v", err)
	}
	tt.Frame()
	texts = strings.Join(tt.Texts(), " | ")
	if len(a.vaultEntries) != 1 || a.vaultEntries[0].Title != "GitLab" || a.vaultDeleteID != "" || !strings.Contains(texts, "共 1 条") || strings.Contains(texts, "确认删除「") {
		t.Fatalf("confirm delete failed: entries=%+v pending=%q", a.vaultEntries, a.vaultDeleteID)
	}

	// 锁定清除内存口令 / 条目 / 显示状态 / 搜索 / 待确认；错误口令拒绝；正确口令恢复条目。
	a.vaultSearch.Set("git")
	a.vaultAskDelete(a.vaultEntries[0].ID)
	a.vaultLock()
	tt.Frame()
	texts = strings.Join(tt.Texts(), " | ")
	if a.vaultUnlocked || a.vaultPass != "" || a.vaultEntries != nil || a.vaultDeleteID != "" || a.vaultSearch.Peek() != "" || len(a.vaultRevealed) != 0 || !strings.Contains(texts, "解锁密码箱") {
		t.Fatalf("lock leaked state: unlocked=%v pass=%q entries=%v pending=%q search=%q revealed=%v", a.vaultUnlocked, a.vaultPass, a.vaultEntries, a.vaultDeleteID, a.vaultSearch.Peek(), a.vaultRevealed)
	}
	a.vaultPassIn.Set("WrongPass1!")
	a.vaultUnlock()
	tt.Frame()
	if a.vaultUnlocked || !strings.Contains(a.vaultErr.Peek(), "主口令错误") || !strings.Contains(strings.Join(tt.Texts(), " | "), "主口令错误") {
		t.Fatalf("wrong master pass should fail: unlocked=%v err=%q", a.vaultUnlocked, a.vaultErr.Peek())
	}
	a.vaultPassIn.Set("MasterPass1!")
	a.vaultUnlock()
	tt.Frame()
	texts = strings.Join(tt.Texts(), " | ")
	if !a.vaultUnlocked || len(a.vaultEntries) != 1 || a.vaultEntries[0].Title != "GitLab" || !strings.Contains(texts, "共 1 条") || !strings.Contains(texts, "GitLab") {
		t.Fatalf("unlock restore failed: unlocked=%v entries=%+v err=%q", a.vaultUnlocked, a.vaultEntries, a.vaultErr.Peek())
	}

	// 加密文件不得包含主口令或任何条目明文。
	raw, err := os.ReadFile(pathOf(t))
	if err != nil {
		t.Fatalf("read temp vault: %v", err)
	}
	for _, secret := range []string{"MasterPass1!", "GitLab", "ops@example.com", "GitLabPass9!"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("vault file leaks plaintext %q", secret)
		}
	}
}

func pathOf(t *testing.T) string {
	t.Helper()
	p, err := platform.VaultFilePath()
	if err != nil {
		t.Fatal(err)
	}
	return p
}
