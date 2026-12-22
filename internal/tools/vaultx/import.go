package vaultx

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// ImportResult 是一次导入解析的结果：Entries 可直接与现有条目合并；Skipped 统计
// 无法识别 / 非登录项 / 字段超限的行；OTP 统计带两步验证密钥的条目（账号密码照常导入，
// 密钥本身不导入，由界面提示）。
type ImportResult struct {
	Entries []Entry
	Skipped int
	OTP     int
}

// importFormatErr / importEmptyErr 是导入文件无法识别 / 没有可导入条目的错误 key。
var (
	importFormatErr = i18n.E("err.vault.import_format")
	importEmptyErr  = i18n.E("err.vault.import_empty")
)

// bitwardenItem / bitwardenLogin 是 Bitwarden 明文 JSON 导出的子集（字段名按官方导出）。
type bitwardenItem struct {
	Type  json.RawMessage `json:"type"`
	Name  string          `json:"name"`
	Notes string          `json:"notes"`
	Login *bitwardenLogin `json:"login"`
}

type bitwardenLogin struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Totp     string `json:"totp"`
	Uris     []struct {
		URI string `json:"uri"`
	} `json:"uris"`
}

// ParseImport 识别并解析一份导入文件：Bitwarden 明文 JSON（含 items 数组）或任意主流
// 密码软件的 CSV（按表头别名对列）。不触碰文件系统。
func ParseImport(data []byte) (ImportResult, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	text := strings.TrimSpace(string(data))
	if text == "" {
		return ImportResult{}, importFormatErr
	}
	if strings.HasPrefix(text, "{") {
		return parseBitwardenJSON([]byte(text))
	}
	return parsePasswordCSV([]byte(text))
}

