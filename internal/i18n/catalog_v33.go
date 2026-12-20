package i18n

// catalog_v33 收录 GitHub 加速链接自动转换、镜像汇总 / 复制全部与搜索分页文案。
var extraV33Zh = map[string]string{
	"gh.link_hint":        "输入 GitHub 链接（仓库 / Releases / raw / gist / codeload / SSH）或 owner/repo，输入或自定义前缀变化后 160 ms 自动生成镜像链接与 git 配置片段（自动不写历史）；仅显式生成（按钮 / Ctrl+Cmd+Enter）写历史，示例自动生成不写历史。空输入自动清空结果，非法链接显示错误并清空旧结果。",
	"gh.mirrors_summary":  "已识别：%s · 共 %d 个镜像地址（纯离线生成，不上传链接）",
	"gh.copy_all_mirrors": "复制全部镜像",
	"gh.page_summary":     "第 %d 页 · 本页 %d 个仓库",
}

var extraV33En = map[string]string{
	"gh.link_hint":        "Enter a GitHub link (repository / Releases / raw / gist / codeload / SSH) or owner/repo. 160 ms after the input or custom prefix changes, mirror links and a git config snippet are generated automatically (automatic runs and samples are not saved to history); only explicit generation (button / Ctrl+Cmd+Enter) is saved. Empty input clears results; invalid links show an error and clear stale results.",
	"gh.mirrors_summary":  "Recognized: %s · %d mirror URLs (generated offline; links are not uploaded)",
	"gh.copy_all_mirrors": "Copy all mirror URLs",
	"gh.page_summary":     "Page %d · %d repositories on this page",
}

func init() {
	for k, v := range extraV33Zh {
		zhHans[k] = v
	}
	for k, v := range extraV33En {
		english[k] = v
	}
}
