package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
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
