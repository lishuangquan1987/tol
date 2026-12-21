package platform

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func withTestServers(t *testing.T, nitrxBody, gromwebPage, md5decBody string, status int) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		switch {
		case strings.Contains(r.URL.Path, "/md5db/"):
			w.Write([]byte(nitrxBody))
		case r.URL.Query().Has("md5"):
			w.Write([]byte(gromwebPage))
		default:
			w.Write([]byte(md5decBody))
		}
	}))
	t.Cleanup(srv.Close)
	nitrxgenURL = srv.URL + "/md5db/"
	gromwebURL = srv.URL + "/grom/?md5="
	md5decryptURL = srv.URL + "/api/?action=lookup&hash="
}

// gromwebHitPage 构造一页「反查成功」的 gromweb 页面（含固定锚点）。
func gromwebHitPage(plain string) string {
	return `<html><p>The hash was successfully reversed into the string <a class="String" href="/?string=` + plain + `">` + plain + `</a></p></html>`
}

func TestLookupMD5Nitrxgen(t *testing.T) {
	withTestServers(t, "password", "", "", 0)
	got, err := LookupMD5(md5hex("password"), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Provider != "nitrxgen.net" || got[0].Plaintext != "password" {
		t.Errorf("got %+v", got)
	}
}

func TestLookupMD5Gromweb(t *testing.T) {
	withTestServers(t, "", gromwebHitPage("hunter2"), "", 0)
	got, err := LookupMD5(md5hex("hunter2"), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Provider != "md5.gromweb.com" || got[0].Plaintext != "hunter2" {
		t.Errorf("got %+v", got)
	}
}

func TestLookupMD5GromwebNotFound(t *testing.T) {
	// 未命中页：没有 successfully reversed 锚点 → 不产生结果
	withTestServers(t, "", "<html><p>not found</p></html>", "", 0)
	if _, err := LookupMD5(md5hex("password"), ""); err == nil {
		t.Error("未命中应报错")
	}
}

func TestLookupMD5GromwebHTMLEntity(t *testing.T) {
	// 明文含 HTML 实体（如 a&amp;b）应还原
	withTestServers(t, "", gromwebHitPage("a&amp;b&lt;c"), "", 0)
	got, err := LookupMD5(md5hex("a&b<c"), "")
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Plaintext != "a&b<c" {
		t.Errorf("plaintext=%q", got[0].Plaintext)
	}
}

func TestLookupMD5MD5decrypt(t *testing.T) {
	withTestServers(t, "", "", `{"success":true,"results":[{"found":true,"plaintext":"hunter2"}]}`, 0)
	got, err := LookupMD5(md5hex("hunter2"), "test-key")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Provider != "md5decrypt.net" || got[0].Plaintext != "hunter2" {
		t.Errorf("got %+v", got)
	}
}

func TestLookupMD5WrongPlaintextRejected(t *testing.T) {
	// 渠道返回的明文与目标哈希不一致 → 必须被本地复核丢弃
	withTestServers(t, "not-the-answer", "", `{"found":true,"plaintext":"wrong"}`, 0)
	_, err := LookupMD5(md5hex("password"), "k")
	if err == nil {
		t.Error("错误明文应被复核丢弃并报未命中")
	}
}

func TestLookupMD5Empty(t *testing.T) {
	withTestServers(t, "", "", "", 0)
	_, err := LookupMD5(md5hex("zzzz-not-there"), "")
	if err == nil {
		t.Error("全部未命中应报错")
	}
}

func TestLookupMD5BadHash(t *testing.T) {
	if _, err := LookupMD5("nope", ""); err == nil {
		t.Error("非法哈希应报错")
	}
}

func TestParseMd5decryptJSON(t *testing.T) {
	cases := []struct {
		body  string
		plain string
		found bool
	}{
		{`{"success":true,"results":[{"found":true,"plaintext":"abc"}]}`, "abc", true},
		{`{"success":true,"found":1,"results":[]}`, "", false},
		{`{"success":false}`, "", false},
		{`{"found":true,"plaintext":"with \"quote\" and \n newline","results":[{"found":true,"plaintext":"with \"quote\" and \n newline"}]}`, "with \"quote\" and \n newline", true},
		{`{"results":[{"found":false}]}`, "", false},
	}
	for _, c := range cases {
		var resp md5decryptResp
		if err := json.Unmarshal([]byte(c.body), &resp); err != nil {
			t.Errorf("unmarshal(%q) err=%v", c.body, err)
			continue
		}
		plain, found := "", false
		for _, r := range resp.Results {
			if r.Found {
				plain, found = r.Plaintext, true
				break
			}
		}
		if plain != c.plain || found != c.found {
			t.Errorf("parse(%q) = %q,%v; want %q,%v", c.body, plain, found, c.plain, c.found)
		}
	}
}

func TestHTTPDoCapsTotalBody(t *testing.T) {
	// 旧实现只限制单行 1 MiB：大量短行可以让拼接后的总内存无限增长。
	// 现在必须按总字节数封顶并返回错误。
	var big strings.Builder
	for big.Len() <= maxHashAPIBody+128 {
		big.WriteString("x\n")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(big.String()))
	}))
	defer srv.Close()
	client := &http.Client{}
	body, err := httpGet(client, srv.URL)
	if err == nil {
		t.Fatalf("oversize response should error, got %d bytes", len(body))
	}
	if body != "" {
		t.Fatalf("oversize response must not return partial body, got %d bytes", len(body))
	}

	// 正常大小（含换行）原样返回。
	small := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("line1\nline2\n"))
	}))
	defer small.Close()
	body, err = httpGet(client, small.URL)
	if err != nil {
		t.Fatal(err)
	}
	if body != "line1\nline2\n" {
		t.Fatalf("small body = %q", body)
	}
}
