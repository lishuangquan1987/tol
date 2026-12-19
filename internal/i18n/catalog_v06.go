package i18n

// catalog_v06 收录代码审查修复涉及的补充文案（边界校验、平台错误本地化等）。
var extraV06Zh = map[string]string{
	"err.convert.trailing":               "JSON 后存在多余内容（只允许一个完整 JSON 值）",
	"err.naming.style":                   "不支持的命名风格 %q",
	"err.jwt.verify_alg_required":        "请选择验签算法",
	"err.jwt.alg_mismatch":               "令牌 alg 为 %q，与所选验签算法 %q 不一致",
	"err.jwt.hmac_pem":                   "HMAC 验签 / 签名密钥不能是 PEM 公私钥，请选择对应的非对称算法",
	"jwt.verify_alg":                     "验签算法",
	"jwt.verify_alg_aria":                "选择验签算法",
	"err.recipe.too_large":               "解压输出超过上限（%d MiB）",
	"err.recipe.too_many_steps":          "配方步骤过多（最多 %d 步）",
	"err.recipe.arg_too_long":            "配方步骤参数过长（最多 %d 字节）",
	"err.recipe.share_too_large":         "配方分享串过大（最多 %d KiB）",
	"regex.truncated":                    "匹配数量超过上限，仅显示前 %d 条（可缩小输入或收紧模式）",
	"shot.capture_timeout":               "截图失败：抓屏命令超时，已恢复主窗口，请重试或检查截图后端",
	"err.platform.unsupported":           "当前平台不支持该操作",
	"err.platform.capture_backend":       "没有可用的截屏后端（Wayland 等受限会话可能不支持）",
	"err.platform.capture_permission":    "缺少屏幕录制权限",
	"err.platform.capture_timeout":       "抓屏命令执行超时",
	"err.platform.capture_not_found":     "未找到系统抓屏工具",
	"err.platform.capture_empty":         "抓屏未生成有效图片",
	"err.platform.file_too_large":        "文件过大（上限 %d MiB）",
	"err.platform.not_a_file":            "所选路径不是文件",
	"err.platform.read_failed":           "读取文件失败",
	"err.platform.read_failed_detail":    "读取文件失败：%s",
	"err.platform.clipboard_read_failed": "读取剪贴板失败",
	"err.platform.clipboard_permission":  "浏览器拒绝了剪贴板权限",
	"err.platform.storage_write":         "写入本地存储失败（空间已满或处于隐私模式）",
	"cli.bad_number":                     "参数 -%s 需要整数，当前为 %q",
	"cli.missing_value":                  "参数 -%s 缺少取值",
	"cli.bad_range":                      "参数 -%s 超出范围：%q",
}

var extraV06En = map[string]string{
	"err.convert.trailing":               "Unexpected trailing content after JSON (only one complete JSON value is allowed)",
	"err.naming.style":                   "Unsupported naming style %q",
	"err.jwt.verify_alg_required":        "Select a verification algorithm",
	"err.jwt.alg_mismatch":               "Token alg is %q, which does not match the selected verification algorithm %q",
	"err.jwt.hmac_pem":                   "An HMAC key cannot be a PEM public/private key; select the matching asymmetric algorithm",
	"jwt.verify_alg":                     "Verify alg",
	"jwt.verify_alg_aria":                "Select verification algorithm",
	"err.recipe.too_large":               "Decompressed output exceeds the %d MiB limit",
	"err.recipe.too_many_steps":          "Too many recipe steps (max %d)",
	"err.recipe.arg_too_long":            "Recipe step argument is too long (max %d bytes)",
	"err.recipe.share_too_large":         "Recipe share string is too large (max %d KiB)",
	"regex.truncated":                    "Match limit reached; showing only the first %d matches (narrow the input or pattern)",
	"shot.capture_timeout":               "Screenshot failed: the capture command timed out. The main window has been restored; retry or check your capture backend",
	"err.platform.unsupported":           "This operation is not supported on the current platform",
	"err.platform.capture_backend":       "No screen capture backend is available (Wayland and other restricted sessions may not be supported)",
	"err.platform.capture_permission":    "Screen Recording permission is missing",
	"err.platform.capture_timeout":       "The screen capture command timed out",
	"err.platform.capture_not_found":     "No system screen capture tool was found",
	"err.platform.capture_empty":         "Screen capture produced an empty image",
	"err.platform.file_too_large":        "File is too large (limit %d MiB)",
	"err.platform.not_a_file":            "The selected path is not a file",
	"err.platform.read_failed":           "Failed to read the file",
	"err.platform.read_failed_detail":    "Failed to read the file: %s",
	"err.platform.clipboard_read_failed": "Failed to read the clipboard",
	"err.platform.clipboard_permission":  "The browser denied clipboard permission",
	"err.platform.storage_write":         "Failed to write local storage (quota full or private mode)",
	"cli.bad_number":                     "Option -%s expects an integer, got %q",
	"cli.missing_value":                  "Option -%s is missing a value",
	"cli.bad_range":                      "Option -%s is out of range: %q",
}

func init() {
	for k, v := range extraV06Zh {
		zhHans[k] = v
	}
	for k, v := range extraV06En {
		english[k] = v
	}
}
