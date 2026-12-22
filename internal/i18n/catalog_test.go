package i18n

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestCatalogsAligned(t *testing.T) {
	for k := range zhHans {
		if _, ok := english[k]; !ok {
			t.Errorf("en 缺少 key: %s", k)
		}
	}
	for k := range english {
		if _, ok := zhHans[k]; !ok {
			t.Errorf("zh-Hans 缺少 key: %s", k)
		}
	}
	verbs := regexp.MustCompile(`%[0-9.+#-]*[a-z]`)
	for k, zv := range zhHans {
		ev, ok := english[k]
		if !ok {
			continue
		}
		if len(verbs.FindAllString(zv, -1)) != len(verbs.FindAllString(ev, -1)) {
			t.Errorf("key %s 的占位符数量不一致：zh=%q en=%q", k, zv, ev)
		}
	}
}

// TestAllCodeKeysExist 扫描源码中用到的 key 字面量，确认两种语言都有译文。
func TestAllCodeKeysExist(t *testing.T) {
	root, _ := filepath.Abs("../..")
	prefixes := []string{"common", "group", "tool", "detect", "home", "json", "escape", "time", "hash", "strength", "regex", "diff", "convert", "naming", "net", "qr", "jwt", "recipe", "mock", "compose", "image", "shot", "settings", "cli", "schema", "err", "id", "barcode", "cert", "text", "base", "crypto",
		"urlparams", "cidr", "snowflake", "cron", "datecalc", "password", "md5crack"}
	keyRe := regexp.MustCompile(`^(` + strings.Join(prefixes, "|") + `)\.[a-z0-9_]+(\.[a-z0-9_]+)*$`)
	skipDirs := map[string]bool{"qrcodegen": true, "dist": true, "node_modules": true}
	seen := map[string]string{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if skipDirs[info.Name()] || info.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range regexp.MustCompile(`"([^"\\]*)"`).FindAllStringSubmatch(string(b), -1) {
			if keyRe.MatchString(m[1]) {
				if _, ok := zhHans[m[1]]; !ok {
					rel, _ := filepath.Rel(root, path)
					seen[m[1]] = rel
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for k, file := range seen {
		t.Errorf("源码 %s 使用了未定义的文案 key %q", file, k)
	}
}
