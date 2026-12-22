package vaultx

import (
	"strings"
	"testing"
)

// 主流密码软件的 CSV 表头各自不同，解析器按别名对列；这里逐家验证。
func TestParseImportVendorCSVs(t *testing.T) {
	cases := []struct {
		name    string
		csv     string
		want    []Entry
		skipped int
		otp     int
	}{
		{"chrome", "name,url,username,password\nGitHub,https://github.com/,alice,s3cret\nGitLab,https://gitlab.com/,bob,pw2\n",
			[]Entry{{Title: "GitHub", URL: "https://github.com/", Username: "alice", Password: "s3cret"}, {Title: "GitLab", URL: "https://gitlab.com/", Username: "bob", Password: "pw2"}}, 0, 0},
		{"chrome-with-note", "name,url,username,password,note\nX,https://x.example,u,p,n\n", []Entry{{Title: "X", URL: "https://x.example", Username: "u", Password: "p", Note: "n"}}, 0, 0},
		{"firefox", "\"url\",\"username\",\"password\",\"httpRealm\",\"formActionOrigin\",\"guid\",\"timeCreated\"\n\"https://example.com\",\"carol\",\"pw3\",,,\"{abc}\",\"1\"\n",
			[]Entry{{Title: "example.com", URL: "https://example.com", Username: "carol", Password: "pw3"}}, 0, 0},
		{"bitwarden-csv", "type,favorite,name,notes,fields,login_uri,login_username,login_password,login_totp\n1,,Example,,,\"https://example.com\",dave,pw4,\n2,,A note,note text,,,,\n1,,Bank,,,\"https://bank.example\",erin,pw5,jotpauth://x\n",
			[]Entry{{Title: "Example", URL: "https://example.com", Username: "dave", Password: "pw4"}, {Title: "Bank", URL: "https://bank.example", Username: "erin", Password: "pw5"}}, 1, 1},
		{"bitwarden-legacy-csv", "favorite,uri,username,password,note\n,https://old.example,frank,pw6,\n", []Entry{{Title: "old.example", URL: "https://old.example", Username: "frank", Password: "pw6"}}, 0, 0},
		{"keepass", "\"Group\",\"Title\",\"Username\",\"Password\",\"URL\",\"Notes\"\n\"Web\",\"Site\",\"gina\",\"pw7\",\"https://site.example\",\"notes here\"\n", []Entry{{Title: "Site", URL: "https://site.example", Username: "gina", Password: "pw7", Note: "notes here"}}, 0, 0},
		{"1password", "Title,Url,Username,Password,OTPAuth,Favorite,Archived,Tags\nX,https://x.example,h,pw8,otpauth://t,FALSE,,\n", []Entry{{Title: "X", URL: "https://x.example", Username: "h", Password: "pw8"}}, 0, 1},
		{"lastpass", "url,username,password,totp,extra,name,grouping,fav\nhttps://y.example,i,pw9,,extra note,Y Web,Web,0\n", []Entry{{Title: "Y Web", URL: "https://y.example", Username: "i", Password: "pw9", Note: "extra note"}}, 0, 0},
		{"dashlane", "username,password,name,url,note\nj,pw10,Dash,https://dash.example,note\n", []Entry{{Title: "Dash", URL: "https://dash.example", Username: "j", Password: "pw10", Note: "note"}}, 0, 0},
		{"proton", "title,url,username,password,totp,note\nP,https://p.example,k,pw11,otp,n\n", []Entry{{Title: "P", URL: "https://p.example", Username: "k", Password: "pw11", Note: "n"}}, 0, 1},
		{"apple", "Title,URL,Username,Password,Notes,OTPAuth\nA,https://a.example,l,pw12,notes,\n", []Entry{{Title: "A", URL: "https://a.example", Username: "l", Password: "pw12", Note: "notes"}}, 0, 0},
		{"bom-crlf-quoted", "\xEF\xBB\xBFname,url,username,password\r\nSite,https://s.example,m,\"p,w\r\nline\"\r\n", []Entry{{Title: "Site", URL: "https://s.example", Username: "m", Password: "p,w\nline"}}, 0, 0},
		{"skip-empty-and-short-rows", "name,url,username,password\n,https://e.example,,pw\n,,,,\nNoPass,https://n.example,u,\n", []Entry{{Title: "e.example", URL: "https://e.example", Password: "pw"}, {Title: "NoPass", URL: "https://n.example", Username: "u"}}, 1, 0},
	}
	for _, c := range cases {
		res, err := ParseImport([]byte(c.csv))
		if err != nil {
			t.Errorf("%s: unexpected error %v", c.name, err)
			continue
		}
		if len(res.Entries) != len(c.want) || res.Skipped != c.skipped || res.OTP != c.otp {
			t.Errorf("%s: got %d entries skipped=%d otp=%d, want %d/%d/%d: %+v", c.name, len(res.Entries), res.Skipped, res.OTP, len(c.want), c.skipped, c.otp, res.Entries)
			continue
		}
		for i, w := range c.want {
			if res.Entries[i] != w {
				t.Errorf("%s[%d] = %+v, want %+v", c.name, i, res.Entries[i], w)
			}
		}
	}
}

