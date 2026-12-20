package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func newIDTestApp() *App {
	return &App{
		lang:        mgo.NewSignal(i18n.ZhHans),
		idKind:      mgo.NewSignal("ulid"),
		idCount:     mgo.NewSignal(float64(5)),
		idLength:    mgo.NewSignal(float64(21)),
		idOut:       mgo.NewSignal(""),
		idErr:       mgo.NewSignal(""),
		idRows:      mgo.NewSignal[*[]string](nil),
		idLowerULID: mgo.NewSignal(false),
		historyRev:  mgo.NewSignal(0),
		suppressHis: true,
	}
}

func idRowsOf(a *App) []string {
	if p := a.idRows.Peek(); p != nil {
		return *p
	}
	return nil
}

func TestIDRowsLowercaseAndFormats(t *testing.T) {
	a := newIDTestApp()
	a.suppressHis = false
	a.idKind.Set("ulid")
	a.idCount.Set(3)
	a.idLength.Set(21)
	a.idLowerULID.Set(false)
	a.runID()
	rows := idRowsOf(a)
	if len(rows) != 3 || a.idErr.Peek() != "" {
		t.Fatalf("ULID rows=%v err=%q", rows, a.idErr.Peek())
	}
	for i, id := range rows {
		if len(id) != 26 {
			t.Errorf("ULID[%d] length=%d, want 26: %q", i, len(id), id)
		}
		if id != strings.ToUpper(id) {
			t.Errorf("default ULID[%d] should be uppercase: %q", i, id)
		}
	}
	if a.idOut.Peek() != strings.Join(rows, "\n") {
		t.Fatalf("idOut report mismatch: %q vs %v", a.idOut.Peek(), rows)
	}

	// ULID 小写选项：切换后整批小写；同时仍为 26 位 Crockford 字符。
	a.idLowerULID.Set(true)
	a.runID()
	rows = idRowsOf(a)
	joined := strings.Join(rows, "")
	if len(rows) != 3 || !strings.ContainsAny(joined, "abcdefghjkmnpqrstvwxyz") || strings.ContainsAny(joined, "ILOU") {
		t.Fatalf("lowercase ULID rows = %v", rows)
	}
	for i, id := range rows {
		if len(id) != 26 || id != strings.ToLower(id) {
			t.Errorf("lowercase ULID[%d] = %q", i, id)
		}
	}

	// UUID v7：小写选项不改变标准格式；版本位 7，变体位 8/9/a/b。
	a.idKind.Set("uuid7")
	a.idCount.Set(2)
	a.runID()
	rows = idRowsOf(a)
	if len(rows) != 2 || a.idErr.Peek() != "" {
		t.Fatalf("UUID rows=%v err=%q", rows, a.idErr.Peek())
	}
	for i, id := range rows {
		if len(id) != 36 || id[14] != '7' || !strings.ContainsRune("89ab", rune(id[19])) || id != strings.ToLower(id) {
			t.Errorf("UUID v7[%d] = %q", i, id)
		}
	}

	// NanoID：长度随配置（小写选项不应缩短或改动字母表）。
	a.idKind.Set("nanoid")
	a.idCount.Set(4)
	a.idLength.Set(12)
	a.runID()
	rows = idRowsOf(a)
	if len(rows) != 4 || a.idErr.Peek() != "" {
		t.Fatalf("NanoID rows=%v err=%q", rows, a.idErr.Peek())
	}
	for i, id := range rows {
		if len(id) != 12 {
			t.Errorf("NanoID[%d] length=%d, want 12: %q", i, len(id), id)
		}
	}

	// 非法数量：清掉旧行 / 报告并报错；改回合法值自动恢复。
	a.idCount.Set(0)
	a.runID()
	if a.idErr.Peek() == "" || idRowsOf(a) != nil || a.idOut.Peek() != "" {
		t.Fatalf("invalid count: err=%q rows=%v out=%q", a.idErr.Peek(), idRowsOf(a), a.idOut.Peek())
	}
	a.idCount.Set(2)
	a.idKind.Set("ulid")
	a.idLength.Set(21)
	a.runID()
	if a.idErr.Peek() != "" || len(idRowsOf(a)) != 2 || idRowsOf(a)[0] != strings.ToLower(idRowsOf(a)[0]) {
		t.Fatalf("recovered lower ULID: err=%q rows=%v", a.idErr.Peek(), idRowsOf(a))
	}
	if len(a.history) != 0 {
		t.Fatalf("ID generation unexpectedly wrote history: %d", len(a.history))
	}
}

func TestIDInitialBatchFromNewApp(t *testing.T) {
	b := NewApp("ux-test")
	rows := idRowsOf(b)
	if len(rows) != 5 {
		t.Fatalf("NewApp should prepare 5 initial ULIDs, got %d: %v", len(rows), rows)
	}
	for i, id := range rows {
		if len(id) != 26 || id != strings.ToUpper(id) {
			t.Errorf("initial ULID[%d] = %q", i, id)
		}
	}
	if b.idOut.Peek() != strings.Join(rows, "\n") {
		t.Fatalf("initial idOut report mismatch")
	}
}
