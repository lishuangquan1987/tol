// Package mockx 生成可复现的假数据（姓名、邮箱、手机号、身份证、银行卡、地址等），
// 支持 JSON / CSV / SQL / 纯文本行输出。相同 Seed 生成的结果完全一致。
package mockx

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Options 控制生成数量、语言、随机种子与输出格式。
type Options struct {
	Count  int    // 1..1000，默认 10
	Locale string // "zh" | "en"
	Seed   int64
	Format string // "json" | "csv" | "sql" | "lines"
}

// User 是一行生成的假数据。
type User struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Gender    string `json:"gender"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	IDCard    string `json:"id_card"`
	BankCard  string `json:"bank_card"`
	Address   string `json:"address"`
	Company   string `json:"company"`
	Job       string `json:"job"`
	IP        string `json:"ip"`
	CreatedAt string `json:"created_at"`
}

var (
	surnamesZh  = []string{"王", "李", "张", "刘", "陈", "杨", "黄", "赵", "吴", "周", "徐", "孙", "马", "朱", "胡", "郭", "何", "高", "林", "罗"}
	givenZh     = []string{"伟", "芳", "娜", "敏", "静", "丽", "强", "磊", "军", "洋", "勇", "艳", "杰", "娟", "涛", "明", "超", "秀英", "霞", "平", "刚", "桂英", "浩", "宇", "轩", "子涵", "雨萱", "思远", "嘉怡", "一鸣"}
	citiesZh    = []string{"北京市朝阳区建国路", "上海市浦东新区世纪大道", "广州市天河区体育西路", "深圳市南山区科技园", "杭州市西湖区文三路", "成都市武侯区人民南路", "南京市鼓楼区中山路", "武汉市洪山区珞喻路", "西安市雁塔区科技路", "苏州市工业园区星湖街"}
	streetsZh   = []string{"88 号", "66 号", "120 号", "9 号", "18 号", "200 号", "35 号", "77 号"}
	companiesZh = []string{"云杉科技有限公司", "星河网络科技", "青松数据服务", "远航软件", "极光信息技术", "同舟云计算", "木棉创新科技", "山海智能"}
	jobsZh      = []string{"后端工程师", "前端工程师", "测试工程师", "产品经理", "运维工程师", "数据分析师", "算法工程师", "项目经理"}

	firstNamesEn = []string{"Alice", "Bob", "Charlie", "Diana", "Ethan", "Fiona", "George", "Hannah", "Isaac", "Julia", "Kevin", "Laura", "Michael", "Nina", "Oscar", "Paula", "Quinn", "Ryan", "Sophia", "Tom"}
	lastNamesEn  = []string{"Smith", "Johnson", "Williams", "Brown", "Jones", "Garcia", "Miller", "Davis", "Wilson", "Anderson", "Taylor", "Thomas", "Moore", "Martin", "Lee", "Clark"}
	citiesEn     = []string{"New York", "San Francisco", "Seattle", "Austin", "Boston", "Chicago", "Denver", "Portland", "Miami", "Atlanta"}
	streetsEn    = []string{"Oak St", "Maple Ave", "Pine Rd", "Cedar Ln", "Elm St", "Lake Blvd", "Hill Rd", "Park Way"}
	companiesEn  = []string{"Acme Labs", "Northwind Tech", "Bluebird Data", "Silverline Systems", "Harbor Cloud", "Pinecone Software", "Summit AI", "Orchard Digital"}
	jobsEn       = []string{"Backend Engineer", "Frontend Engineer", "QA Engineer", "Product Manager", "SRE", "Data Analyst", "ML Engineer", "Project Manager"}
)

// DefaultOptions 返回默认参数。
func DefaultOptions() Options {
	return Options{Count: 10, Locale: "zh", Seed: 42, Format: "json"}
}

// Generate 生成数据并格式化为文本。
func Generate(opt Options) (string, error) {
	if opt.Count <= 0 {
		opt.Count = 10
	}
	if opt.Count > 1000 {
		return "", i18n.E("err.mock.count")
	}
	if opt.Locale == "" {
		opt.Locale = "zh"
	}
	if opt.Format == "" {
		opt.Format = "json"
	}
	r := rand.New(rand.NewSource(opt.Seed))
	users := make([]User, 0, opt.Count)
	for i := 0; i < opt.Count; i++ {
		users = append(users, genUser(r, i+1, opt.Locale))
	}
	switch opt.Format {
	case "json":
		b, err := json.MarshalIndent(users, "", "  ")
		if err != nil {
			return "", i18n.E("err.mock.format", err)
		}
		return string(b), nil
	case "csv":
		var b strings.Builder
		w := csv.NewWriter(&b)
		_ = w.Write([]string{"id", "name", "gender", "email", "phone", "id_card", "bank_card", "address", "company", "job", "ip", "created_at"})
		for _, u := range users {
			_ = w.Write([]string{
				strconv.Itoa(u.ID), u.Name, u.Gender, u.Email, u.Phone, u.IDCard, u.BankCard,
				u.Address, u.Company, u.Job, u.IP, u.CreatedAt,
			})
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return "", i18n.E("err.mock.format", err)
		}
		return strings.TrimRight(b.String(), "\n"), nil
	case "sql":
		var b strings.Builder
		for _, u := range users {
			fmt.Fprintf(&b, "INSERT INTO users (id, name, gender, email, phone, id_card, bank_card, address, company, job, ip, created_at) VALUES (%d, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s);\n",
				u.ID, sqlStr(u.Name), sqlStr(u.Gender), sqlStr(u.Email), sqlStr(u.Phone), sqlStr(u.IDCard), sqlStr(u.BankCard),
				sqlStr(u.Address), sqlStr(u.Company), sqlStr(u.Job), sqlStr(u.IP), sqlStr(u.CreatedAt))
		}
		return strings.TrimRight(b.String(), "\n"), nil
	case "lines":
		var b strings.Builder
		for _, u := range users {
			fmt.Fprintf(&b, "%s <%s> %s\n", u.Name, u.Email, u.Phone)
		}
		return strings.TrimRight(b.String(), "\n"), nil
	default:
		return "", i18n.E("err.mock.format", opt.Format)
	}
}

func pick(r *rand.Rand, list []string) string { return list[r.Intn(len(list))] }

func genUser(r *rand.Rand, id int, locale string) User {
	u := User{ID: id}
	if locale == "en" {
		first, last := pick(r, firstNamesEn), pick(r, lastNamesEn)
		u.Name = first + " " + last
		u.Email = strings.ToLower(first+"."+last) + strconv.Itoa(r.Intn(900)+100) + "@example.com"
		u.Phone = fmt.Sprintf("+1-555-%03d-%04d", r.Intn(1000), r.Intn(10000))
		u.Address = fmt.Sprintf("%d %s, %s", r.Intn(900)+100, pick(r, streetsEn), pick(r, citiesEn))
		u.Company = pick(r, companiesEn)
		u.Job = pick(r, jobsEn)
	} else {
		u.Name = pick(r, surnamesZh) + pick(r, givenZh)
		if r.Intn(2) == 0 {
			u.Name += pick(r, givenZh)
		}
		u.Email = fmt.Sprintf("user%d@example.com", 10000+r.Intn(90000))
		u.Phone = fmt.Sprintf("1%d%09d", 3+r.Intn(7), r.Intn(1000000000))
		u.Address = pick(r, citiesZh) + " " + pick(r, streetsZh)
		u.Company = pick(r, companiesZh)
		u.Job = pick(r, jobsZh)
	}
	u.IDCard = genIDCard(r)
	// 性别严格由身份证第 17 位（顺序码末位）奇偶推导：奇数为男、偶数为女，
	// 保证 gender 与 id_card 永远一致（所有语言 / 输出格式共用同一行数据）。
	if (u.IDCard[16]-'0')%2 == 1 {
		u.Gender = "male"
	} else {
		u.Gender = "female"
	}
	u.BankCard = genBankCard(r)
	u.IP = fmt.Sprintf("%d.%d.%d.%d", 10+r.Intn(200), r.Intn(256), r.Intn(256), 1+r.Intn(254))
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	u.CreatedAt = base.Add(time.Duration(r.Intn(365*24)) * time.Hour).Format("2006-01-02 15:04:05")
	return u
}

// genIDCard 生成带合法校验位的 18 位身份证号（地区 110101）；第 17 位顺序码末位
// 的奇偶决定性别（奇男偶女），genUser 据此设置 Gender。
func genIDCard(r *rand.Rand) string {
	year := 1965 + r.Intn(40)
	month := 1 + r.Intn(12)
	day := 1 + r.Intn(28)
	seq := r.Intn(900) + 100
	body := fmt.Sprintf("110101%d%02d%02d%03d", year, month, day, seq)
	weights := []int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	sum := 0
	for i, c := range body {
		sum += int(c-'0') * weights[i]
	}
	check := "10X98765432"[sum%11]
	return body + string(check)
}

// genBankCard 生成 19 位、通过 Luhn 校验的假银行卡号（6222 开头）。
func genBankCard(r *rand.Rand) string {
	digits := make([]int, 18)
	digits[0], digits[1], digits[2], digits[3] = 6, 2, 2, 2
	for i := 4; i < 18; i++ {
		digits[i] = r.Intn(10)
	}
	sum := 0
	for i := 0; i < 18; i++ {
		d := digits[i]
		if i%2 == 1 { // 19 位卡号从右数第 2 位（下标 17）开始隔位翻倍
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	check := (10 - sum%10) % 10
	var b strings.Builder
	for _, d := range digits {
		b.WriteByte(byte('0' + d))
	}
	b.WriteByte(byte('0' + check))
	return b.String()
}

func sqlStr(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
