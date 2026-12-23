//go:build !js

package ui

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

// 下载中的「取消」真正中止下载：ctx 被取消、占位解除、附件行不再显示进度、提示已取消；
// 迟到的失败回调不会把状态写成「failed」。
func TestGhDownloadCancelReallyAborts(t *testing.T) {
	setupTempGhAppData(t)
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()
	origSave, origDownload := ghSaveDialog, ghDownloadViaMirrors
	defer func() { ghSaveDialog, ghDownloadViaMirrors = origSave, origDownload }()
	ghSaveDialog = func(opts mygo.SaveDialogOptions) (string, error) { return "/tmp/stub/app.zip", nil }
	started := make(chan struct{}, 1)
	aborted := make(chan struct{}, 1)
	ghDownloadViaMirrors = func(a *App, ctx context.Context, asset ghx.Asset, fallbacks []string, outPath string, progress func(ghDlProgress)) (string, error) {
		started <- struct{}{}
		<-ctx.Done()
		aborted <- struct{}{}
		return "", ctx.Err()
	}
	a := newGhTestApp()
	a.lang.Set(i18n.ZhHans)
	a.ghTree = []ghRepoNode{{
		Repo:     ghx.RepoSummary{FullName: "x/y"},
		Releases: []ghx.Release{{TagName: "v1", Assets: []ghx.Asset{{Name: "app.zip", Size: 100, DownloadURL: "https://github.com/x/y/releases/download/v1/app.zip"}}}},
	}}
	key := ghAssetKey(0, "v1", "app.zip")
	a.ghDownloadAsset(0, 0, 0)
	waitFixSignal(t, started, "download stub start")
	if !a.ghDownloading {
		t.Fatal("download should be running")
	}

	a.ghCancelDownload()
	select {
	case <-aborted:
	case <-time.After(2 * time.Second):
		t.Fatal("cancel did not abort the in-flight download")
	}
	if a.ghDownloading || a.ghDlCancel != nil {
		t.Fatalf("cancel should release the download slot: downloading=%v", a.ghDownloading)
	}
	if _, still := a.ghDownloads[key]; still {
		t.Fatalf("canceled download should not keep a progress entry: %v", a.ghDownloads)
	}
	if got, want := a.ghBrowseMsg.Peek(), i18n.T(i18n.ZhHans, "gh.dl_canceled"); got != want {
		t.Fatalf("cancel notice = %q, want %q", got, want)
	}
}

// 竞速采样：两个镜像里吞吐高的胜出（即便它更晚返回响应头），内容完整落盘；
// 用户取消时删除 .part 并返回取消错误。
func TestGhDownloadPicksFastestMirrorAndCancelRemovesPart(t *testing.T) {
	a := newGhTestApp()
	dir := t.TempDir()
	payload := strings.Repeat("x", 1024*1024)
	// 快镜像：首字节晚 400 ms，之后不限速；慢镜像：立即响应，但每 8 KB 停 10 ms（约 800 KB/s）。
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(400 * time.Millisecond)
		_, _ = io.WriteString(w, payload)
	}))
	defer fast.Close()
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 慢镜像返回不同的内容：若它胜出，落盘内容就不是 fast 的 x 串，测试能分辨。
		payload := strings.ReplaceAll(payload, "x", "y")
		for i := 0; i < len(payload); i += 8192 {
			end := i + 8192
			if end > len(payload) {
				end = len(payload)
			}
			_, _ = io.WriteString(w, payload[i:end])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			time.Sleep(10 * time.Millisecond)
		}
	}))
	defer slow.Close()
	asset := ghx.Asset{Name: "bin.zip", Size: int64(len(payload)), DownloadURL: "/bin.zip"}

	out := dir + "/bin.zip"
	var last ghDlProgress
	path, err := a.downloadViaMirrorsCtx(context.Background(), asset, []string{slow.URL, fast.URL}, out, func(p ghDlProgress) { last = p })
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != payload {
		t.Fatalf("downloaded content mismatch: err=%v len=%d", err, len(data))
	}
	if last.Percent != 100 {
		t.Fatalf("final progress should be 100%%: %+v", last)
	}

	// 取消：只给慢镜像，读到一半取消 → 返回取消错误且不留 .part。
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(250 * time.Millisecond)
		cancel()
	}()
	_, err = a.downloadViaMirrorsCtx(ctx, asset, []string{slow.URL}, dir+"/canceled.zip", nil)
	if err == nil || ctx.Err() == nil {
		t.Fatalf("canceled download should fail with the context error: %v", err)
	}
	if _, statErr := os.Stat(dir + "/canceled.zip.part"); !os.IsNotExist(statErr) {
		t.Fatalf("cancel must remove the partial file: %v", statErr)
	}
}
