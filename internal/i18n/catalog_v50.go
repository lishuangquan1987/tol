package i18n

// catalog_v50 收录结果区空状态补齐（转换 / 证书 / Compose / JWT）的文案。
var extraV50Zh = map[string]string{
	"convert.empty_hint":  "在左侧粘贴内容并选择一个方向，结果会显示在这里。",
	"cert.empty_hint":     "在左侧粘贴 PEM 证书，解析结果会显示在这里。",
	"compose.empty_hint":  "在左侧粘贴 compose 文件或 docker run 命令，结果会显示在这里。",
	"jwt.empty_hint":      "在左侧粘贴 JWT 令牌，解析结果会显示在这里。",
	"diff.visual_short":   "着色对比",
	"diff.lines_short":    "行级差异",
	"regex.code_short":    "代码",
	"regex.presets_short": "预设",
	"json.compare_short":  "对比 / Schema",
}

var extraV50En = map[string]string{
	"convert.empty_hint":  "Paste content on the left and pick a direction; the result shows here.",
	"cert.empty_hint":     "Paste a PEM certificate on the left; the parsed details show here.",
	"compose.empty_hint":  "Paste a compose file or a docker run command on the left; the result shows here.",
	"jwt.empty_hint":      "Paste a JWT token on the left; the decoded result shows here.",
	"diff.visual_short":   "Highlights",
	"diff.lines_short":    "Line diff",
	"regex.code_short":    "Code",
	"regex.presets_short": "Presets",
	"json.compare_short":  "Compare / Schema",
}

func init() {
	for k, v := range extraV50Zh {
		zhHans[k] = v
	}
	for k, v := range extraV50En {
		english[k] = v
	}
}
