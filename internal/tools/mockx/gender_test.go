package mockx

import (
	"encoding/csv"
	"encoding/json"
	"math/rand"
	"regexp"
	"strings"
	"testing"
)

func fixBGenderFromIDCard(id string) string {
	if len(id) != 18 {
		return ""
	}
	if (id[16]-'0')%2 == 1 {
		return "male"
	}
	return "female"
}

func fixBCheckGenderParity(t *testing.T, gender, idCard string) {
	t.Helper()
	if len(idCard) != 18 {
		t.Fatalf("bad id_card length: %q (gender %q)", idCard, gender)
	}
	if want := fixBGenderFromIDCard(idCard); gender != want {
		t.Fatalf("gender %q does not match id_card 17th digit parity (want %q): %q", gender, want, idCard)
	}
}

func fixBIDCardChecksumOK(id string) bool {
	if len(id) != 18 {
		return false
	}
	weights := []int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	sum := 0
	for i := 0; i < 17; i++ {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
		sum += int(id[i]-'0') * weights[i]
	}
	return id[17] == "10X98765432"[sum%11]
}

func TestFixBGenderMatchesIDCardParityAllLocalesAndFormats(t *testing.T) {
	locales := []string{"zh", "en", "", "other"}
	seeds := []int64{1, 42, 7, -3}
	sqlRe := regexp.MustCompile(`VALUES \(\d+, '(?:[^']|'')*', '(male|female)', '(?:[^']|'')*', '(?:[^']|'')*', '([0-9]{17}[0-9X])'`)
	genderCounts := map[string]int{}

	for _, locale := range locales {
		for _, seed := range seeds {
			// 直接对内部 genUser 做全量校验（所有 locale 都覆盖到）。
			r := rand.New(rand.NewSource(seed))
			for i := 0; i < 40; i++ {
				u := genUser(r, i+1, locale)
				fixBCheckGenderParity(t, u.Gender, u.IDCard)
				if !fixBIDCardChecksumOK(u.IDCard) {
					t.Fatalf("invalid id card checksum: %s", u.IDCard)
				}
			}

			// JSON 输出。
			opt := Options{Count: 60, Locale: locale, Seed: seed, Format: "json"}
			out, err := Generate(opt)
			if err != nil {
				t.Fatalf("json locale=%q seed=%d: %v", locale, seed, err)
			}
			var users []User
			if err := json.Unmarshal([]byte(out), &users); err != nil {
				t.Fatalf("json unmarshal: %v", err)
			}
			if len(users) != opt.Count {
				t.Fatalf("json users = %d, want %d", len(users), opt.Count)
			}
			for _, u := range users {
				fixBCheckGenderParity(t, u.Gender, u.IDCard)
				genderCounts[u.Gender]++
			}

			// CSV 输出。
			opt.Format = "csv"
			csvOut, err := Generate(opt)
			if err != nil {
				t.Fatalf("csv locale=%q seed=%d: %v", locale, seed, err)
			}
			rows, err := csv.NewReader(strings.NewReader(csvOut)).ReadAll()
			if err != nil {
				t.Fatalf("csv parse: %v", err)
			}
			if len(rows) != opt.Count+1 {
				t.Fatalf("csv rows = %d, want %d", len(rows), opt.Count+1)
			}
			for _, row := range rows[1:] {
				fixBCheckGenderParity(t, row[2], row[5])
			}

			// SQL 输出。
			opt.Format = "sql"
			sqlOut, err := Generate(opt)
			if err != nil {
				t.Fatalf("sql locale=%q seed=%d: %v", locale, seed, err)
			}
			matches := sqlRe.FindAllStringSubmatch(sqlOut, -1)
			if len(matches) != opt.Count {
				t.Fatalf("sql rows matched = %d, want %d\n%s", len(matches), opt.Count, sqlOut)
			}
			for _, m := range matches {
				fixBCheckGenderParity(t, m[1], m[2])
			}

			// lines 输出不包含 gender / id_card 列；仍应正常生成 Count 行。
			opt.Format = "lines"
			linesOut, err := Generate(opt)
			if err != nil {
				t.Fatalf("lines locale=%q seed=%d: %v", locale, seed, err)
			}
			if got := len(strings.Split(linesOut, "\n")); got != opt.Count {
				t.Fatalf("lines rows = %d, want %d", got, opt.Count)
			}
		}
	}
	if genderCounts["male"] == 0 || genderCounts["female"] == 0 {
		t.Fatalf("expected both genders across generated rows, got %v", genderCounts)
	}
}
