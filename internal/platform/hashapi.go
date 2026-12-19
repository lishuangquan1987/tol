//go:build !js

package platform

import (
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// MD5Result 是一个在线反查渠道的结果。
type MD5Result struct {
	Provider  string // 渠道名
	Plaintext string // 候选原文（经本地复核后才可信）
	Found     bool
}

// md5ProviderTimeout 是单个渠道的请求超时。
const md5ProviderTimeout = 5 * time.Second

// nitrxgenURL / md5decryptURL 是渠道端点（测试时可注入 httptest 地址）。
var (
	nitrxgenURL   = "https://www.nitrxgen.net/md5db/"
	md5decryptURL = "https://api.md5decrypt.net/?action=lookup&hash="
)

// LookupMD5 依次查询免费在线 MD5 反查渠道（桌面端专属）：
//  1. nitrxgen.net/md5db —— 无需 key，返回纯文本原文
//  2. md5decrypt.net API —— 需要用户自己的免费 key（空则跳过）
//
// 每个候选原文都先经本地 md5 复核，不匹配的结果直接丢弃并记录渠道名，
// 防止第三方返回错误明文。网络不可用或全部失败时返回 err（由 UI 渲染）。
func LookupMD5(hash string, md5decryptKey string) ([]MD5Result, error) {
	h, err := normalizeForLookup(hash)
	if err != nil {
		return nil, err
	}
	var out []MD5Result
	seen := map[string]bool{}
	add := func(provider, plaintext string, found bool) {
		if !found {
			return
		}
		sum := md5.Sum([]byte(plaintext))
		if hex.EncodeToString(sum[:]) != h {
			return // 第三方返回的明文与目标不符：丢弃
		}
		if seen[plaintext] {
			return
		}
		seen[plaintext] = true
		out = append(out, MD5Result{Provider: provider, Plaintext: plaintext, Found: true})
	}

	client := &http.Client{Timeout: md5ProviderTimeout}

	// 1) nitrxgen（无 key）
	if body, err := httpGet(client, nitrxgenURL+h); err == nil {
		plain := strings.TrimSpace(body)
		add("nitrxgen.net", plain, plain != "")
	}

	// 2) md5decrypt.net（需要免费 key）
	if key := strings.TrimSpace(md5decryptKey); key != "" {
		req, rerr := http.NewRequest(http.MethodGet, md5decryptURL+h, nil)
		if rerr == nil {
			req.Header.Set("Authorization", "Bearer "+key)
			if body, gerr := httpDo(client, req); gerr == nil {
				plain, found := parseMd5decryptJSON(body)
				add("md5decrypt.net", plain, found)
			}
		}
	}

	if len(out) == 0 {
		return nil, i18n.E("err.hashx.crack_online_none")
	}
	return out, nil
}

// parseMd5decryptJSON 极简解析 api.md5decrypt.net 的成功响应
// {"success":true,...,"results":[{"found":true,"plaintext":"..."}]}。
// 只取第一个命中项；解析失败返回未命中。
func parseMd5decryptJSON(body string) (string, bool) {
	if !strings.Contains(body, `"found":true`) && !strings.Contains(body, `"found": true`) {
		return "", false
	}
	// 提取 plaintext 字段值（JSON 字符串，处理常见转义）
	const field = `"plaintext"`
	idx := strings.Index(body, field)
	if idx < 0 {
		return "", false
	}
	rest := body[idx+len(field):]
	rest = strings.TrimLeft(rest, " \t:")
	if !strings.HasPrefix(rest, `"`) {
		return "", false
	}
	rest = rest[1:]
	var b strings.Builder
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if c == '\\' && i+1 < len(rest) {
			i++
			switch rest[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			case 'u':
				if i+4 < len(rest) {
					var r rune
					if _, err := fmt.Sscanf(rest[i+1:i+5], "%04x", &r); err == nil {
						b.WriteRune(r)
						i += 4
					}
				}
			}
			continue
		}
		if c == '"' {
			return b.String(), true
		}
		b.WriteByte(c)
	}
	return "", false
}

func normalizeForLookup(s string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(s))
	if len(t) != 32 {
		return "", i18n.E("err.hashx.crack_len", len(t))
	}
	for _, r := range t {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return "", i18n.E("err.hashx.crack_hex", string(r))
		}
	}
	return t, nil
}

func httpGet(client *http.Client, url string) (string, error) {
	return httpDo(client, nilOrGet(url))
}

func nilOrGet(url string) *http.Request {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil
	}
	return req
}

func httpDo(client *http.Client, req *http.Request) (string, error) {
	if req == nil {
		return "", i18n.E("err.hashx.crack_online_none")
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", i18n.E("err.hashx.crack_online_status", resp.StatusCode)
	}
	var b strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		b.WriteString(sc.Text())
		b.WriteString("\n")
	}
	return b.String(), sc.Err()
}
