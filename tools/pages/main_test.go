package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGzipFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.wasm")
	dst := filepath.Join(dir, "a.wasm.gz")
	want := bytes.Repeat([]byte("tol mobile payload 0123456789 "), 256)
	if err := os.WriteFile(src, want, 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := gzipFile(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(got)) != n {
		t.Fatalf("size = %d, gzipFile returned %d", len(got), n)
	}
	r, err := gzip.NewReader(bytes.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	back, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(back, want) {
		t.Fatal("round trip mismatch")
	}
}

func TestRunGeneratesLoader(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tol.abc123.wasm"), []byte("tiny wasm payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(dir, "1.2.3", "https://example.com", 1<<20); err != nil {
		t.Fatal(err)
	}
	html, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	if strings.Contains(s, "{{") {
		t.Fatal("index.html 仍有未替换占位符")
	}
	for _, want := range []string{
		"tol.abc123.wasm.gz",
		"instantiateStreaming",
		"DecompressionStream",
		"caches.open",
		"window.__tolBootEn",
		"mygo:locale",
		"Developer toolbox",
		"应用加载失败",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("index.html 缺少 %q", want)
		}
	}
	if !strings.Contains(s, "v1.2.3") {
		t.Fatal("index.html 缺少版本号")
	}
	for _, f := range []string{"tol.abc123.wasm.gz", "favicon.svg", "BUILD_VERSION.txt", ".nojekyll"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("缺少产物 %s: %v", f, err)
		}
	}
}
