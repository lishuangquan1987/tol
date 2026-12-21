//go:build !js

package platform

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
)

// MD5Result 是一个在线反查渠道的结果。
type MD5Result struct {
	Provider  string // 渠道名
	Plaintext string // 候选原文（经本地复核后才可信）
	Found     bool
}

// md5ProviderTimeout 是单个渠道的请求超时。
const md5ProviderTimeout = 5 * time.Second

// maxHashAPIBody 是单个在线反查渠道响应体的总上限（含所有行）。
// 旧实现只用 bufio.Scanner 限制单行 1 MiB，攻击者 / 异常服务返回大量短行仍可
// 让内存无限增长；这里用 io.LimitReader 对总字节数封顶。
const maxHashAPIBody = 1 << 20

// nitrxgenURL / gromwebURL / md5decryptURL 是渠道端点（测试时可注入 httptest 地址）。
var (
	nitrxgenURL   = "https://www.nitrxgen.net/md5db/"
	gromwebURL    = "https://md5.gromweb.com/?md5="
	md5decryptURL = "https://api.md5decrypt.net/"
)

// md5decryptResp 是 api.md5decrypt.net lookup 的响应结构（只取需要的字段）。
type md5decryptResp struct {
	Results []struct {
		Found     bool   `json:"found"`
		Plaintext string `json:"plaintext"`
	} `json:"results"`
}

// LookupMD5 依次查询免费在线 MD5 反查渠道（桌面端专属）：
//  1. nitrxgen.net/md5db —— 无需 key，纯文本直出
//  2. md5.gromweb.com —— 无需 key，解析反查成功页中的明文锚点
//  3. md5decrypt.net API —— 需要用户自己的免费 key（空则跳过）
//
// 每个候选原文都先经本地 md5 复核，不匹配的结果直接丢弃并记录渠道名，
// 防止第三方返回错误明文。网络不可用或全部失败时返回 err（由 UI 渲染）。
func LookupMD5(hash string, md5decryptKey string) ([]MD5Result, error) {
	// 哈希规范化与校验复用 hashx，避免两处逻辑漂移。
	h, err := hashx.NormalizeHash(hash)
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

	// 1) nitrxgen（无 key，纯文本）
	if body, err := httpGet(client, nitrxgenURL+h); err == nil {
		plain := strings.TrimSpace(body)
		add("nitrxgen.net", plain, plain != "")
	}

	// 2) gromweb（无 key，解析反查成功页的明文锚点）
	if body, err := httpGet(client, gromwebURL+h); err == nil {
		if plain, ok := gromwebPlaintext(body); ok {
			add("md5.gromweb.com", plain, true)
		}
	}

	// 3) md5decrypt.net（需要免费 key，Bearer 鉴权）
	if key := strings.TrimSpace(md5decryptKey); key != "" {
		req, rerr := http.NewRequest(http.MethodGet, md5decryptURL+"?action=lookup&hash="+url.QueryEscape(h), nil)
		if rerr == nil {
			req.Header.Set("Authorization", "Bearer "+key)
			if body, gerr := httpDo(client, req); gerr == nil {
				var resp md5decryptResp
				if jerr := json.Unmarshal([]byte(body), &resp); jerr == nil {
					for _, r := range resp.Results {
						add("md5decrypt.net", r.Plaintext, r.Found)
					}
				}
			}
		}
	}

	if len(out) == 0 {
		return nil, i18n.E("err.hashx.crack_online_none")
	}
	return out, nil
}

// gromwebPlaintext 从 md5.gromweb.com 反查成功页提取明文。
// 命中页含固定锚点 `<a class="String" href="/?string=明文">明文</a>`；
// 未命中页没有 "successfully reversed" 标记。HTML 实体做基础还原。
func gromwebPlaintext(page string) (string, bool) {
	if !strings.Contains(page, "successfully reversed") {
		return "", false
	}
	m := gromwebAnchor.FindStringSubmatch(page)
	if m == nil || m[1] == "" {
		return "", false
	}
	return htmlUnescapeBasic(m[1]), true
}

// gromwebAnchor 匹配反查成功页的明文锚点（第一个 class="String" 链接）。
var gromwebAnchor = regexp.MustCompile(`<a class="String"[^>]*>([^<]+)</a>`)

// htmlUnescapeBasic 还原常见 HTML 实体与十六进制实体（明文里的 & < > " ' 等）。
func htmlUnescapeBasic(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	r := strings.NewReplacer(
		"&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'",
	)
	s = r.Replace(s)
	// 数字实体：&#123; / &#x7B;
	for {
		i := strings.Index(s, "&#")
		if i < 0 {
			break
		}
		semi := strings.IndexByte(s[i:], ';')
		if semi < 0 {
			break
		}
		token := s[i+2 : i+semi]
		var ch rune
		ok := false
		if strings.HasPrefix(token, "x") || strings.HasPrefix(token, "X") {
			if v, e := strconv.ParseUint(token[1:], 16, 32); e == nil {
				ch, ok = rune(v), true
			}
		} else {
			if v, e := strconv.ParseUint(token, 10, 32); e == nil {
				ch, ok = rune(v), true
			}
		}
		if !ok {
			break
		}
		s = s[:i] + string(ch) + s[i+semi+1:]
	}
	return s
}

func httpGet(client *http.Client, target string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return "", err // 构造失败直接上抛，不与"无命中"混淆
	}
	return httpDo(client, req)
}

func httpDo(client *http.Client, req *http.Request) (string, error) {
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", i18n.E("err.hashx.crack_online_status", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxHashAPIBody+1))
	if err != nil {
		return "", err
	}
	if len(body) > maxHashAPIBody {
		return "", i18n.E("err.hashx.crack_online_too_large", maxHashAPIBody>>10)
	}
	return string(body), nil
}
