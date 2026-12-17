// Command pages 把 mygo build -platform web 的产物整理成可部署的静态站点：
// gzip 压缩 wasm、按模板生成带进度的加载页（index.html）、写版本标记与 .nojekyll，
// 并在 wasm gzip 体积超过预算时返回非零退出码。
//
// 用法：
//
//	go run ./tools/pages -dir cmd/tol/dist/web -version 0.1.0 \
//	    -site https://lishuangquan1987.github.io/tol -max-bytes 6291456
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	zopfli "github.com/ralscha/zopfli-go"
)

//go:embed index.html.tmpl
var indexTmpl string

//go:embed favicon.svg
var faviconSVG string

func main() {
	dir := flag.String("dir", "", "web 构建产物目录（含 *.wasm、wasm_exec.js）")
	version := flag.String("version", "dev", "页面显示的版本号")
	site := flag.String("site", "https://lishuangquan1987.github.io/tol", "站点根 URL")
	maxBytes := flag.Int64("max-bytes", 0, "wasm gzip 后的大小预算（字节），0 表示不限制")
	flag.Parse()
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "缺少 -dir")
		os.Exit(2)
	}
	if err := run(*dir, *version, *site, *maxBytes); err != nil {
		fmt.Fprintln(os.Stderr, "pages:", err)
		os.Exit(1)
	}
}

func run(dir, version, site string, maxBytes int64) error {
	wasm, err := findWasm(dir)
	if err != nil {
		return err
	}
	gzName := wasm + ".gz"
	gzSize, err := gzipFile(filepath.Join(dir, wasm), filepath.Join(dir, gzName))
	if err != nil {
		return err
	}
	if maxBytes > 0 && gzSize > maxBytes {
		return fmt.Errorf("wasm gzip 体积 %d 字节（%.2f MB）超过预算 %d 字节（%.2f MB）；请检查依赖或调整 -max-bytes",
			gzSize, float64(gzSize)/(1<<20), maxBytes, float64(maxBytes)/(1<<20))
	}

	mb := fmt.Sprintf("%.1f", float64(gzSize)/(1<<20))
	html := strings.NewReplacer(
		"{{VERSION}}", version,
		"{{WASM_GZ}}", gzName,
		"{{SITE}}", strings.TrimRight(site, "/"),
		"{{WASM_MB}}", mb,
	).Replace(indexTmpl)
	if i := strings.Index(html, "{{"); i >= 0 {
		return fmt.Errorf("模板仍有未替换的占位符: %s", html[i:min(len(html), i+24)])
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(html), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "favicon.svg"), []byte(faviconSVG), 0o644); err != nil {
		return err
	}
	// 版本标记：一眼确认线上是不是刚发布的版本。
	if err := os.WriteFile(filepath.Join(dir, "BUILD_VERSION.txt"), []byte(version+"\n"), 0o644); err != nil {
		return err
	}
	// 关闭 Jekyll，避免下划线开头的资源被 Pages 忽略。
	if err := os.WriteFile(filepath.Join(dir, ".nojekyll"), nil, 0o644); err != nil {
		return err
	}
	fmt.Printf("pages: %s，wasm gzip %.2f MB（%d 字节）\n", filepath.Join(dir, "index.html"), float64(gzSize)/(1<<20), gzSize)
	return nil
}

// findWasm 在构建目录中定位唯一的 wasm 产物，返回文件名（不含目录）。
func findWasm(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var found []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".wasm") {
			found = append(found, e.Name())
		}
	}
	if len(found) == 0 {
		return "", fmt.Errorf("%s 下没有 .wasm 文件", dir)
	}
	if len(found) > 1 {
		return "", fmt.Errorf("%s 下有多个 .wasm 文件：%v", dir, found)
	}
	return found[0], nil
}

// gzipFile 把 wasm 压缩为 gzip。用 Zopfli（纯 Go，构建期工具依赖，不进产物）
// 代替标准库 compress/gzip：同一份 wasm 大约再小 5%，移动网络首包加载明显更快。
// 输出是标准 gzip 流（浏览器 DecompressionStream("gzip") 直接可解），且确定性可复现。
func gzipFile(src, dst string) (int64, error) {
	data, err := os.ReadFile(src)
	if err != nil {
		return 0, err
	}
	opts := zopfli.FastOptions()
	out := zopfli.CompressParallel(&opts, zopfli.FormatGzip, data, 4)
	if err := os.WriteFile(dst, out, 0o644); err != nil {
		return 0, err
	}
	return int64(len(out)), nil
}
