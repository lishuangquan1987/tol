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

func withTestServers(t *testing.T, nitrxBody, md5decBody string, status int) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		if strings.Contains(r.URL.Path, "/md5db/") {
			w.Write([]byte(nitrxBody))
			return
		}
		w.Write([]byte(md5decBody))
	}))
	t.Cleanup(srv.Close)
	nitrxgenURL = srv.URL + "/md5db/"
	md5decryptURL = srv.URL + "/api/?action=lookup&hash="
}

func TestLookupMD5Nitrxgen(t *testing.T) {
	withTestServers(t, "password", "", 0)
	got, err := LookupMD5(md5hex("password"), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Provider != "nitrxgen.net" || got[0].Plaintext != "password" {
		t.Errorf("got %+v", got)
	}
}

func TestLookupMD5MD5decrypt(t *testing.T) {
	withTestServers(t, "", `{"success":true,"results":[{"found":true,"plaintext":"hunter2"}]}`, 0)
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
	withTestServers(t, "not-the-answer", `{"found":true,"plaintext":"wrong"}`, 0)
	_, err := LookupMD5(md5hex("password"), "k")
	if err == nil {
		t.Error("错误明文应被复核丢弃并报未命中")
	}
}

func TestLookupMD5Empty(t *testing.T) {
	withTestServers(t, "", "", 0)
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
