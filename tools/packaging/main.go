// Command packaging 根据 Release 的 SHA256SUMS 渲染 Homebrew Formula 与 Scoop Manifest。
//
// 用法：
//
//	go run ./tools/packaging -version 0.2.0 -checksums dist/SHA256SUMS -out dist/packaging
package main

import (
	"bufio"
	_ "embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed tol.rb.tmpl
var brewTmpl string

//go:embed tol.json.tmpl
var scoopTmpl string

func main() {
	version := flag.String("version", "", "版本号（不带 v 前缀）")
	checksums := flag.String("checksums", "", "SHA256SUMS 文件路径")
	out := flag.String("out", "dist/packaging", "输出目录")
	repo := flag.String("repo", "lishuangquan1987/tol", "GitHub 仓库")
	homepage := flag.String("homepage", "https://lishuangquan1987.github.io/tol", "项目主页")
	flag.Parse()
	if *version == "" || *checksums == "" {
		fmt.Fprintln(os.Stderr, "用法: packaging -version <ver> -checksums <SHA256SUMS> [-out dir]")
		os.Exit(2)
	}
	if err := run(*version, *checksums, *out, *repo, *homepage); err != nil {
		fmt.Fprintln(os.Stderr, "packaging:", err)
		os.Exit(1)
	}
}

func readSums(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		out[name] = strings.ToLower(fields[0])
	}
	return out, sc.Err()
}

func run(version, sumsPath, outDir, repo, homepage string) error {
	sums, err := readSums(sumsPath)
	if err != nil {
		return err
	}
	need := []string{
		"darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64",
		"windows-amd64", "windows-arm64",
	}
	shas := map[string]string{}
	for _, key := range need {
		osName, arch, _ := strings.Cut(key, "-")
		ext := "tar.gz"
		if osName == "windows" {
			ext = "zip"
		}
		name := fmt.Sprintf("tol-%s-%s-%s.%s", version, osName, arch, ext)
		sha, ok := sums[name]
		if !ok {
			return fmt.Errorf("SHA256SUMS 缺少 %s", name)
		}
		shas[key] = strings.ReplaceAll(sha, "-", "")
	}
	urlBase := fmt.Sprintf("https://github.com/%s/releases/download/v%s", repo, version)
	brew := strings.NewReplacer(
		"{{VERSION}}", version,
		"{{HOMEPAGE}}", homepage,
		"{{URL_BASE}}", urlBase,
		"{{SHA_DARWIN_AMD64}}", shas["darwin-amd64"],
		"{{SHA_DARWIN_ARM64}}", shas["darwin-arm64"],
		"{{SHA_LINUX_AMD64}}", shas["linux-amd64"],
		"{{SHA_LINUX_ARM64}}", shas["linux-arm64"],
	).Replace(brewTmpl)
	scoop := strings.NewReplacer(
		"{{VERSION}}", version,
		"{{HOMEPAGE}}", homepage,
		"{{URL_BASE}}", urlBase,
		"{{SHA_WINDOWS_AMD64}}", shas["windows-amd64"],
		"{{SHA_WINDOWS_ARM64}}", shas["windows-arm64"],
		"{{REPO}}", repo,
	).Replace(scoopTmpl)
	if err := os.MkdirAll(filepath.Join(outDir, "Formula"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(outDir, "bucket"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "Formula", "tol.rb"), []byte(brew), 0o644); err != nil {
		return err
	}
	scoop = strings.ReplaceAll(scoop, "{{REPO}}", repo)
	if err := os.WriteFile(filepath.Join(outDir, "bucket", "tol.json"), []byte(scoop), 0o644); err != nil {
		return err
	}
	fmt.Printf("已生成 %s/Formula/tol.rb 与 %s/bucket/tol.json\n", outDir, outDir)
	return nil
}
