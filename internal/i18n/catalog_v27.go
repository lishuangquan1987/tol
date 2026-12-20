package i18n

// catalog_v27 收录 Mock 假数据自动重生成、种子递增换一批、结果元信息与校验文案。
var extraV27Zh = map[string]string{
	"mock.desc":       "生成可复现的中文 / 英文测试数据：姓名、性别、邮箱、手机号、身份证、银行卡、地址、公司、职位、IP。相同随机种子输出完全一致；修改数量 / 种子 / 语言 / 格式后自动重新生成，换一批自动递增种子。",
	"mock.card":       "生成参数",
	"mock.regenerate": "换一批（种子 +1）",
	"mock.auto_hint":  "修改数量、种子、语言或格式后 180 ms 自动重新生成（不写历史）；相同种子输出可复现，点「换一批」自动递增种子。",
	"mock.meta":       "%d 条 · %s · %s · 种子 %d",
	"mock.err_count":  "数量需为 1–1000 的整数",
	"mock.err_seed":   "随机种子需为整数",
}

var extraV27En = map[string]string{
	"mock.desc":       "Generate reproducible Chinese / English test data: name, gender, email, phone, ID card, bank card, address, company, job, IP. The same seed always produces the same output; changing count / seed / language / format regenerates automatically, and New batch increments the seed.",
	"mock.card":       "Options",
	"mock.regenerate": "New batch (seed +1)",
	"mock.auto_hint":  "Changing count, seed, language or format regenerates automatically after 180 ms (no history entry). The same seed is reproducible; New batch increments the seed.",
	"mock.meta":       "%d rows · %s · %s · seed %d",
	"mock.err_count":  "Count must be an integer from 1 to 1000",
	"mock.err_seed":   "Seed must be an integer",
}

func init() {
	for k, v := range extraV27Zh {
		zhHans[k] = v
	}
	for k, v := range extraV27En {
		english[k] = v
	}
}
