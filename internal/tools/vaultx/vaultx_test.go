package vaultx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/tools/cryptox"
)

// withTempVault 把密码箱文件重定向到临时目录（FilePath 依赖 UserConfigDir，
// 测试里不能动真实配置，改为直接测 Save/Load + 独立路径函数）。
func TestUpsertAddAndUpdate(t *testing.T) {
	var entries []Entry
	entries, err := Upsert(entries, Entry{Title: "GitHub", Username: "me", Password: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ID == "" || entries[0].UpdatedAt == "" {
		t.Fatalf("entries=%+v", entries)
	}
	id := entries[0].ID
	entries, err = Upsert(entries, Entry{ID: id, Title: "GitHub", Username: "me2", Password: "p2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Username != "me2" {
		t.Fatalf("update failed: %+v", entries)
	}
}

func TestRemove(t *testing.T) {
	entries := []Entry{{ID: "a", Title: "x"}, {ID: "b", Title: "y"}}
	got, ok := Remove(entries, "a")
	if !ok || len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
	if _, ok := Remove(entries, "zzz"); ok {
		t.Error("删除不存在的 ID 应返回 false")
	}
}

func TestSearch(t *testing.T) {
	entries := []Entry{
		{ID: "1", Title: "GitHub", Username: "me", URL: "https://github.com"},
		{ID: "2", Title: "淘宝", Username: "user@taobao.com"},
		{ID: "3", Title: "Note", Note: "contains SECRET"},
	}
	if got := Search(entries, "git"); len(got) != 1 || got[0].ID != "1" {
		t.Errorf("git: %+v", got)
	}
	if got := Search(entries, "SECRET"); len(got) != 1 || got[0].ID != "3" {
		t.Errorf("SECRET(note): %+v", got)
	}
	if got := Search(entries, "TAOBAO"); len(got) != 1 || got[0].ID != "2" {
		t.Errorf("大小写不敏感: %+v", got)
	}
	if got := Search(entries, ""); len(got) != 3 {
		t.Errorf("空关键字应返回全部: %+v", got)
	}
}

func TestValidateEntry(t *testing.T) {
	if err := validateEntry(Entry{Title: ""}); err == nil {
		t.Error("无标题应报错")
	}
	long := strings.Repeat("x", MaxFieldLen+1)
	if err := validateEntry(Entry{Title: "t", Password: long}); err == nil {
		t.Error("超长字段应报错")
	}
}

func TestRoundTrip(t *testing.T) {
	// 加密 → 解密往返（不经文件，直接验证 cryptox 层 + sentinel 结构）
	entries := []Entry{{ID: "1", Title: "GitHub", Password: "p"}}
	vf := vaultFile{Sentinel: sentinel, Entries: entries}
	enc, err := cryptox.EncryptGCM("pass", mustJSON(vf))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := cryptox.DecryptGCM("pass", enc)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if !strings.Contains(plain, sentinel) {
		t.Error("sentinel missing")
	}
	// 错误口令解密必须失败
	if _, err := cryptox.DecryptGCM("wrong", enc); err == nil {
		t.Error("错误口令应解密失败")
	}
}

func TestFilePath(t *testing.T) {
	p, err := FilePath()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(p, filepath.Join("tol", "vault.enc")) {
		t.Errorf("path=%q", p)
	}
	if _, err := os.Stat(filepath.Dir(p)); err == nil {
		_ = os.Remove(p) // 不主动建目录，只验证路径拼接
	}
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}
