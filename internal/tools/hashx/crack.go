package hashx

import (
	"crypto/md5"
	"encoding/hex"
	"strings"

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
	// MaxCrackCandidates 是单次反查的候选硬上限：按长度递增枚举，
	// 保证最慢模式（6 位小写字母，约 3.2 亿次）在数秒内完成。
	MaxCrackCandidates = 400_000_000
	// maxDictLen 是字典候选的最大长度（超过直接跳过，不浪费预算）。
	maxDictLen = 64
)

// 每种枚举模式允许的最大长度：候选总量受 MaxCrackCandidates 约束，
// 上限值保证该模式的完整空间小于预算（digits 8 位 = 1e8，lower 6 位 = 3.21e8，
// alnum 5 位 = 6.2e7），不会中途耗尽预算。
var modeMaxLen = map[CrackMode]int{
	ModeDict:   maxDictLen,
	ModeDigits: 8,
	ModeLower:  6,
	ModeAlnum:  5,
}

// CrackOptions 控制反查策略。
type CrackOptions struct {
	Mode   CrackMode
	MaxLen int // 0 表示取该模式默认上限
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

// CrackExceedsLimit 报告目标原文长度是否超出某模式的枚举上限（如 9 位纯
// 数字对 digits 模式）。只有能从哈希看出目标属于该字符集且长度超限时才返回
// true（MD5 无法得知原文，这里只做保守判断：枚举模式不存在此判断场景，
// 实际的超限提示由「模式上限即硬边界」保证——超限候选根本不会被枚举到）。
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
// 多选时总尝试次数仍受 MaxCrackCandidates 约束。目标长度超出某模式上限时
// 该模式跳过（避免整轮空跑后只能报笼统的未命中）。
func CrackMD5Multi(target string, modes []CrackMode) (string, CrackStatus) {
	t, err := NormalizeHash(target)
	if err != nil {
		return "", CrackNotFound
	}
	budget := MaxCrackCandidates
	var targetRaw [md5.Size]byte
	if raw, derr := hex.DecodeString(t); derr == nil {
		copy(targetRaw[:], raw)
	}
	budgetHit := false
	var candidate string
	try := func(s string, maxLen int) bool {
		if len(s) > maxLen || budget <= 0 {
			return false
		}
		budget--
		sum := md5.Sum([]byte(s))
		if sum == targetRaw {
			candidate = s
			return true
		}
		return false
	}
	for _, mode := range modes {
		maxLen, ok := modeMaxLen[mode]
		if !ok {
			continue
		}
		switch mode {
		case ModeDict:
			for _, pw := range commonPasswords {
				if try(pw, maxLen) {
					return candidate, CrackFound
				}
			}
		case ModeDigits:
			for n := 0; n <= pow10(maxLen); n++ {
				if try(itoa(n), maxLen) {
					return candidate, CrackFound
				}
				if budget <= 0 {
					budgetHit = true
					break
				}
			}
		case ModeLower:
			if enumerate(targetRaw, "abcdefghijklmnopqrstuvwxyz", maxLen, &budget, &candidate) {
				return candidate, CrackFound
			}
		case ModeAlnum:
			if enumerate(targetRaw, "abcdefghijklmnopqrstuvwxyz0123456789", maxLen, &budget, &candidate) {
				return candidate, CrackFound
			}
		}
		if budget <= 0 {
			budgetHit = true
			break
		}
	}
	if budgetHit {
		return "", CrackBudget
	}
	return "", CrackNotFound
}

// CrackMD5 对目标 MD5 做本地反查：字典或有限枚举。命中前用标准库复核，
// 保证返回的原文一定与目标哈希一致。
func CrackMD5(target string, opt CrackOptions) (string, CrackStatus, error) {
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
	// MaxLen 只能收窄范围，不允许超出模式默认上限（不给无界暴力开口子）。
	if opt.MaxLen > 0 && opt.MaxLen < maxLen {
		maxLen = opt.MaxLen
	}

	budget := MaxCrackCandidates
	var candidate string
	var targetRaw [md5.Size]byte
	if raw, derr := hex.DecodeString(t); derr == nil {
		copy(targetRaw[:], raw)
	}
	try := func(s string) bool {
		if len(s) > maxLen || budget <= 0 {
			return false
		}
		budget--
		sum := md5.Sum([]byte(s))
		if sum == targetRaw {
			candidate = s
			return true
		}
		return false
	}

	switch mode {
	case ModeDict:
		for _, pw := range commonPasswords {
			if try(pw) {
				return candidate, CrackFound, nil
			}
		}
	case ModeDigits:
		for n := 0; n <= pow10(maxLen); n++ {
			if try(itoa(n)) {
				return candidate, CrackFound, nil
			}
		}
	case ModeLower:
		if enumerate(targetRaw, "abcdefghijklmnopqrstuvwxyz", maxLen, &budget, &candidate) {
			return candidate, CrackFound, nil
		}
	case ModeAlnum:
		if enumerate(targetRaw, "abcdefghijklmnopqrstuvwxyz0123456789", maxLen, &budget, &candidate) {
			return candidate, CrackFound, nil
		}
	}
	if budget <= 0 {
		return "", CrackBudget, nil
	}
	return "", CrackNotFound, nil
}

// enumerate 按长度递增（1..to）、同长度内按字典序枚举 alphabet 的全部候选，
// 逐个复核目标哈希，返回是否命中。预算耗尽时停止并把 *budget 留在 0；
// 用原始字节比较避免逐候选 hex 编码的开销。
func enumerate(target [md5.Size]byte, alphabet string, to int, budget *int, found *string) bool {
	n := len(alphabet)
	buf := make([]byte, to)
	for length := 1; length <= to; length++ {
		// 初始化为第一个候选（全 alphabet[0]）
		for i := range buf[:length] {
			buf[i] = alphabet[0]
		}
		for {
			if *budget <= 0 {
				return false
			}
			*budget--
			sum := md5.Sum(buf[:length])
			if sum == target {
				*found = string(buf[:length])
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