// parseBitwardenJSON 解析 Bitwarden 明文 JSON：只取登录类型（type 为 1 / "login"）。
func parseBitwardenJSON(data []byte) (ImportResult, error) {
	var doc struct {
		Items []bitwardenItem `json:"items"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || doc.Items == nil {
		return ImportResult{}, importFormatErr
	}
	res := ImportResult{Entries: []Entry{}}
	for _, it := range doc.Items {
		if !bitwardenIsLogin(it.Type) || it.Login == nil {
			res.Skipped++
			continue
		}
		e := Entry{
			Title:    strings.TrimSpace(it.Name),
			Username: strings.TrimSpace(it.Login.Username),
			Password: it.Login.Password,
			URL:      "",
			Note:     it.Notes,
		}
		if len(it.Login.Uris) > 0 {
			e.URL = strings.TrimSpace(it.Login.Uris[0].URI)
		}
		if it.Login.Totp != "" {
			res.OTP++
		}
		if !finishImportedEntry(&e) {
			res.Skipped++
			continue
		}
		res.Entries = append(res.Entries, e)
	}
	if len(res.Entries) == 0 {
		return res, importEmptyErr
	}
	return res, nil
}

func bitwardenIsLogin(raw json.RawMessage) bool {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	return s == "1" || strings.EqualFold(s, "login")
}

// importColumn 是 CSV 表头别名到字段的映射（归一化后匹配）。
var importColumns = map[string]string{
	"name":          "title",
	"title":         "title",
	"url":           "url",
	"uri":           "url",
	"loginuri":      "url",
	"loginuris":     "url",
	"website":       "url",
	"origin":        "url",
	"websiteurl":    "url",
	"username":      "username",
	"loginusername": "username",
	"user":          "username",
	"login":         "username",
	"password":      "password",
	"loginpassword": "password",
	"pass":          "password",
	"note":          "note",
	"notes":         "note",
	"extra":         "note",
	"comment":       "note",
	"comments":      "note",
	"memo":          "note",
	"totp":          "totp",
	"otpauth":       "totp",
	"logintotp":     "totp",
	"otp":           "totp",
	"type":          "type",
}

// parsePasswordCSV 解析 CSV：首行为表头，按别名定位 标题 / 网址 / 账号 / 密码 / 备注 /
// 两步验证 / 类型列；必须识别出密码列。行数据不足的列按空处理。
func parsePasswordCSV(data []byte) (ImportResult, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	r.FieldsPerRecord = -1
	raw, err := r.ReadAll()
	if err != nil {
		return ImportResult{}, importFormatErr
	}
	if len(raw) == 0 || len(raw[0]) < 2 {
		return ImportResult{}, importFormatErr
	}
	col := map[string]int{}
	for i, h := range raw[0] {
		if k, ok := importColumns[normHeader(h)]; ok {
			if _, exists := col[k]; !exists {
				col[k] = i
			}
		}
	}
	if _, ok := col["password"]; !ok {
		return ImportResult{}, importFormatErr
	}
	res := ImportResult{Entries: []Entry{}}
	for _, row := range raw[1:] {
		get := func(k string) string {
			i, ok := col[k]
			if !ok || i >= len(row) {
				return ""
			}
			return row[i]
		}
		if t := get("type"); t != "" && !isLoginType(t) {
			res.Skipped++
			continue
		}
		e := Entry{
			Title:    strings.TrimSpace(get("title")),
			Username: strings.TrimSpace(get("username")),
			Password: get("password"),
			URL:      strings.TrimSpace(get("url")),
			Note:     get("note"),
		}
		if get("totp") != "" {
			res.OTP++
		}
		if !finishImportedEntry(&e) {
			res.Skipped++
			continue
		}
		res.Entries = append(res.Entries, e)
	}
	if len(res.Entries) == 0 {
		return res, importEmptyErr
	}
	return res, nil
}

func isLoginType(t string) bool {
	t = strings.TrimSpace(t)
	return t == "1" || strings.EqualFold(t, "login")
}

func normHeader(h string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '_', '-', '\t':
			return -1
		}
		return r
	}, strings.ToLower(strings.TrimSpace(h)))
}

// finishImportedEntry 补全标题并套用字段上限；返回 false 表示该行不可导入。
func finishImportedEntry(e *Entry) bool {
	if e.Password == "" && e.Username == "" && e.URL == "" {
		return false
	}
	if e.Title == "" {
		if host := hostOf(e.URL); host != "" {
			e.Title = host
		} else if e.Username != "" {
			e.Title = e.Username
		} else {
			e.Title = e.URL
		}
	}
	if len(e.Title) > MaxFieldLen || len(e.Username) > MaxFieldLen ||
		len(e.Password) > MaxFieldLen || len(e.URL) > MaxFieldLen {
		return false
	}
	if len(e.Note) > MaxNoteLen {
		e.Note = truncateBytes(e.Note, MaxNoteLen)
	}
	return true
}

// hostOf 取网址的主机名（不含协议），不是 URL 时返回空串。
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Hostname()
}

// truncateBytes 按字节上限截断并保持 UTF-8 边界。
func truncateBytes(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// Merge 把导入条目并入现有条目：账号 + 密码 + 网址（去末尾 /、去空白）相同视为重复跳过，
// 标题不参与比较；新条目分配 ID 与修改时间；总数不超过 MaxEntries，装不下的计入 overflow。
func Merge(existing, incoming []Entry) (merged []Entry, added, duplicate, overflow int) {
	merged = append([]Entry{}, existing...)
	seen := map[string]bool{}
	for _, e := range existing {
		seen[dedupeKey(e)] = true
	}
	now := time.Now().Format(time.RFC3339)
	for _, e := range incoming {
		k := dedupeKey(e)
		if seen[k] {
			duplicate++
			continue
		}
		if len(merged) >= MaxEntries {
			overflow++
			continue
		}
		e.ID = NewID()
		e.UpdatedAt = now
		merged = append(merged, e)
		added++
		seen[k] = true
	}
	return merged, added, duplicate, overflow
}

func dedupeKey(e Entry) string {
	return e.Username + "\x00" + e.Password + "\x00" + strings.TrimRight(strings.TrimSpace(e.URL), "/")
}
