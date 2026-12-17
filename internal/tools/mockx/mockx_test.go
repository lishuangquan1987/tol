package mockx

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGenerateJSONDeterministic(t *testing.T) {
	opt := DefaultOptions()
	a, err := Generate(opt)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Generate(opt)
	if a != b {
		t.Fatal("same seed must produce same output")
	}
	opt.Seed = 7
	c, _ := Generate(opt)
	if a == c {
		t.Fatal("different seed should differ")
	}
	var users []User
	if err := json.Unmarshal([]byte(a), &users); err != nil {
		t.Fatal(err)
	}
	if len(users) != 10 {
		t.Fatalf("want 10 users, got %d", len(users))
	}
	for _, u := range users {
		if len(u.IDCard) != 18 || !strings.Contains("0123456789X", string(u.IDCard[17])) {
			t.Fatalf("bad id card: %s", u.IDCard)
		}
		if len(u.BankCard) != 19 || !luhnOK(u.BankCard) {
			t.Fatalf("bad bank card: %s", u.BankCard)
		}
		if !strings.Contains(u.Email, "@") || u.Phone == "" || u.IP == "" {
			t.Fatalf("bad user: %+v", u)
		}
	}
}

func luhnOK(s string) bool {
	sum := 0
	alt := false
	for i := len(s) - 1; i >= 0; i-- {
		d := int(s[i] - '0')
		if alt {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		alt = !alt
	}
	return sum%10 == 0
}

func TestFormatsAndErrors(t *testing.T) {
	opt := Options{Count: 3, Locale: "en", Seed: 1, Format: "csv"}
	csvOut, err := Generate(opt)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(csvOut, "\n"); len(lines) != 4 || !strings.HasPrefix(lines[0], "id,name") {
		t.Fatalf("csv: %s", csvOut)
	}
	if !strings.Contains(csvOut, "@example.com") || !strings.Contains(csvOut, "Ave") && !strings.Contains(csvOut, "St") {
		t.Fatalf("en csv: %s", csvOut)
	}
	opt.Format = "sql"
	sqlOut, _ := Generate(opt)
	if strings.Count(sqlOut, "INSERT INTO users") != 3 {
		t.Fatalf("sql: %s", sqlOut)
	}
	opt.Format = "lines"
	linesOut, _ := Generate(opt)
	if len(strings.Split(linesOut, "\n")) != 3 {
		t.Fatalf("lines: %s", linesOut)
	}
	opt.Format = "xml"
	if _, err := Generate(opt); err == nil {
		t.Fatal("bad format should error")
	}
	opt.Format = "json"
	opt.Count = 5000
	if _, err := Generate(opt); err == nil {
		t.Fatal("too many should error")
	}
}
