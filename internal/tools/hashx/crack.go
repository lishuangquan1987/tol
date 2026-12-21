package hashx

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// CrackStatus 是反查结果状态。
type CrackStatus string

const (
	// CrackFound 命中：已本地复核 md5(候选) == 目标。
	CrackFound CrackStatus = "found"
	// CrackNotFound 本轮候选全部尝试完毕且未命中。
	CrackNotFound CrackStatus = "not_found"
	// CrackBudget 候选数量超出预算，未尝试完全部候选。
	CrackBudget CrackStatus = "budget"
	// CrackInvalid 目标哈希格式非法（非 32 位十六进制）。CrackMD5 会返回具体
	// 错误；CrackMD5Multi 为保持签名兼容只返回该状态，需要 error 时改用
	// CrackMD5MultiContext。
	CrackInvalid CrackStatus = "invalid"
)

// CrackMode 是候选生成模式。
type CrackMode string

const (
	// ModeDict 内置常见口令字典。
	ModeDict CrackMode = "dict"
	// ModeDigits 纯数字。
	ModeDigits CrackMode = "digits"
	// ModeLower 纯小写字母。
	ModeLower CrackMode = "lower"
	// ModeAlnum 数字 + 小写字母。
	ModeAlnum CrackMode = "alnum"
)

const (
	// MaxCrackCandidates 是单次反查的候选硬上限（多模式共享）：约 1.5×10^7
	// 次 MD5 校验，与 CrackTimeBudget 共同保证最坏情况在数秒内结束。
	// 各模式默认上限（digits 6 位 = 1e6、lower 4 位 ≈ 4.75e5、alnum 4 位
	// ≈ 1.73e6）都可在默认预算内完整枚举；超出模式上限的长度请求会被拒绝。
	MaxCrackCandidates = 15_000_000
	// CrackTimeBudget 是单次本地反查的默认时间预算（覆盖全部模式和候选生成）；
	// 可用 CrackMD5Context / CrackMD5MultiContext 传入更短的 context 取消。
	CrackTimeBudget = 2 * time.Second
	// maxDictLen 是字典候选的最大长度（超过直接跳过，不浪费预算）。
	maxDictLen = 64
)

// 每种枚举模式允许的最大长度（默认实际可完整枚举空间，远低于候选 / 时间预算）：
// digits ≤6（1e6）、lower ≤4（约 4.75e5）、alnum ≤4（约 1.73e6）。
// 超出上限的 MaxLen 请求由 CrackMD5 返回本地化错误；多模式总尝试仍共享预算。
var modeMaxLen = map[CrackMode]int{
	ModeDict:   maxDictLen,
	ModeDigits: 6,
	ModeLower:  4,
	ModeAlnum:  4,
}

// CrackOptions 控制反查策略。
type CrackOptions struct {
	Mode   CrackMode
	MaxLen int // 0 表示取该模式默认上限；大于模式上限会返回本地化错误
}

// NormalizeHash 清理并校验 32 位 MD5 十六进制串，返回小写规范形式。
func NormalizeHash(s string) (string, error) {
	t := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r':
			return -1
		}
		return r
	}, s)
	t = strings.ToLower(strings.Trim(strings.TrimSpace(t), `"'`))
	if t == "" {
		return "", i18n.E("err.hashx.crack_empty")
	}
	if len(t) != 32 {
		return "", i18n.E("err.hashx.crack_len", len(t))
	}
	for _, r := range t {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return "", i18n.E("err.hashx.crack_hex", string(r))
		}
	}
	return t, nil
}

// CrackExceedsLimit 报告请求的原文长度 maxLen 是否超出某模式的默认枚举上限
// （例如 digits 模式上限为 6 位，请求 7 位返回 true）。目标哈希非法或模式
// 未知 / 字典模式时返回 false；目标本身不能从 MD5 反推长度，这里只比较请求值。
func CrackExceedsLimit(target string, mode CrackMode, maxLen int) bool {
	_, ok := modeMaxLen[mode]
	if !ok || mode == ModeDict {
		return false
	}
	if _, err := NormalizeHash(target); err != nil {
		return false
	}
	return maxLen > modeMaxLen[mode]
}

// CrackMD5Multi 按顺序跑多个模式（命中即停），全部模式共享一份候选预算：
// 多选时总尝试次数仍受 MaxCrackCandidates 与 CrackTimeBudget 约束。目标哈希
// 非法时返回 CrackInvalid（不再吞掉错误伪装成未命中）；需要错误详情可改用
// CrackMD5MultiContext（签名与原函数兼容）。
func CrackMD5Multi(target string, modes []CrackMode) (string, CrackStatus) {
	plain, status, _ := CrackMD5MultiContext(context.Background(), target, modes)
	return plain, status
}

