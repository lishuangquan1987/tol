//go:build !js

package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// md5DecryptPreferenceKey 是设置页保存 md5decrypt.net API key 时使用的偏好键：
// platform.StoreSet("md5decrypt.key", ...) 实际写入 preferences.json 的
// "store.md5decrypt.key" 字段。
const md5DecryptPreferenceKey = "md5decrypt.key"

// ReadMD5DecryptKey 读取桌面设置页录入的 md5decrypt.net API key，供 CLI
// `tol hash crack -online` 使用（不依赖 UI）。
//
// 先尝试当前进程名对应的 MyGo 偏好（StoreGet）；桌面安装包的进程名 / 包名与
// CLI 可执行文件不一定相同（如 Windows 安装版为 TOL.exe、便携版 / Scoop 为
// tol.exe，macOS 包内为 TOL），所以再扫描用户配置目录下 tol / TOL /
// io.github.lishuangquan1987.tol 目录里的 preferences.json（MyGo 偏好文件是
// 扁平的 {"store.<key>": "<value>"} JSON）。空值或损坏文件一律忽略。
func ReadMD5DecryptKey() string {
	if v, ok := StoreGet(md5DecryptPreferenceKey); ok {
		if key := strings.TrimSpace(v); key != "" {
			return key
		}
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return readMD5KeyFromConfigDir(configDir)
}

// readMD5KeyFromConfigDir 在给定用户配置目录下查找 preferences.json 中的 key。
func readMD5KeyFromConfigDir(configDir string) string {
	candidates := []string{"tol", "TOL"}
	seen := map[string]bool{}
	for _, name := range candidates {
		seen[name] = true
	}
	if entries, err := os.ReadDir(configDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.EqualFold(name, "tol") || strings.EqualFold(name, "io.github.lishuangquan1987.tol") {
				if !seen[name] {
					seen[name] = true
					candidates = append(candidates, name)
				}
			}
		}
	}
	for _, name := range candidates {
		data, err := os.ReadFile(filepath.Join(configDir, name, "preferences.json"))
		if err != nil {
			continue
		}
		if key := md5KeyFromPreferences(data); key != "" {
			return key
		}
	}
	return ""
}

// md5KeyFromPreferences 从 MyGo preferences.json 内容中解析 "store.md5decrypt.key"。
// MyGo 偏好文件是顶层扁平 JSON 对象，每个值都是 JSON 编码后的值（字符串即 JSON
// 字符串，如 {"store.theme":"dark","store.md5decrypt.key":"abc"}）。
func md5KeyFromPreferences(data []byte) string {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil {
		return ""
	}
	raw, ok := values["store."+md5DecryptPreferenceKey]
	if !ok {
		return ""
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}
