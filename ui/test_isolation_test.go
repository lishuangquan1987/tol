package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	mygo "github.com/egoist/mygo"
)

// TestMain 在包级把所有用户配置目录（AppData / XDG_CONFIG_HOME / HOME）指向
// 一次性临时目录，确保任何测试构造 NewApp 时都不读取或重写真实用户的偏好、
// 历史与密码箱。MyGo preferences 是进程级缓存，单测里的 SetPath 只有在该缓存
// 还没加载时才可靠；因此必须在第一个 StoreGet / NewApp 之前于 TestMain 隔离。
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "tol-ui-isolated-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "create isolated test config dir:", err)
		os.Exit(1)
	}
	_ = os.Setenv("TOL_UI_TEST_TMPDIR", dir)
	_ = os.Setenv("AppData", dir)
	_ = os.Setenv("APPDATA", dir)
	_ = os.Setenv("XDG_CONFIG_HOME", dir)
	_ = os.Setenv("HOME", dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestTestProcessPreferencesAreIsolated(t *testing.T) {
	dir := os.Getenv("TOL_UI_TEST_TMPDIR")
	if dir == "" {
		t.Fatal("TestMain did not set TOL_UI_TEST_TMPDIR")
	}
	p, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		t.Fatalf("resolve isolated user data path: %v", err)
	}
	if p != "" && !strings.HasPrefix(p, dir) {
		t.Fatalf("user data path %q is outside isolated test dir %q", p, dir)
	}
}
