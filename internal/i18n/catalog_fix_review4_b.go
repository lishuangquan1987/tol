package i18n

// catalog_fix_review4_b 收录工具层 B 第四轮收口复审新增的文案：
// Compose 网络附件（aliases / 静态 IP / link-local IP）回环需要普通 --network 名称。
var extraFixReview4BZh = map[string]string{
	"err.compose.network_attachment": "网络附件选项（--network-alias / --ip / --ip6 / --link-local-ip）需要普通用户自定义网络名作为 --network；host、none、bridge、default、container:*、service:* 不支持",
}

var extraFixReview4BEn = map[string]string{
	"err.compose.network_attachment": "Network attachment options (--network-alias / --ip / --ip6 / --link-local-ip) require a regular user-defined --network name; host, none, bridge, default, container:*, and service:* are not supported",
}

func init() {
	for k, v := range extraFixReview4BZh {
		zhHans[k] = v
	}
	for k, v := range extraFixReview4BEn {
		english[k] = v
	}
}