// CrackMD5MultiContext 与 CrackMD5Multi 相同，但支持 context 取消 / 更短超时，
// 并对非法哈希返回 NormalizeHash 的具体错误。
func CrackMD5MultiContext(ctx context.Context, target string, modes []CrackMode) (string, CrackStatus, error) {
	t, err := NormalizeHash(target)
	if err != nil {
		return "", CrackInvalid, err
	}
	var targetRaw [md5.Size]byte
	if raw, derr := hex.DecodeString(t); derr == nil {
		copy(targetRaw[:], raw)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, CrackTimeBudget)
	defer cancel()
	r := newCrackRun(ctx, targetRaw)
	for _, mode := range modes {
		maxLen, ok := modeMaxLen[mode]
		if !ok {
			continue
		}
		if r.exhausted {
			break
		}
		switch mode {
		case ModeDict:
			for _, pw := range commonPasswords {
				if len(pw) > maxLen {
					continue
				}
				if r.try(pw) {
					return r.candidate, CrackFound, nil
				}
				if r.exhausted {
					break
				}
			}
		case ModeDigits:
			limit := pow10(maxLen)
			for n := 0; n <= limit; n++ {
				if r.try(itoa(n)) {
					return r.candidate, CrackFound, nil
				}
				if r.exhausted {
					break
				}
			}
		case ModeLower:
			if enumerate(r, "abcdefghijklmnopqrstuvwxyz", maxLen) {
				return r.candidate, CrackFound, nil
			}
		case ModeAlnum:
			if enumerate(r, "abcdefghijklmnopqrstuvwxyz0123456789", maxLen) {
				return r.candidate, CrackFound, nil
			}
		}
		if r.exhausted {
			break
		}
	}
	if r.exhausted {
		return "", CrackBudget, nil
	}
	return "", CrackNotFound, nil
}

// CrackMD5 对目标 MD5 做本地反查：字典或有限枚举。命中前用标准库复核，
// 保证返回的原文一定与目标哈希一致。默认 2 秒 / 1500 万候选总预算，
// 超限返回 CrackBudget。
func CrackMD5(target string, opt CrackOptions) (string, CrackStatus, error) {
	return CrackMD5Context(context.Background(), target, opt)
}

// CrackMD5Context 与 CrackMD5 相同，但支持 context 取消或更短的超时预算；
// ctx 取消 / deadline 到达时返回 CrackBudget（可通过 ctx.Err() 区分调用方取消）。
func CrackMD5Context(ctx context.Context, target string, opt CrackOptions) (string, CrackStatus, error) {
	t, err := NormalizeHash(target)
	if err != nil {
		return "", "", err
	}
	mode := opt.Mode
	if mode == "" {
		mode = ModeDict
	}
	maxLen, ok := modeMaxLen[mode]
	if !ok {
		return "", "", i18n.E("err.hashx.crack_mode", string(mode))
	}
	// MaxLen 只能收窄范围；显式请求超过模式上限时明确报错（不再静默截断成
	// 模式上限后返回 not_found，避免用户误以为已尝试更长空间）。
	if opt.MaxLen > maxLen {
		return "", "", i18n.E("err.hashx.crack_max_len", string(mode), maxLen, opt.MaxLen)
	}
	if opt.MaxLen > 0 && opt.MaxLen < maxLen {
		maxLen = opt.MaxLen
	}
	var targetRaw [md5.Size]byte
	if raw, derr := hex.DecodeString(t); derr == nil {
		copy(targetRaw[:], raw)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, CrackTimeBudget)
	defer cancel()
	r := newCrackRun(ctx, targetRaw)

	switch mode {
	case ModeDict:
		for _, pw := range commonPasswords {
			if len(pw) > maxLen {
				continue
			}
			if r.try(pw) {
				return r.candidate, CrackFound, nil
			}
			if r.exhausted {
				break
			}
		}
	case ModeDigits:
		limit := pow10(maxLen)
		for n := 0; n <= limit; n++ {
			if r.try(itoa(n)) {
				return r.candidate, CrackFound, nil
			}
			if r.exhausted {
				break
			}
		}
	case ModeLower:
		if enumerate(r, "abcdefghijklmnopqrstuvwxyz", maxLen) {
			return r.candidate, CrackFound, nil
		}
	case ModeAlnum:
		if enumerate(r, "abcdefghijklmnopqrstuvwxyz0123456789", maxLen) {
			return r.candidate, CrackFound, nil
		}
	}
	if r.exhausted {
		return "", CrackBudget, nil
	}
	return "", CrackNotFound, nil
}

