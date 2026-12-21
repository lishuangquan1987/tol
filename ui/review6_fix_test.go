//go:build !js

package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

func review6PNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReview6GhAvatarIsAsyncCachedAndNegativeCached(t *testing.T) {
	oldHook := postUIHook
	callbacks := make(chan func(), 8)
	postUIHook = func(fn func()) { callbacks <- fn }
	defer func() { postUIHook = oldHook }()

	release := make(chan struct{})
	var hits atomic.Int32
	pngData := review6PNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		<-release
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngData)
	}))
	defer srv.Close()

	a := NewApp("review6")
	result := make(chan mgo.ImageSource, 1)
	go func() { result <- a.ghFetchAvatar(srv.URL) }()
	select {
	case src := <-result:
		if src != nil {
			t.Fatal("first uncached render must return placeholder immediately, not wait for network")
		}
	case <-time.After(400 * time.Millisecond):
		close(release)
		t.Fatal("ghFetchAvatar blocked the render thread on network")
	}
	close(release)
	select {
	case cb := <-callbacks:
		cb()
	case <-time.After(2 * time.Second):
		t.Fatal("avatar download did not post completion to UI thread")
	}
	a.ghAvatarMu.Lock()
	src := a.ghAvatars[srv.URL]
	a.ghAvatarMu.Unlock()
	if src == nil {
		t.Fatal("downloaded avatar was not cached")
	}
	if a.ghTreeRev.Peek() == 0 {
		t.Fatal("avatar completion did not bump ghTreeRev to redraw")
	}
	if got := a.ghFetchAvatar(srv.URL); got == nil {
		t.Fatal("cached avatar should be returned synchronously")
	}
	if hits.Load() != 1 {
		t.Fatalf("cached avatar hit server %d times, want 1", hits.Load())
	}

	// 失败也做负缓存：后续重建不重复请求。
	var failHits atomic.Int32
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		failHits.Add(1)
		http.Error(w, "no avatar", http.StatusInternalServerError)
	}))
	defer failSrv.Close()
	if got := a.ghFetchAvatar(failSrv.URL); got != nil {
		t.Fatal("first failed fetch should return nil placeholder")
	}
	select {
	case cb := <-callbacks:
		cb()
	case <-time.After(2 * time.Second):
		t.Fatal("failed avatar download did not post completion")
	}
	if got := a.ghFetchAvatar(failSrv.URL); got != nil {
		t.Fatal("negative-cached avatar should stay placeholder")
	}
	if failHits.Load() != 1 {
		t.Fatalf("failed avatar retried %d times across renders, want 1", failHits.Load())
	}
}

type review6CloseBody struct {
	*strings.Reader
	closed *atomic.Int32
	once   sync.Once
}

func (b *review6CloseBody) Close() error {
	b.once.Do(func() { b.closed.Add(1) })
	return nil
}

type review6Transport struct {
	created      *atomic.Int32
	closed       *atomic.Int32
	delay        time.Duration
	ignoreCancel bool
}

func (rt *review6Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.created.Add(1)
	if rt.delay > 0 {
		if rt.ignoreCancel {
			time.Sleep(rt.delay)
		} else {
			select {
			case <-time.After(rt.delay):
			case <-req.Context().Done():
				return nil, req.Context().Err()
			}
		}
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       &review6CloseBody{Reader: strings.NewReader("payload-" + req.URL.Host), closed: rt.closed},
		Request:    req,
	}, nil
}

func TestReview6DownloadViaMirrorsClosesAllLosingStreams(t *testing.T) {
	oldClient := ghStreamHTTPClient
	t.Cleanup(func() { ghStreamHTTPClient = oldClient })
	var created, closed atomic.Int32
	rt := &review6Transport{created: &created, closed: &closed}
	ghStreamHTTPClient = func() *http.Client { return &http.Client{Transport: rt} }

	a := &App{}
	outPath := filepath.Join(t.TempDir(), "asset.bin")
	asset := ghx.Asset{Name: "asset.bin", Size: 16, DownloadURL: "https://github.com/o/r/releases/download/v1/asset.bin"}
	got, err := a.downloadViaMirrors(asset, []string{"https://m1.example/", "https://m2.example/", "https://m3.example/"}, outPath, nil)
	if err != nil {
		t.Fatalf("downloadViaMirrors: %v", err)
	}
	if got != outPath {
		t.Fatalf("path = %q, want %q", got, outPath)
	}
	if data, err := os.ReadFile(outPath); err != nil || len(data) == 0 {
		t.Fatalf("downloaded output missing: len=%d err=%v", len(data), err)
	}
	if created.Load() != 3 || closed.Load() != created.Load() {
		t.Fatalf("response bodies leaked: created=%d closed=%d, want all 3 closed", created.Load(), closed.Load())
	}
}

