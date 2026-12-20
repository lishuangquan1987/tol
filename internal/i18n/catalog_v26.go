package i18n

// catalog_v26 收录 Compose ↔ docker run 自动识别、暂停、结果标题、回填与复制文案。
var extraV26Zh = map[string]string{
	"compose.desc":                 "把 docker-compose.yml 转成等价的 docker run 命令，或把 docker run 命令还原成 compose 文件。粘贴后自动识别方向（docker run / Compose YAML）并即时转换，可一键用作输入反向转换。",
	"compose.live_hint":            "输入变化后 220 ms 自动识别方向并转换：docker run 命令 → Compose，Compose YAML → docker run（自动不写历史）；输入超过 %d KiB 时暂停自动转换，点方向按钮仍可立即运行。",
	"compose.live_paused_title":    "已暂停自动转换",
	"compose.live_paused_desc":     "当前输入超过 %d KiB，为保持界面流畅未自动转换；点方向按钮仍可立即处理。",
	"compose.result_run_title":     "docker run 命令",
	"compose.result_compose_title": "Compose 文件",
	"compose.apply_input":          "用作输入",
	"compose.copy_result":          "复制结果",
}

var extraV26En = map[string]string{
	"compose.desc":                 "Turn docker-compose.yml into equivalent docker run commands, or convert docker run commands back to a compose file. Paste either format: the direction (docker run / Compose YAML) is detected automatically, and the result can be fed back as input.",
	"compose.live_hint":            "Input changes are auto-detected and converted after 220 ms: docker run command → Compose, Compose YAML → docker run (automatic runs are not saved to history). Automatic runs pause above %d KiB; the direction buttons still run immediately.",
	"compose.live_paused_title":    "Automatic conversion paused",
	"compose.live_paused_desc":     "The input exceeds %d KiB. Automatic conversion is paused to keep the UI responsive; click a direction button to run now.",
	"compose.result_run_title":     "docker run command",
	"compose.result_compose_title": "Compose file",
	"compose.apply_input":          "Use as input",
	"compose.copy_result":          "Copy result",
}

func init() {
	for k, v := range extraV26Zh {
		zhHans[k] = v
	}
	for k, v := range extraV26En {
		english[k] = v
	}
}
