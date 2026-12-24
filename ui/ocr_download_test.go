//go:build !js

package ui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/platform"
)

func withOCRDownloadBases(t *testing.T, bases []string) {
	t.Helper()
	prev := ocrDownloadMirrorBases
	ocrDownloadMirrorBases = func() []string { return bases }
	t.Cleanup(func() { ocrDownloadMirrorBases = prev })
}

func shaSpecFor(data []byte) platform.OCRDownload {
	sum := sha256.Sum256(data)
	return platform.OCRDownload{Name: "x.bin", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
}

func TestDownloadVerifiedOCRPicksFastestMirror(t *testing.T) {
	good := []byte("good ocr payload")
	var fast, slow atomic.Int32
	slowStarted := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/fast", func(w http.ResponseWriter, r *http.Request) {
		fast.Add(1)
		// 等慢镜像的请求确实进入 handler 再返回，否则快速的本地响应可能在另一个
		// goroutine 被调度前就结束下载，slow 计数为 0，导致并发断言偶发失败。
		select {
		case <-slowStarted:
		case <-time.After(2 * time.Second):
			return
		}
		_, _ = w.Write(good)
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		slow.Add(1)
		select {
		case slowStarted <- struct{}{}:
		default:
		}
		select {
		case <-time.After(800 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		_, _ = w.Write(good)
	})
	mux.HandleFunc("/direct", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(800 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		_, _ = w.Write(good)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	withOCRDownloadBases(t, []string{srv.URL + "/slow?u=", srv.URL + "/fast?u="})
	out := filepath.Join(t.TempDir(), "out.bin")
	start := time.Now()
	spec := shaSpecFor(good)
	spec.URL = srv.URL + "/direct"
	var lastPercent int
	err := new(App).downloadVerifiedOCRFile(context.Background(), spec, out, func(p ghDlProgress) {
		if p.Percent >= 0 {
			lastPercent = p.Percent
		}
	})
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	got, _ := os.ReadFile(out)
	if string(got) != string(good) {
		t.Fatalf("out = %q", got)
	}
	if fast.Load() == 0 || slow.Load() == 0 {
		t.Fatalf("expected concurrent mirror attempts, fast=%d slow=%d", fast.Load(), slow.Load())
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("fast mirror did not win: elapsed %v", time.Since(start))
	}
	if lastPercent != 0 && lastPercent != 100 {
		t.Fatalf("unexpected progress percent %d", lastPercent)
	}
}

func TestDownloadVerifiedOCRRejectsCorruptMirrorAndRetries(t *testing.T) {
	good := []byte("this is the correctly verified payload")
	bad := []byte("wrong content from a bad mirror")
	var fastHits, slowHits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/fast", func(w http.ResponseWriter, r *http.Request) {
		fastHits.Add(1)
		_, _ = w.Write(bad)
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		slowHits.Add(1)
		time.Sleep(40 * time.Millisecond)
		_, _ = w.Write(good)
	})
	mux.HandleFunc("/direct", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		_, _ = w.Write(bad)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	withOCRDownloadBases(t, []string{srv.URL + "/slow?u=", srv.URL + "/fast?u="})
	out := filepath.Join(t.TempDir(), "out.bin")
	spec := shaSpecFor(good)
	spec.URL = srv.URL + "/direct"
	if err := new(App).downloadVerifiedOCRFile(context.Background(), spec, out, nil); err != nil {
		t.Fatalf("download with corrupt fastest mirror should succeed via retry: %v", err)
	}
	got, _ := os.ReadFile(out)
	if string(got) != string(good) {
		t.Fatalf("out = %q", got)
	}
	if fastHits.Load() == 0 || slowHits.Load() == 0 {
		t.Fatalf("expected corrupt mirror attempt then retry, fast=%d slow=%d", fastHits.Load(), slowHits.Load())
	}
}

func TestDownloadVerifiedOCRAllCorruptFailsCleanly(t *testing.T) {
	want := []byte("expected payload")
	bad := []byte("bad")
	var hits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/m1", func(w http.ResponseWriter, r *http.Request) { hits.Add(1); _, _ = w.Write(bad) })
	mux.HandleFunc("/m2", func(w http.ResponseWriter, r *http.Request) { hits.Add(1); _, _ = w.Write(bad) })
	mux.HandleFunc("/direct", func(w http.ResponseWriter, r *http.Request) { hits.Add(1); _, _ = w.Write(bad) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	withOCRDownloadBases(t, []string{srv.URL + "/m1?u=", srv.URL + "/m2?u="})
	out := filepath.Join(t.TempDir(), "out.bin")
	spec := shaSpecFor(want)
	spec.URL = srv.URL + "/direct"
	err := new(App).downloadVerifiedOCRFile(context.Background(), spec, out, nil)
	if err == nil {
		t.Fatal("all-corrupt download should fail")
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatalf("verified output should not exist: %v", statErr)
	}
	if _, statErr := os.Stat(out + ".part"); !os.IsNotExist(statErr) {
		t.Fatalf(".part should be cleaned: %v", statErr)
	}
	if hits.Load() < 2 {
		t.Fatalf("expected iterating over mirrors, hits=%d", hits.Load())
	}
}

func TestDownloadVerifiedOCRCancelRemovesPartial(t *testing.T) {
	data := []byte("partial data for cancel")
	started := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		close(started)
		w.Header().Set("Content-Length", "999999")
		w.WriteHeader(200)
		_, _ = w.Write(data)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	withOCRDownloadBases(t, []string{srv.URL + "/slow?u="})
	out := filepath.Join(t.TempDir(), "out.bin")
	spec := shaSpecFor(data)
	spec.URL = srv.URL + "/direct"
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()
	err := new(App).downloadVerifiedOCRFile(ctx, spec, out, nil)
	if err == nil {
		t.Fatal("cancel should fail")
	}
	if _, statErr := os.Stat(out + ".part"); !os.IsNotExist(statErr) {
		t.Fatalf(".part left after cancel: %v", statErr)
	}
}

// TestOCRRealMirrorDownload 是联网门控验证：真实经内置镜像竞速下载官方安装包与
// 固定 commit 的模型，并复验清单中的大小 / SHA-256；不执行安装包。默认跳过。
func TestOCRRealMirrorDownload(t *testing.T) {
	if os.Getenv("TOL_OCR_NETWORK_TEST") != "1" {
		t.Skip("set TOL_OCR_NETWORK_TEST=1 to exercise real GitHub mirrors")
	}
	dir := t.TempDir()
	a := &App{}
	items := []platform.OCRDownload{platform.OCRInstaller}
	for _, m := range platform.OCRModels() {
		items = append(items, m.OCRDownload)
	}
	for _, spec := range items {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		out := filepath.Join(dir, spec.Name)
		start := time.Now()
		var last int
		err := a.downloadVerifiedOCRFile(ctx, spec, out, func(p ghDlProgress) {
			if p.Percent > last {
				last = p.Percent
			}
		})
		cancel()
		if err != nil {
			t.Fatalf("real download %s failed: %v", spec.Name, err)
		}
		if err := platform.VerifyOCRDownload(out, spec); err != nil {
			t.Fatalf("real download %s failed verification: %v", spec.Name, err)
		}
		data, _ := os.ReadFile(out)
		sum := sha256.Sum256(data)
		fmt.Printf("OCR real download %s: %d bytes, sha256=%s, elapsed=%v, maxPercent=%d\n",
			spec.Name, len(data), hex.EncodeToString(sum[:]), time.Since(start), last)
	}
}