// 标题自动补全与字段上限：空标题按网址主机名 / 账号 / 网址补；超长字段跳过；超长备注截断。
func TestParseImportTitleFallbackAndLimits(t *testing.T) {
	csv := "url,username,password,note\nhttps://host.example/path,,pw1,\n,u2,pw2,\nandroidapp://x,,pw3,\n" +
		"host.example/u4,pw4-long," + strings.Repeat("x", MaxFieldLen+1) + ",\n" +
		"https://note.example,n,pw5," + strings.Repeat("注", MaxNoteLen) + "\n"
	res, err := ParseImport([]byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 4 || res.Skipped != 1 {
		t.Fatalf("entries=%d skipped=%d: %+v", len(res.Entries), res.Skipped, res.Entries)
	}
	if res.Entries[0].Title != "host.example" || res.Entries[1].Title != "u2" || res.Entries[2].Title != "x" {
		t.Fatalf("title fallback: %+v", res.Entries[:3])
	}
	if res.Entries[3].Title != "note.example" || len(res.Entries[3].Note) > MaxNoteLen || !strings.HasPrefix(res.Entries[3].Note, "注") {
		t.Fatalf("note should be truncated at a rune boundary: len=%d", len(res.Entries[3].Note))
	}
}

// Bitwarden 明文 JSON：只取登录项，非登录项跳过，totp 计数。
func TestParseImportBitwardenJSON(t *testing.T) {
	doc := `{"encrypted":false,"items":[
	 {"type":1,"name":"Example","notes":"n1","login":{"username":"dave","password":"pw4","totp":"","uris":[{"uri":"https://example.com"}]}},
	 {"type":2,"name":"Secure note","notes":"secret","secureNote":{"type":0}},
	 {"type":"login","name":"Bank","login":{"username":"erin","password":"pw5","totp":"otpauth://x","uris":[{"uri":"https://bank.example"},{"uri":"https://alt"}]}},
	 {"type":1,"name":"NoLogin"},
	 {"type":3,"name":"Card","card":{}}
	]}`
	res, err := ParseImport([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 2 || res.Skipped != 3 || res.OTP != 1 {
		t.Fatalf("entries=%d skipped=%d otp=%d: %+v", len(res.Entries), res.Skipped, res.OTP, res.Entries)
	}
	if res.Entries[0].Title != "Example" || res.Entries[0].Note != "n1" || res.Entries[1].URL != "https://bank.example" || res.Entries[1].Password != "pw5" {
		t.Fatalf("parsed entries: %+v", res.Entries)
	}
}

// 无法识别 / 没有可导入内容时的错误。
func TestParseImportErrors(t *testing.T) {
	for name, in := range map[string]string{
		"empty":         "   ",
		"no-password":   "name,url,username\nA,https://a.example,u\n",
		"json-no-items": `{"encrypted":false}`,
	} {
		if _, err := ParseImport([]byte(in)); err == nil || !strings.Contains(err.Error(), "无法识别的导入文件") {
			t.Errorf("%s: err = %v, want import_format", name, err)
		}
	}
	if _, err := ParseImport([]byte("name,url,username,password\n,,,,\n,,,\n")); err == nil || !strings.Contains(err.Error(), "没有可导入的账号") {
		t.Errorf("only-invalid rows: err = %v, want import_empty", err)
	}
	if _, err := ParseImport([]byte(`{"items":[{"type":2,"name":"note"}]}`)); err == nil || !strings.Contains(err.Error(), "没有可导入的账号") {
		t.Errorf("only non-login items: err = %v, want import_empty", err)
	}
}

// Merge：账号 + 密码 + 网址（去末尾 /、去空白）相同视为重复；标题不参与；上限溢出计数。
func TestMergeDedupesAndRespectsLimit(t *testing.T) {
	existing := []Entry{{ID: "1", Title: "GitHub", Username: "alice", Password: "s3cret", URL: "https://github.com/"}}
	incoming := []Entry{
		{Title: "github.com", Username: "alice", Password: "s3cret", URL: "https://github.com"}, // 重复（末尾 / 差异）
		{Title: "Other", Username: "alice", Password: "s3cret", URL: " https://github.com/ "},   // 重复（空白差异）
		{Title: "New", Username: "bob", Password: "pw", URL: "https://gitlab.com"},
	}
	merged, added, dup, overflow := Merge(existing, incoming)
	if added != 1 || dup != 2 || overflow != 0 || len(merged) != 2 {
		t.Fatalf("added=%d dup=%d overflow=%d len=%d", added, dup, overflow, len(merged))
	}
	if merged[1].ID == "" || merged[1].UpdatedAt == "" || merged[1].Title != "New" {
		t.Fatalf("new entry should get ID and timestamp: %+v", merged[1])
	}
	full := make([]Entry, MaxEntries)
	for i := range full {
		full[i] = Entry{ID: string(rune('a'+i%26)) + itoa(i), Title: "t", Password: "p" + itoa(i)}
	}
	_, added, _, overflow = Merge(full, incoming)
	if added != 0 || overflow != 3 {
		t.Fatalf("limit: added=%d overflow=%d", added, overflow)
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}