func TestReview6GHOpenStreamHeaderTimeoutClosesLateResponse(t *testing.T) {
	oldTimeout := ghMirrorTimeout
	ghMirrorTimeout = 20 * time.Millisecond
	defer func() { ghMirrorTimeout = oldTimeout }()
	var created, closed atomic.Int32
	rt := &review6Transport{created: &created, closed: &closed, delay: 80 * time.Millisecond, ignoreCancel: true}
	client := &http.Client{Transport: rt}
	if _, err := ghOpenStream(context.Background(), client, "https://slow.example/file"); err == nil {
		t.Fatal("slow response header should time out")
	}
	if created.Load() != 1 || closed.Load() != 1 {
		t.Fatalf("late timed-out response leaked: created=%d closed=%d", created.Load(), closed.Load())
	}
}

func TestReview6ShotAndTrayMessagesRetranslate(t *testing.T) {
	a := NewApp("review6")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true
	a.setShotErr(i18n.E("shot.capture_failed", errors.New("boom")))
	a.setShotMsg("shot.copied")
	a.trayErrRaw = i18n.E("settings.tray_failed", errors.New("boom"))
	a.trayErr.Set(a.errText(a.trayErrRaw))
	if !strings.Contains(a.shotErr.Peek(), "截屏失败") || a.shotMsg.Peek() != "已复制到剪贴板" || !strings.Contains(a.trayErr.Peek(), "托盘图标创建失败") {
		t.Fatalf("zh shot/tray state = err:%q msg:%q tray:%q", a.shotErr.Peek(), a.shotMsg.Peek(), a.trayErr.Peek())
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	a.refreshDesktopUI()
	if !strings.Contains(a.shotErr.Peek(), "Screen capture failed: boom") {
		t.Fatalf("shotErr not retranslated: %q", a.shotErr.Peek())
	}
	if a.shotMsg.Peek() != "Copied to clipboard" {
		t.Fatalf("shotMsg not retranslated: %q", a.shotMsg.Peek())
	}
	if !strings.Contains(a.trayErr.Peek(), "Could not create the tray icon: boom") {
		t.Fatalf("trayErr not retranslated: %q", a.trayErr.Peek())
	}
	a.setShotErr(nil)
	a.setShotMsg("")
	a.lang.Set(i18n.ZhHans)
	a.refreshOutputs()
	if a.shotErr.Peek() != "" || a.shotMsg.Peek() != "" {
		t.Fatalf("cleared shot state resurrected: err=%q msg=%q", a.shotErr.Peek(), a.shotMsg.Peek())
	}
}

func TestReview6ShotLifecycleSystemCloseAndPinForget(t *testing.T) {
	a := &App{shotOpen: true}
	ed := &shotEditor{app: a, restoreMain: true}
	ed.afterWindowClosed()
	if a.shotOpen || ed.restoreMain || ed.win != nil {
		t.Fatalf("afterWindowClosed: open=%v restore=%v win=%v", a.shotOpen, ed.restoreMain, ed.win)
	}
	ed.afterWindowClosed() // 幂等

	oldPins := shotPins
	t.Cleanup(func() { shotPins = oldPins })
	p1 := &shotPin{app: &App{}, img: image.NewRGBA(image.Rect(0, 0, 2, 2)), w: 2, h: 2, dragging: true}
	p2 := &shotPin{app: &App{}}
	shotPins = []*shotPin{p1, p2}
	p1.forget()
	if len(shotPins) != 1 || shotPins[0] != p2 {
		t.Fatalf("pin forget left %d pins, want only p2", len(shotPins))
	}
	if p1.img != nil || p1.bm != nil || p1.win != nil || p1.dragging {
		t.Fatalf("forgotten pin still holds resources: %+v", p1)
	}
	p1.forget() // 幂等，不影响 p2
	if len(shotPins) != 1 || shotPins[0] != p2 {
		t.Fatalf("second forget changed remaining pins: %d", len(shotPins))
	}
}

func TestReview6FileDropErrorDoesNotPolluteShotPage(t *testing.T) {
	a := NewApp("review6")
	a.lang.Set(i18n.ZhHans)
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	a.selected.Set("home")
	tt.Frame()
	a.handleFileDrop(filepath.Join(t.TempDir(), "missing.txt"))
	if a.shotErr.Peek() != "" {
		t.Fatalf("file drop read failure leaked into shotErr: %q", a.shotErr.Peek())
	}
	if !strings.Contains(a.homeDropErr.Peek(), "Failed to read the file") && !strings.Contains(a.homeDropErr.Peek(), "读取文件失败") {
		t.Fatalf("file drop read failure not shown on home: %q", a.homeDropErr.Peek())
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	if !strings.Contains(a.homeDropErr.Peek(), "Failed to read the file") {
		t.Fatalf("home drop error not retranslated: %q", a.homeDropErr.Peek())
	}
	bad := filepath.Join(t.TempDir(), "binary.bin")
	if err := os.WriteFile(bad, []byte{0, 'x', 'y'}, 0o644); err != nil {
		t.Fatal(err)
	}
	a.handleFileDrop(bad)
	if a.shotErr.Peek() != "" || !strings.Contains(a.homeDropErr.Peek(), "neither a supported image") {
		t.Fatalf("non-text drop state: shotErr=%q homeErr=%q", a.shotErr.Peek(), a.homeDropErr.Peek())
	}
	// 平台层读取错误本身应带可本地化前缀，而不是裸英文 OS 错误。
	_, err := platform.ReadFile(filepath.Join(t.TempDir(), "missing.txt"))
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.platform.read_failed_detail" {
		t.Fatalf("ReadFile missing error = %v, want localized err.platform.read_failed_detail", err)
	}
	if msg := ie.Localize(i18n.En); !strings.Contains(msg, "Failed to read the file") {
		t.Fatalf("localized read error = %q", msg)
	}
}

func TestReview6RecipeImportPreservesI18nArgs(t *testing.T) {
	a := newRecipeTestApp()
	share := recipe.Encode([]recipe.Step{{Op: "bogus_op"}})
	a.importRecipeShare(share)
	if a.recipeErr.Peek() != "err.recipe.op" || len(a.recipeErrArgs) == 0 {
		t.Fatalf("recipe import err key=%q args=%v, want err.recipe.op with op arg", a.recipeErr.Peek(), a.recipeErrArgs)
	}
	msg := i18n.T(i18n.ZhHans, a.recipeErr.Peek(), a.recipeErrArgs...)
	if strings.Contains(msg, "%s") || strings.Contains(msg, "%!") || !strings.Contains(msg, "bogus_op") {
		t.Fatalf("recipe import error rendered with missing args: %q", msg)
	}
}

func TestReview6EscapePickerStaleCallbackAndErrorRetranslate(t *testing.T) {
	oldPicker := pickImageFileData
	oldHook := postUIHook
	t.Cleanup(func() {
		pickImageFileData = oldPicker
		postUIHook = oldHook
	})
	postUIHook = func(fn func()) {} // 挂起 180ms 自动任务，测试只验证立即状态
	a := newEscapeTestApp()
	a.suppressHis = false
	var cb func(string, []byte, error)
	pickImageFileData = func(title string, filters []platform.FileFilter, done func(string, []byte, error)) {
		cb = done
	}
	a.escIn.Set("seed")
	a.escOut.Set("old-result")
	a.pickImageDataURI()
	a.escIn.Set("fresh")
	a.scheduleEscape()
	cb("late.png", []byte("late file"), nil)
	if a.escOut.Peek() != "old-result" || len(a.history) != 0 {
		t.Fatalf("stale picker overwrote state: out=%q history=%+v", a.escOut.Peek(), a.history)
	}
	// 新选择（期间未改输入）应立即生效并写一条历史。
	cb = nil
	a.pickImageDataURI()
	if cb == nil {
		t.Fatal("picker seam not invoked")
	}
	cb("new.png", []byte("new file"), nil)
	if !strings.HasPrefix(a.escOut.Peek(), "data:image/png;base64,") || a.escErr.Peek() != "" {
		t.Fatalf("fresh picker result: out=%q err=%q", a.escOut.Peek(), a.escErr.Peek())
	}
	if len(a.history) != 1 || a.history[0].Preview != "new.png" {
		t.Fatalf("fresh picker history = %+v", a.history)
	}

	// 选择器错误保存 raw，切语言后重译，且不被旧 lastEscOp 重跑覆盖。
	full := NewApp("review6")
	full.lang.Set(i18n.ZhHans)
	full.suppressHis = true
	full.escIn.Set("seed")
	full.escOut.Set("old")
	full.lastEscOp = "b64dec"
	cb = nil
	full.pickImageDataURI()
	if cb == nil {
		t.Fatal("picker seam not invoked on full app")
	}
	cb("bad.png", nil, i18n.E("err.platform.file_too_large", platform.MaxReadFileBytes>>20))
	if full.escOut.Peek() != "" || full.escPickErrRaw == nil || !strings.Contains(full.escErr.Peek(), "文件过大") {
		t.Fatalf("picker error state out=%q err=%q raw=%v", full.escOut.Peek(), full.escErr.Peek(), full.escPickErrRaw)
	}
	full.lang.Set(i18n.En)
	full.refreshOutputs()
	if !strings.Contains(full.escErr.Peek(), "File is too large") || full.escOut.Peek() != "" {
		t.Fatalf("picker error after EN refresh: out=%q err=%q", full.escOut.Peek(), full.escErr.Peek())
	}
	full.lang.Set(i18n.ZhHans)
	full.refreshOutputs()
	if !strings.Contains(full.escErr.Peek(), "文件过大") {
		t.Fatalf("picker error after ZH refresh: %q", full.escErr.Peek())
	}
}

func TestReview6EscapeClearThenLanguageSwitchStaysCleared(t *testing.T) {
	oldHook := postUIHook
	postUIHook = func(fn func()) {} // 模拟防抖尚未执行
	defer func() { postUIHook = oldHook }()
	a := NewApp("review6")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true
	a.escIn.Set("hello")
	a.lastEscOp = "escape"
	a.escOut.Set("old-result")
	a.escErr.Set("old-error")
	a.escIn.Set("")
	a.scheduleEscape()
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	if a.escOut.Peek() != "" || a.escErr.Peek() != "" || len(a.escSmart.Peek().Candidates) != 0 {
		t.Fatalf("empty escape input resurrected on language switch: out=%q err=%q smart=%+v", a.escOut.Peek(), a.escErr.Peek(), a.escSmart.Peek())
	}
}

func TestReview6JWTFormRejectsInvalidTTL(t *testing.T) {
	a := NewApp("review6")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true
	a.jwtSub.Set("u1")
	a.jwtClaims.Set("PREVIOUS-CLAIMS")
	for _, bad := range []string{"not-a-number", "10.5", "1e3", "-5", " 999999999999999999999999"} {
		a.jwtTTL.Set(bad)
		a.jwtSignErr.Set("")
		a.jwtSignErrRaw = nil
		a.runJWTForm()
		if a.jwtSignErr.Peek() == "" || a.jwtSignErrRaw == nil {
			t.Fatalf("TTL %q accepted silently: err=%q claims=%q", bad, a.jwtSignErr.Peek(), a.jwtClaims.Peek())
		}
		if a.jwtClaims.Peek() != "PREVIOUS-CLAIMS" {
			t.Fatalf("TTL %q replaced previous valid claims: %q", bad, a.jwtClaims.Peek())
		}
		if strings.Contains(a.jwtSignErr.Peek(), "%q") || strings.Contains(a.jwtSignErr.Peek(), "%!") {
			t.Fatalf("TTL %q raw placeholders in error: %q", bad, a.jwtSignErr.Peek())
		}
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	if !strings.Contains(a.jwtSignErr.Peek(), "TTL must be") {
		t.Fatalf("TTL error not retranslated: %q", a.jwtSignErr.Peek())
	}
	// 合法 0 / 空 / 正整数仍可生成 claims。
	for _, good := range []string{"", "0", "60"} {
		a.jwtTTL.Set(good)
		a.jwtSignErr.Set("")
		a.jwtSignErrRaw = nil
		a.runJWTForm()
		if a.jwtSignErr.Peek() != "" || !strings.Contains(a.jwtClaims.Peek(), `"sub":"u1"`) {
			t.Fatalf("valid TTL %q failed: err=%q claims=%q", good, a.jwtSignErr.Peek(), a.jwtClaims.Peek())
		}
	}
}
