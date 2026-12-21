//go:build !js

package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReviewFixRootGhHTTPGetBodyCapsTotalBytes(t *testing.T) {
	// 大量短行：旧实现每个 token 都 <1MiB，但累计没有上限；新实现按总字节拒绝。
	large := strings.Repeat("x\n", maxGhResponseBytes/2+16)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(large))
	}))
	defer srv.Close()
	client := &http.Client{Timeout: 3 * time.Second}
	if _, err := httpGetBody(client, srv.URL); err == nil {
		t.Fatalf("oversized multi-line response (%d bytes) was accepted; want total-byte error", len(large))
	}

	small := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("line1\nline2\n"))
	}))
	defer small.Close()
	got, err := httpGetBody(client, small.URL)
	if err != nil || got != "line1\nline2\n" {
		t.Fatalf("small response: got=%q err=%v", got, err)
	}
}
