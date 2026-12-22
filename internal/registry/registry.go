// Package registry 保存工具的元信息：侧栏导航与首页动作都从这里读取。
// 新增工具时在此登记一行即可出现在导航里。名称、分组与简介都存 i18n key，
// 由界面按当前语言渲染。
package registry

// Entry 是一个工具的元信息。
type Entry struct {
	ID         string
	NameKey    string
	Group      string // 分组 key（group.*）
	SummaryKey string
	// DesktopOnly 为 true 表示该工具依赖桌面端能力（文件系统、系统命令等），
	// Web 端需要降级提示。
	DesktopOnly bool
}

// groupOrder 是分组 key 的侧栏展示顺序。
var groupOrder = []string{"group.format", "group.text", "group.flow", "group.net", "group.dev", "group.time", "group.generate", "group.daily", "group.media"}

var entries = []Entry{
	{ID: "json", NameKey: "tool.json.name", Group: "group.format", SummaryKey: "tool.json.summary"},
	{ID: "escape", NameKey: "tool.escape.name", Group: "group.format", SummaryKey: "tool.escape.summary"},
	{ID: "convert", NameKey: "tool.convert.name", Group: "group.format", SummaryKey: "tool.convert.summary"},
	{ID: "base", NameKey: "tool.base.name", Group: "group.format", SummaryKey: "tool.base.summary"},
	{ID: "text", NameKey: "tool.text.name", Group: "group.text", SummaryKey: "tool.text.summary"},
	{ID: "diff", NameKey: "tool.diff.name", Group: "group.text", SummaryKey: "tool.diff.summary"},
	{ID: "regex", NameKey: "tool.regex.name", Group: "group.text", SummaryKey: "tool.regex.summary"},
	{ID: "naming", NameKey: "tool.naming.name", Group: "group.text", SummaryKey: "tool.naming.summary"},
	{ID: "recipe", NameKey: "tool.recipe.name", Group: "group.flow", SummaryKey: "tool.recipe.summary"},
	{ID: "net", NameKey: "tool.net.name", Group: "group.net", SummaryKey: "tool.net.summary"},
	{ID: "qr", NameKey: "tool.qr.name", Group: "group.net", SummaryKey: "tool.qr.summary"},
	{ID: "jwt", NameKey: "tool.jwt.name", Group: "group.net", SummaryKey: "tool.jwt.summary"},
	{ID: "github", NameKey: "tool.github.name", Group: "group.net", SummaryKey: "tool.github.summary"},
	{ID: "time", NameKey: "tool.time.name", Group: "group.time", SummaryKey: "tool.time.summary"},
	{ID: "hash", NameKey: "tool.hash.name", Group: "group.generate", SummaryKey: "tool.hash.summary"},
	{ID: "crypto", NameKey: "tool.crypto.name", Group: "group.generate", SummaryKey: "tool.crypto.summary"},
	{ID: "id", NameKey: "tool.id.name", Group: "group.generate", SummaryKey: "tool.id.summary"},
	{ID: "barcode", NameKey: "tool.barcode.name", Group: "group.generate", SummaryKey: "tool.barcode.summary"},
	{ID: "mock", NameKey: "tool.mock.name", Group: "group.generate", SummaryKey: "tool.mock.summary"},
	{ID: "vault", NameKey: "tool.vault.name", Group: "group.generate", SummaryKey: "tool.vault.summary", DesktopOnly: true},
	{ID: "compose", NameKey: "tool.compose.name", Group: "group.dev", SummaryKey: "tool.compose.summary"},
	{ID: "cert", NameKey: "tool.cert.name", Group: "group.dev", SummaryKey: "tool.cert.summary"},
	{ID: "unit", NameKey: "tool.unit.name", Group: "group.daily", SummaryKey: "tool.unit.summary"},
	{ID: "color", NameKey: "tool.color.name", Group: "group.daily", SummaryKey: "tool.color.summary"},
	{ID: "image", NameKey: "tool.image.name", Group: "group.media", SummaryKey: "tool.image.summary"},
	{ID: "shot", NameKey: "tool.shot.name", Group: "group.media", SummaryKey: "tool.shot.summary", DesktopOnly: true},
}

// All 返回全部工具元信息（副本）。
func All() []Entry {
	out := make([]Entry, len(entries))
	copy(out, entries)
	return out
}

// Get 按 ID 查找工具。
func Get(id string) (Entry, bool) {
	for _, e := range entries {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// GroupOf 返回工具所属的分组 key；首页 / 设置页等未注册 ID 返回空串。
func GroupOf(id string) string {
	if e, ok := Get(id); ok {
		return e.Group
	}
	return ""
}

// HasGroup 报告 key 是否为当前仍在使用的分组。
func HasGroup(group string) bool {
	for _, g := range Groups() {
		if g == group {
			return true
		}
	}
	return false
}

// Groups 返回有序分组 key。
func Groups() []string {
	out := make([]string, 0, len(groupOrder))
	for _, g := range groupOrder {
		for _, e := range entries {
			if e.Group == g {
				out = append(out, g)
				break
			}
		}
	}
	return out
}

// ByGroup 返回某分组下的工具。
func ByGroup(group string) []Entry {
	var out []Entry
	for _, e := range entries {
		if e.Group == group {
			out = append(out, e)
		}
	}
	return out
}

// Count 返回工具总数（不含总览页）。
func Count() int { return len(entries) }