// crackRun 在候选生成循环间共享候选预算、时间预算与取消信号。
// 每 1024 个候选才读一次时钟 / context（MD5 单次约百纳秒，检查过密会明显降速）。
type crackRun struct {
	target    [md5.Size]byte
	remaining int
	steps     int
	deadline  time.Time
	ctx       context.Context
	candidate string
	exhausted bool
}

func newCrackRun(ctx context.Context, target [md5.Size]byte) *crackRun {
	r := &crackRun{target: target, remaining: MaxCrackCandidates, ctx: ctx, deadline: time.Now().Add(CrackTimeBudget)}
	if d, ok := ctx.Deadline(); ok && d.Before(r.deadline) {
		r.deadline = d
	}
	if ctx.Err() != nil {
		r.exhausted = true
	}
	return r
}

// spend 消耗一个候选额度并周期性检查 deadline / ctx；预算耗尽时置 exhausted。
func (r *crackRun) spend() bool {
	if r.exhausted {
		return false
	}
	if r.remaining <= 0 {
		r.exhausted = true
		return false
	}
	r.steps++
	if r.steps&1023 == 0 {
		if !time.Now().Before(r.deadline) || r.ctx.Err() != nil {
			r.exhausted = true
			return false
		}
	}
	r.remaining--
	return true
}

// try 尝试一个候选并本地复核目标 MD5。
func (r *crackRun) try(s string) bool {
	if !r.spend() {
		return false
	}
	if md5.Sum([]byte(s)) == r.target {
		r.candidate = s
		return true
	}
	return false
}

// enumerate 按长度递增（1..to）、同长度内按字典序枚举 alphabet 的全部候选，
// 逐个复核目标哈希，返回是否命中；预算耗尽时停止并置 r.exhausted。
// 用原始字节比较避免逐候选 hex 编码的开销。
func enumerate(r *crackRun, alphabet string, to int) bool {
	n := len(alphabet)
	buf := make([]byte, to)
	for length := 1; length <= to; length++ {
		// 初始化为第一个候选（全 alphabet[0]）
		for i := range buf[:length] {
			buf[i] = alphabet[0]
		}
		for {
			if !r.spend() {
				return false
			}
			sum := md5.Sum(buf[:length])
			if sum == r.target {
				r.candidate = string(buf[:length])
				return true
			}
			// 进位到下一个候选：先定位当前字符在 alphabet 中的下标
			//（字母与数字之间字节不连续，不能按原始字节自增），再判断溢出
			d := length - 1
			for d >= 0 {
				pos := -1
				for i := 0; i < n; i++ {
					if buf[d] == alphabet[i] {
						pos = i
						break
					}
				}
				if pos+1 < n {
					buf[d] = alphabet[pos+1]
					break
				}
				buf[d] = alphabet[0]
				d--
			}
			if d < 0 {
				break
			}
		}
	}
	return false
}

