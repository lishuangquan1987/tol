package detect

import "testing"

// 首页识别新增 CIDR 网段与 Cron 表达式（拆页后各自的工具页可被直接带到）。
func TestDetectCIDRAndCron(t *testing.T) {
	cases := []struct {
		in    string
		kind  Kind
		tools []string
	}{
		{"10.0.0.0/24", KindCIDR, []string{"cidr"}},
		{"192.168.1.100/32", KindCIDR, []string{"cidr"}},
		{"2001:db8::/32", KindCIDR, []string{"cidr"}},
		{"30 4 * * 1-5", KindCron, []string{"cron"}},
		{"*/15 9-18 * * *", KindCron, []string{"cron"}},
		{"0 0 12 * * 5", KindCron, []string{"cron"}},
		{"@daily", KindCron, []string{"cron"}},
		// 数字串仍是时间戳，带点但前缀越界或普通文本不误判为 CIDR / Cron。
		{"1700028800", KindTimestamp, []string{"time"}},
		{"10.0.0.0/33", KindText, nil},
		{"https://example.com/a?b=1", KindURL, []string{"net"}},
		{"hello world foo bar", KindText, nil},
	}
	for _, c := range cases {
		res := Detect(c.in)
		if res.Kind != c.kind {
			t.Errorf("Detect(%q) kind = %q, want %q", c.in, res.Kind, c.kind)
			continue
		}
		if len(c.tools) == 0 {
			continue
		}
		if len(res.Actions) == 0 || res.Actions[0].ToolID != c.tools[0] {
			t.Errorf("Detect(%q) first action = %+v, want tool %q", c.in, res.Actions, c.tools[0])
		}
	}
}
