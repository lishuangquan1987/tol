package i18n

// catalog_fix_tools_b 收录全量审查修复（tools B 组）新增的文案：Compose 转换、
// 图片 / 二维码边界、JWT 边界、NanoID 字母表、Recipe 行预算、条码位图预算与
// GitHub 资源链接 / 自定义前缀校验。
var extraFixToolsBZh = map[string]string{
	"err.compose.flag_unsupported": "选项 %s 暂不支持转换为 Compose 配置",
	"err.compose.value":            "选项 %s 的参数 %q 无效",
	"err.compose.log_opt":          "--log-opt 需要 key=value 形式，当前为 %q",
	"err.compose.ulimit":           "无法解析 --ulimit 参数 %q（应为 name=soft[:hard]）",
	"err.compose.gpus":             "不支持的 --gpus 参数 %q（支持 all 或正整数数量；更复杂的设备约束请手动配置 Compose deploy 字段）",
	"err.compose.ip_unsupported":   "docker run --ip 无法直接映射为 Compose 服务字段；请在 Compose 中通过 networks.<name>.ipv4_address 配置静态 IP",
	"err.compose.port":             "无法解析端口配置 %v：%v",
	"err.compose.volume":           "无法解析卷配置 %v：%v",
	"err.compose.argv":             "服务 %q 的 %s 配置无效：%v",

	"err.image.too_large": "图片像素过大（%d×%d，超过上限 %d 百万像素）",

	"err.qr.decode_too_large":    "图片过大（%d×%d，超过解码上限 %d 百万像素）",
	"err.qr.decode_unsupported":  "二维码包含暂不支持的编码段（模式 %d），无法完整解码",
	"err.qr.decode_empty_result": "二维码中没有可读取的内容",
	"err.qr.logo_too_large":      "Logo 图片过大（%d 字节，上限 %d MiB）",
	"err.qr.logo_pixels":         "Logo 图片像素过大（%d×%d，超过上限 %d 百万像素）",

	"err.jwt.ttl_overflow": "有效期过长，无法计算过期时间",

	"err.id.alphabet_utf8": "字母表必须是合法的 UTF-8 文本",

	"err.recipe.too_many_lines": "文本行数过多（%d 行，上限 %d 行），请先缩小输入",
	"err.recipe.line_work":      "文本行处理累计数据量超过上限（%d MiB），请减少行级步骤或缩小输入",

	"err.barcode.too_large": "条码位图过大（%d×%d 像素，超过上限 %d 百万像素）；请降低模块宽度或高度，或缩短内容",

	"err.ghx.custom_prefix": "自定义镜像前缀无效：需为 http(s) 链接，且不能包含空格、引号或控制字符",
	"gh.kind_asset":         "GitHub 资源链接",
}

var extraFixToolsBEn = map[string]string{
	"err.compose.flag_unsupported": "Option %s is not supported for Compose conversion",
	"err.compose.value":            "Invalid value for option %s: %q",
	"err.compose.log_opt":          "--log-opt expects key=value, got %q",
	"err.compose.ulimit":           "Cannot parse --ulimit value %q (expected name=soft[:hard])",
	"err.compose.gpus":             "Unsupported --gpus value %q (use all or a positive count; configure complex device constraints manually in Compose deploy)",
	"err.compose.ip_unsupported":   "docker run --ip has no direct Compose service field; configure a static IP via networks.<name>.ipv4_address in Compose",
	"err.compose.port":             "Cannot parse port entry %v: %v",
	"err.compose.volume":           "Cannot parse volume entry %v: %v",
	"err.compose.argv":             "Service %q has an invalid %s entry: %v",

	"err.image.too_large": "Image is too large (%d×%d exceeds the %d megapixel limit)",

	"err.qr.decode_too_large":    "Image too large to decode (%d×%d exceeds the %d megapixel limit)",
	"err.qr.decode_unsupported":  "QR code contains an unsupported segment (mode %d); cannot decode fully",
	"err.qr.decode_empty_result": "QR code contains no readable content",
	"err.qr.logo_too_large":      "Logo image is too large (%d bytes; limit %d MiB)",
	"err.qr.logo_pixels":         "Logo image has too many pixels (%d×%d exceeds the %d megapixel limit)",

	"err.jwt.ttl_overflow": "TTL is too large to compute an expiration time",

	"err.id.alphabet_utf8": "Alphabet must be valid UTF-8 text",

	"err.recipe.too_many_lines": "Too many lines to process (%d lines; limit %d); narrow the input first",
	"err.recipe.line_work":      "Cumulative line-processing work exceeds the %d MiB limit; reduce line-level steps or narrow the input",

	"err.barcode.too_large": "Barcode bitmap is too large (%d×%d pixels exceeds the %d megapixel limit); reduce module width/height or shorten the content",

	"err.ghx.custom_prefix": "Invalid custom mirror prefix: use an http(s) URL without spaces, quotes, or control characters",
	"gh.kind_asset":         "GitHub asset link",
}

func init() {
	for k, v := range extraFixToolsBZh {
		zhHans[k] = v
	}
	for k, v := range extraFixToolsBEn {
		english[k] = v
	}
}
