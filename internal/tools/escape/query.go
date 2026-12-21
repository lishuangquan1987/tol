package escape

import (
	"encoding/base64"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
)

// QueryPair 是 URL query 中的一个参数。
type QueryPair struct {
	Key   string
	Value string
}

// splitQueryBase 把输入拆成 URL 前缀（含 #fragment）与 query 部分。
// 输入可以是完整 URL，也可以只是 query 字符串（a=1&b=2）。
func splitQueryBase(raw string) (base, query string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	if i := strings.IndexByte(raw, '#'); i >= 0 {
		base = raw[i:]
		raw = raw[:i]
	}
	if i := strings.IndexByte(raw, '?'); i >= 0 {
		base = raw[:i] + base
		query = raw[i+1:]
		return base, query
	}
	if strings.Contains(raw, "://") || strings.HasPrefix(raw, "/") || strings.Count(raw, ".") > 0 && !strings.Contains(raw, "=") {
		return raw + base, ""
	}
	return base, raw
}

// ParseQueryParams 把 URL 或 query 字符串解析为参数列表（保持原顺序）。
// base 是不含 query 的 URL 前缀（可能带 #fragment）。
func ParseQueryParams(raw string) (base string, pairs []QueryPair) {
	base, query := splitQueryBase(raw)
	if query == "" {
		return base, nil
	}
	for _, seg := range strings.Split(query, "&") {
		if seg == "" {
			continue
		}
		k, v, _ := strings.Cut(seg, "=")
		if dk, err := url.QueryUnescape(k); err == nil {
			k = dk
		}
		if dv, err := url.QueryUnescape(v); err == nil {
			v = dv
		}
		pairs = append(pairs, QueryPair{Key: k, Value: v})
	}
	return base, pairs
}

// BuildQuery 按参数列表重新拼回 URL（值用 form 编码，空格为 +）。
// base 可以是 URL 前缀（可能含 #fragment），query 会插在 fragment 之前。
func BuildQuery(base string, pairs []QueryPair) string {
	var parts []string
	for _, p := range pairs {
		if p.Key == "" {
			continue
		}
		key := url.QueryEscape(p.Key)
		key = strings.ReplaceAll(key, "%5B", "[")
		key = strings.ReplaceAll(key, "%5D", "]")
		parts = append(parts, key+"="+url.QueryEscape(p.Value))
	}
	q := strings.Join(parts, "&")
	base = strings.TrimSpace(base)
	if q == "" {
		return base
	}
	if base == "" {
		return q
	}
	// 先拆出 #fragment；query 始终插在 fragment 之前。base 已带 query 时用 &，
	// 避免拼出 https://x/p?a=1?b=2 这样的双 ?；base 以 ? / & 结尾时直接续接。
	frag := ""
	if i := strings.IndexByte(base, '#'); i >= 0 {
		frag = base[i:]
		base = base[:i]
	}
	switch {
	case strings.HasSuffix(base, "?") || strings.HasSuffix(base, "&"):
		return base + q + frag
	case strings.Contains(base, "?"):
		return base + "&" + q + frag
	default:
		return base + "?" + q + frag
	}
}

// ImageDataURI 把图片字节编码为 data URI（按文件名扩展名或内容嗅探 MIME）。
func ImageDataURI(name string, data []byte) string {
	ext := strings.ToLower(filepath.Ext(name))
	mimeType := mime.TypeByExtension(ext)
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	if i := strings.IndexByte(mimeType, ';'); i >= 0 {
		mimeType = strings.TrimSpace(mimeType[:i])
	}
	if mimeType == "" || mimeType == "application/octet-stream" {
		switch ext {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".ico", ".svg":
			if mimeType == "application/octet-stream" || mimeType == "" {
				mimeType = "image/" + strings.TrimPrefix(ext, ".")
				if ext == ".jpg" {
					mimeType = "image/jpeg"
				}
				if ext == ".svg" {
					mimeType = "image/svg+xml"
				}
			}
		}
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
}
