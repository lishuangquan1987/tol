package ui

import (
	"strings"
	"time"

	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/registry"
)

// 收藏与最近使用的持久化 key 与上限（桌面端写入偏好文件、Web 端写入 localStorage）。
const (
	favStoreKey       = "fav_tools.v1"
	recentStoreKey    = "recent_tools.v1"
	navGroupsStoreKey = "nav_groups.v1"
	maxFavTools       = 12
	maxRecentTools    = 6
)

// quickSuggested 是首次使用（还没有收藏 / 最近记录）时首页展示的推荐工具。
var quickSuggested = []string{"json", "time", "hash", "escape", "regex", "qr"}

// parseToolList 把逗号分隔的工具 ID 还原为去重、仍在注册表中的列表，最多 limit 项。
// 上限 <= 0 表示不限制。无效或已下线的 ID 直接忽略，避免旧偏好污染导航。
func parseToolList(raw string, limit int) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, 4)
	for _, part := range strings.Split(raw, ",") {
		id := strings.TrimSpace(part)
		if id == "" || seen[id] {
			continue
		}
		if _, ok := registry.Get(id); !ok {
			continue
		}
		seen[id] = true
		out = append(out, id)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// joinToolList 把工具 ID 列表存为逗号分隔字符串。
func joinToolList(ids []string) string { return strings.Join(ids, ",") }

// loadToolList 读取持久化的工具 ID 列表。
func loadToolList(key string, limit int) []string {
	raw, ok := platform.StoreGet(key)
	if !ok {
		return nil
	}
	return parseToolList(raw, limit)
}

// saveToolList 持久化工具 ID 列表（失败时保留内存状态，不影响本次会话）。
func saveToolList(key string, ids []string) {
	_ = platform.StoreSet(key, joinToolList(ids))
}

// toggleToolID 在列表里加入或移除 id，返回新列表与本次是否为新增。
// 新增项放到最前（最近收藏的工具排最前），取消收藏保留其余项原顺序。
func toggleToolID(ids []string, id string) ([]string, bool) {
	out := make([]string, 0, len(ids)+1)
	for _, x := range ids {
		if x == id {
			continue
		}
		out = append(out, x)
	}
	if len(out) != len(ids) {
		return out, false
	}
	return append([]string{id}, out...), true
}

// pushRecentID 把 id 移到最近列表最前，去重并截断到 limit 项。
func pushRecentID(ids []string, id string, limit int) []string {
	if limit <= 0 {
		limit = maxRecentTools
	}
	out := make([]string, 0, limit)
	out = append(out, id)
	for _, x := range ids {
		if x == id {
			continue
		}
		if len(out) >= limit {
			break
		}
		out = append(out, x)
	}
	return out
}

// orderToolIDs 生成命令面板与导航用的优先顺序：收藏（按收藏顺序）→ 最近使用
// （按最近顺序）→ 其余工具（保持 all 的原顺序）。结果不含重复项。
func orderToolIDs(all, favs, recent []string) []string {
	valid := make(map[string]bool, len(all))
	for _, id := range all {
		valid[id] = true
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(all))
	add := func(id string) {
		if valid[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range favs {
		add(id)
	}
	for _, id := range recent {
		add(id)
	}
	for _, id := range all {
		add(id)
	}
	return out
}

// recentWithoutFavorites 返回最近使用里尚未收藏的工具（侧栏与首页避免同一工具重复出现）。
func recentWithoutFavorites(recent, favs []string) []string {
	fav := make(map[string]bool, len(favs))
	for _, id := range favs {
		fav[id] = true
	}
	out := make([]string, 0, len(recent))
	for _, id := range recent {
		if !fav[id] {
			out = append(out, id)
		}
	}
	return out
}

// quickAccessRows 计算首页快捷入口展示的收藏行与最近使用行（最近使用自动排除已收藏项，
// 避免同一工具在两组里重复出现）；两者都为空时返回首次使用的常用推荐。
func quickAccessRows(favs, recent []string) (favRows, recentRows []string, suggested bool) {
	favRows = append([]string(nil), favs...)
	recentRows = recentWithoutFavorites(recent, favRows)
	if len(favRows) == 0 && len(recentRows) == 0 {
		return nil, append([]string(nil), quickSuggested...), true
	}
	return favRows, recentRows, false
}

// isFavorite 报告工具是否已收藏。
func (a *App) isFavorite(id string) bool {
	for _, x := range a.favTools {
		if x == id {
			return true
		}
	}
	return false
}

// toggleFavorite 收藏 / 取消收藏指定工具并持久化，同时用顶部轻提示确认结果。
// 收藏达到上限时阻止新增并提示，避免静默挤掉最早的收藏。
func (a *App) toggleFavorite(id string) {
	e, ok := registry.Get(id)
	if !ok {
		return
	}
	if !a.isFavorite(id) && len(a.favTools) >= maxFavTools {
		ant.Message(a.t("common.fav_limit", maxFavTools),
			ant.MessageType(ant.StatusWarning), ant.MessageDuration(1500*time.Millisecond))
		return
	}
	next, added := toggleToolID(a.favTools, id)
	a.favTools = next
	saveToolList(favStoreKey, next)
	a.favRev.Set(a.favRev.Peek() + 1)
	msg := a.t("common.fav_added", a.t(e.NameKey))
	if !added {
		msg = a.t("common.fav_removed", a.t(e.NameKey))
	}
	ant.Message(msg, ant.MessageType(ant.StatusSuccess), ant.MessageDuration(1500*time.Millisecond))
}

// recordRecent 记录最近打开的工具（排除首页、设置页与未注册 ID）。
func (a *App) recordRecent(id string) {
	if id == pageHome || id == pageSettings {
		return
	}
	if _, ok := registry.Get(id); !ok {
		return
	}
	next := pushRecentID(a.recentTools, id, maxRecentTools)
	if len(next) == len(a.recentTools) {
		same := true
		for i := range next {
			if next[i] != a.recentTools[i] {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	a.recentTools = next
	saveToolList(recentStoreKey, next)
	a.recentRev.Set(a.recentRev.Peek() + 1)
}

// loadNavGroups 读取用户显式展开 / 折叠的侧栏分组（"group.key=1/0" 逗号分隔），
// 只保留仍在注册表中的分组；未记录的分组按“只展开当前工具所在分组”的默认规则显示。
func loadNavGroups() map[string]bool {
	out := map[string]bool{}
	raw, ok := platform.StoreGet(navGroupsStoreKey)
	if !ok || strings.TrimSpace(raw) == "" {
		return out
	}
	for _, part := range strings.Split(raw, ",") {
		k, v, found := strings.Cut(strings.TrimSpace(part), "=")
		if !found || !registry.HasGroup(k) {
			continue
		}
		out[k] = v == "1"
	}
	return out
}

// saveNavGroups 按注册表分组顺序持久化显式状态，保证写入内容确定。
func saveNavGroups(open map[string]bool) {
	parts := make([]string, 0, len(open))
	for _, g := range registry.Groups() {
		if v, ok := open[g]; ok {
			parts = append(parts, g+"="+map[bool]string{true: "1", false: "0"}[v])
		}
	}
	_ = platform.StoreSet(navGroupsStoreKey, strings.Join(parts, ","))
}

// navGroupOpen 报告侧栏分组是否展开：用户点过的分组以其显式状态为准，
// 其余只在当前工具属于该分组时展开（首页 / 设置页下全部分组收起）。
func (a *App) navGroupOpen(group, selected string) bool {
	if open, ok := a.navGroups[group]; ok {
		return open
	}
	return group == registry.GroupOf(selected)
}

// toggleNavGroup 反转分组展开状态并持久化。以当前视觉状态为基准取反，
// 让“随当前工具自动展开”的分组点一下就是收起，而不是再点一次才收起。
func (a *App) toggleNavGroup(group string) {
	if !registry.HasGroup(group) {
		return
	}
	a.navGroups[group] = !a.navGroupOpen(group, a.selected.Peek())
	saveNavGroups(a.navGroups)
	a.navGroupsRev.Set(a.navGroupsRev.Peek() + 1)
}

// hasPrimaryAction 报告工具是否支持 Ctrl/Cmd+Enter 的主操作。
func hasPrimaryAction(id string) bool {
	switch id {
	case "json", "escape", "convert", "naming", "recipe", "net", "github", "docker", "netscan", "qr", "jwt",
		"time", "hash", "crypto", "id", "barcode", "cert", "regex", "diff", "mock",
		"compose", "unit", "color", "base", "image", "text",
		"urlparams", "cidr", "snowflake", "cron", "datecalc", "password", "md5crack":
		return true
	}
	return false
}

// runPrimary 执行当前工具页的主操作（Ctrl/Cmd+Enter，与页面主按钮一致）；
// 输入为空的文本工具先跳过，避免空按弹错误。
func (a *App) runPrimary() {
	switch a.selected.Peek() {
	case "json":
		if strings.TrimSpace(a.jsonIn.Peek()) != "" {
			a.runJSON("format")
		}
	case "escape":
		if strings.TrimSpace(a.escIn.Peek()) == "" {
			return
		}
		op := a.lastEscOp
		if op == "" {
			op = "unescape"
		}
		a.runEscape(op)
	case "convert":
		if strings.TrimSpace(a.convIn.Peek()) == "" {
			return
		}
		op := a.lastConvOp
		if op == "" {
			op = "to_yaml"
		}
		a.runConvert(op)
	case "naming":
		if strings.TrimSpace(a.nameIn.Peek()) != "" {
			a.runNaming()
		}
	case "recipe":
		if strings.TrimSpace(a.recipeIn.Peek()) != "" {
			a.runRecipe(true)
		}
	case "net":
		if strings.TrimSpace(a.urlIn.Peek()) != "" {
			a.runURL()
		} else if strings.TrimSpace(a.cidrIn.Peek()) != "" {
			a.runCIDR()
		}
	case "github":
		if strings.TrimSpace(a.ghIn.Peek()) != "" {
			a.runGh()
		}
	case "docker":
		if strings.TrimSpace(a.docker.query.Peek()) != "" {
			a.runDockerSearch()
		}
	case "netscan":
		if strings.TrimSpace(a.netscan.targets.Peek()) != "" {
			a.startNetscanSweep()
		}
	case "qr":
		if strings.TrimSpace(a.qrIn.Peek()) != "" {
			a.runQR()
		}
	case "jwt":
		if strings.TrimSpace(a.jwtIn.Peek()) != "" {
			if a.jwtMode.Peek() == "verify" {
				a.runJWT("verify")
			} else {
				a.runJWT("decode")
			}
		}
	case "time":
		if strings.TrimSpace(a.timeIn.Peek()) != "" {
			a.runTimeAll()
		}
	case "urlparams":
		if strings.TrimSpace(a.escQueryIn.Peek()) != "" {
			a.parseQuery()
		}
	case "cidr":
		if strings.TrimSpace(a.cidrIn.Peek()) != "" {
			a.runCIDR()
		}
	case "snowflake":
		if strings.TrimSpace(a.snowIn.Peek()) != "" {
			a.runSnow()
		}
	case "cron":
		if strings.TrimSpace(a.cronIn.Peek()) != "" {
			a.runCron()
		}
	case "datecalc":
		a.runDate()
	case "password":
		a.runPassword()
	case "md5crack":
		if strings.TrimSpace(a.crackIn.Peek()) != "" {
			a.runCrack()
		}
	case "hash":
		if strings.TrimSpace(a.hashIn.Peek()) != "" {
			a.runHash()
		}
	case "id":
		a.runID()
	case "barcode":
		if strings.TrimSpace(a.barcodeIn.Peek()) != "" {
			a.runBarcode()
		}
	case "cert":
		if strings.TrimSpace(a.certIn.Peek()) != "" {
			a.runCert(true)
		}
	case "regex":
		if strings.TrimSpace(a.rePattern.Peek()) != "" {
			a.runRegex("find")
		}
	case "diff":
		a.runDiff()
	case "mock":
		a.runMock()
	case "compose":
		if strings.TrimSpace(a.compIn.Peek()) == "" {
			return
		}
		a.runCompose(a.resolveComposeOp(a.compIn.Peek()))
	case "unit":
		a.runUnit()
	case "text":
		if strings.TrimSpace(a.textIn.Peek()) != "" {
			a.applyText(a.textCurrentOp())
		}
	case "color":
		a.runColor(true)
	case "base":
		if strings.TrimSpace(a.baseIn.Peek()) != "" {
			a.runBase()
		}
	case "image":
		if len(a.imgBytes) > 0 {
			a.runImage("process")
		}
	case "crypto":
		if strings.TrimSpace(a.cryptoAesIn.Peek()) != "" {
			mode := "encrypt"
			if a.cryptoAesMode.Peek() == "decrypt" {
				mode = "decrypt"
			}
			a.runAES(mode)
		}
	}
}
