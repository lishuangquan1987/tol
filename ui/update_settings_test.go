//go:build !js

package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestSettingsUpdateCardOpensUpdater(t *testing.T) {
	setupTempHomeAppData(t)
	old := checkUpdatesFn
	defer func() { checkUpdatesFn = old }()
	calls := 0
	checkUpdatesFn = func() { calls++ }

	a := NewApp("update-settings-test")
	a.lang.Set(i18n.ZhHans)
	tt := mgo.NewTester(a.View, 1440, 3000)
	defer tt.Close()
	a.selected.Set("settings")
	tt.Frame()
	texts := strings.Join(tt.Texts(), " | ")
	if !strings.Contains(texts, "应用更新") || !strings.Contains(texts, "与 GitHub 加速相同的镜像列表") || !strings.Contains(texts, "检查更新") {
		t.Fatalf("settings page missing update card: %s", texts)
	}
	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("click check updates: %v", err)
	}
	if calls != 1 {
		t.Fatalf("updater check calls = %d, want 1", calls)
	}
}