func pow10(n int) int {
	v := 1
	for i := 0; i < n; i++ {
		v *= 10
	}
	return v - 1
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// CommonPasswords 返回内置字典（供测试与 UI 展示条数）。
func CommonPasswords() []string {
	out := make([]string, len(commonPasswords))
	copy(out, commonPasswords)
	return out
}

// commonPasswords 是内置常见口令字典：数字连号、键盘组合、常见英文口令、
// 常见中文拼音口令与常见网站默认口令模式。规模约数百条，全部为公开弱口令常识。
var commonPasswords = []string{
	// 连续数字
	"0", "1", "12", "123", "1234", "12345", "123456", "1234567", "12345678",
	"123456789", "1234567890", "987654321", "111111", "222222", "333333",
	"666666", "7777777", "888888", "8888888", "999999", "000000", "112233",
	"121212", "123123", "123321", "654321", "520520", "521521", "13141314",
	"147258369", "159357", "753951", "159753", "13579", "24680",
	// 键盘组合
	"qwerty", "qwertyuiop", "qazwsx", "qwe123", "qwer1234", "asdfgh",
	"asdfghjkl", "zxcvbn", "zxcvbnm", "1qaz2wsx", "1q2w3e4r", "1q2w3e",
	"zaq12wsx", "!qaz2wsx", "qazxsw", "asdf1234", "abcd1234", "a123456",
	"aa123456", "abc123", "abc123456", "abcd1234!", "p@ssw0rd",
	// 常见英文口令
	"password", "password1", "password12", "password123", "passw0rd",
	"passwd", "pass", "pass1", "root", "toor", "admin", "admin1", "admin123",
	"admin888", "admin666", "administrator", "login", "welcome", "welcome1",
	"letmein", "iloveyou", "iloveyou1", "monkey", "dragon", "sunshine",
	"princess", "football", "baseball", "master", "hello", "freedom",
	"whatever", "trustno1", "shadow", "michael", "jennifer", "charlie",
	"thomas", "jessica", "hannah", "superman", "batman", "spiderman",
	"pokemon", "tigger", "purple", "cookie", "summer", "winter", "spring",
	"autumn", "harley", "andrew", "daniel", "jordan", "hunter", "ranger",
	"buster", "soccer", "hockey", "killer", "george", "sexy", "andrea",
	"loveme", "test", "test123", "guest", "guest123", "user", "user123",
	"default", "sample", "example", "temp", "temp123", "changeme", "secret",
	// 常见中文拼音口令
	"woaini", "woaini1314", "woaini520", "aini", "woshishui", "mm123456",
	"qq123456", "taobao", "weibo123", "zhimakaimen", "nihaoma", "xiexie",
	"wang123", "zhang123", "li123456", "chen123", "liu123456", "yang123",
	"huang123", "zhao123", "zhou123", "wu123456", "xu1234", "sun123",
	"zhu123", "ma123456", "lin123", "he123456", "guo123", "cai123456",
	// 域名 / 产品默认
	"github", "github123", "gitlab", "docker", "mysql", "oracle", "redis",
	"tomcat", "jenkins", "jenkins123", "grafana", "zabbix", "nagios",
	"raspberry", "ubuntu", "debian", "centos", "linux", "windows",
	"android", "iphone", "huawei", "xiaomi", "oppo", "vivo", "zhongxing",
	// 年份组合
	"123456a", "a123456789", "123qwe", "qwe123!", "1234qwer", "1234abcd",
	"abcd@1234", "abcd12345", "12341234", "11223344", "10203040",
	"12345678910", "0123456789", "10203450", "1234321", "12344321",
	"11111111", "00000000", "12131415", "88888888", "66668888",
	"20202020", "20212021", "20222022", "20232023", "20242024", "20252025",
	"20000101", "20001001", "19900101", "19950101", "19800101", "19491001",
	// 常见模式
	"aa11bb22", "qpalzm", "zpqlm", "poiuy", "lkjhg", "mnbvc", "0987654321",
	"zxcvbasdf", "1a2b3c4d", "2wsx3edc", "5tgb6yhn", "7ujm8ik",
	"abcdef", "abcdefg", "abcdefgh", "abcabc", "aabbcc", "xyz123",
	"okokok", "yesyes", "nonono", "hahaha", "hehehe", "lalala",
	// 补充：连号 / 重复 / 键盘竖排 / 短数字
	"1122", "2233", "3344", "5566", "7788", "9900", "1357", "2468",
	"135791", "246810", "98765", "56789", "789456", "456123",
	"789456123", "147258", "369258", "147369", "357159", "246857",
	"0123", "3210", "0451", "10086", "10010", "114114", "120120",
	"a12345678", "aa123456789", "qq123456789", "111213", "5201314",
	"1314520", "1314521", "7758521", "147852369", "1597532468",
	// 补充：拼音与词组
	"nimabi", "caonima", "woaidepos", "xiaoxue", "dazhong", "xiaomi123",
	"woshinige", "nihaowoyaohao", "zuiaini", "aiwo", "suibian", "wunai",
	"jiayou", "fanghui", "nianqing", "yonggan", "zizhu", "ziyou",
	"minzhu", "pingan", "xingfu", "kuaile", "jiankang", "caifu",
	// 补充：常见英文口令续
	"matrix", "phoenix", "corvette", "gibson", "thunder", "mercedes",
	"bmw123", "porsche", "ferrari", "lamborghini", "corolla", "civic",
	"ncc1701", "pepper", "maggie", "banana", "chicken", "candy",
	"orange", "hammer", "fender", "guitar", "samsung", "google123",
	"apple123", "facebook", "twitter", "instagram", "tiktok", "douyin",
	"bilibili", "zhihu123", "alipay", "wechat123", "qqq123", "email123",
	// 补充：模式口令
	"zaq1xsw2", "xsw2zaq1", "1qazxsw2", "qazwsxedc", "wsxedcrfv",
	"!@#$%^", "!@#$%^&*", "q1w2e3", "q1w2e3r4", "1a2b3c", "7y8u9i",
	"abcdefg123", "asd123", "zxc123", "qwe789", "asd456", "zxc456",
	"1234ab", "abcd12", "10241024", "520520520", "666888", "999777",
	"88886666", "5201314520", "1234567890123", "000123", "100200",
	"135246", "789789", "456456", "321321", "147147", "258258", "369369",
}
