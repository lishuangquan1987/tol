package i18n

// catalog_v04 收录 v0.3.4 易用性优化文案：收藏 / 最近使用、首页快捷入口、
// 当前工具主操作快捷键与清空按钮。
var extraV04Zh = map[string]string{
	"common.group_favorites": "收藏",
	"common.group_recent":    "最近使用",
	"common.fav_add_tip":     "收藏此工具",
	"common.fav_remove_tip":  "取消收藏",
	"common.fav_added":       "已加入收藏：%s",
	"common.fav_removed":     "已取消收藏：%s",
	"common.fav_limit":       "收藏已达上限（%d 个），请先取消一个再收藏",
	"common.cmd_fav_add":     "收藏当前工具",
	"common.cmd_fav_remove":  "取消收藏当前工具",
	"common.cmd_primary":     "执行当前工具的主操作",

	"home.quick_title":   "快捷入口",
	"home.quick_hint":    "收藏与最近使用的工具；在顶栏点击 ★ 可收藏当前工具。",
	"home.quick_suggest": "常用工具",
}

var extraV04En = map[string]string{
	"common.group_favorites": "Favorites",
	"common.group_recent":    "Recent",
	"common.fav_add_tip":     "Add to favorites",
	"common.fav_remove_tip":  "Remove from favorites",
	"common.fav_added":       "Added to favorites: %s",
	"common.fav_removed":     "Removed from favorites: %s",
	"common.fav_limit":       "Favorites are full (%d); remove one before adding more",
	"common.cmd_fav_add":     "Add current tool to favorites",
	"common.cmd_fav_remove":  "Remove current tool from favorites",
	"common.cmd_primary":     "Run current tool's primary action",

	"home.quick_title":   "Quick access",
	"home.quick_hint":    "Favorites and recently used tools; click ★ in the top bar to favorite the current tool.",
	"home.quick_suggest": "Popular tools",
}

func init() {
	for k, v := range extraV04Zh {
		zhHans[k] = v
	}
	for k, v := range extraV04En {
		english[k] = v
	}
}
