package jsonx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Change 是结构对比中的一处差异。
type Change struct {
	Path string // JSON 路径，如 $.user.name、$.items[0]
	Kind string // added / removed / changed
	Old  string // 旧值（紧凑 JSON）
	New  string // 新值（紧凑 JSON）
}

const diffValueLimit = 200

func compactValue(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprint(v)
	}
	s := strings.TrimRight(buf.String(), "\n")
	rs := []rune(s)
	if len(rs) > diffValueLimit {
		s = string(rs[:diffValueLimit]) + "…"
	}
	return s
}

func isSimpleKey(k string) bool {
	if k == "" {
		return false
	}
	for i, r := range k {
		ok := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (i > 0 && r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return true
}

func pathKey(parent, key string) string {
	if isSimpleKey(key) {
		return parent + "." + key
	}
	raw, _ := json.Marshal(key)
	return parent + "[" + string(raw) + "]"
}

func pathIndex(parent string, i int) string {
	return fmt.Sprintf("%s[%d]", parent, i)
}

// StructDiff 按路径递归比较两个 JSON 文档（对象按键、数组按下标），
// 返回新增 / 删除 / 修改的路径列表。输入支持 JSONC。
func StructDiff(a, b string) ([]Change, error) {
	va, err := Decode(a)
	if err != nil {
		return nil, err
	}
	vb, err := Decode(b)
	if err != nil {
		return nil, err
	}
	var out []Change
	diffValue(va, vb, "$", &out)
	return out, nil
}

func diffValue(a, b any, path string, out *[]Change) {
	am, aIsObj := a.(map[string]any)
	bm, bIsObj := b.(map[string]any)
	if aIsObj && bIsObj {
		keys := map[string]bool{}
		for k := range am {
			keys[k] = true
		}
		for k := range bm {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			av, aok := am[k]
			bv, bok := bm[k]
			p := pathKey(path, k)
			switch {
			case !aok:
				*out = append(*out, Change{Path: p, Kind: "added", New: compactValue(bv)})
			case !bok:
				*out = append(*out, Change{Path: p, Kind: "removed", Old: compactValue(av)})
			default:
				diffValue(av, bv, p, out)
			}
		}
		return
	}
	as, aIsArr := a.([]any)
	bs, bIsArr := b.([]any)
	if aIsArr && bIsArr {
		n := len(as)
		if len(bs) > n {
			n = len(bs)
		}
		for i := 0; i < n; i++ {
			p := pathIndex(path, i)
			switch {
			case i >= len(as):
				*out = append(*out, Change{Path: p, Kind: "added", New: compactValue(bs[i])})
			case i >= len(bs):
				*out = append(*out, Change{Path: p, Kind: "removed", Old: compactValue(as[i])})
			default:
				diffValue(as[i], bs[i], p, out)
			}
		}
		return
	}
	ca, cb := compactValue(a), compactValue(b)
	if ca != cb {
		*out = append(*out, Change{Path: path, Kind: "changed", Old: ca, New: cb})
	}
}
