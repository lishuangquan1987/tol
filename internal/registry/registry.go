// Package registry 保存工具的元信息：侧栏导航与首页动作都从这里读取。
// 新增工具时在此登记一行即可出现在导航里。
package registry

// Entry 是一个工具的元信息。
type Entry struct {
	ID      string
	Name    string
	Group   string
	Summary string
	// DesktopOnly 为 true 表示该工具依赖桌面端能力（文件系统、系统命令等），
	// Web 端需要降级提示。
	DesktopOnly bool
}

// 分组顺序即侧栏展示顺序。
var groupOrder = []string{"格式化", "文本", "时间", "哈希与生成"}

var entries = []Entry{
	{ID: "json", Name: "JSON 工作台", Group: "格式化", Summary: "格式化、压缩、校验、jq 查询、生成 Go 结构体 / TS 接口"},
	{ID: "escape", Name: "转义与编解码", Group: "格式化", Summary: "多层去转义、URL、Base64、HTML 实体"},
	{ID: "diff", Name: "文本对比", Group: "文本", Summary: "行级 diff、字符级 diff、unified diff"},
	{ID: "regex", Name: "正则测试", Group: "文本", Summary: "RE2 匹配、捕获组、替换预览"},
	{ID: "time", Name: "时间戳", Group: "时间", Summary: "秒 / 毫秒 / 微秒 / 纳秒互转、日期文本、雪花 ID、ObjectId"},
	{ID: "hash", Name: "哈希与生成", Group: "哈希与生成", Summary: "MD5 / SHA 摘要、密码生成与强度、UUID"},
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

// Groups 返回有序分组名。
func Groups() []string {
	out := make([]string, len(groupOrder))
	copy(out, groupOrder)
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
