package diffx

// sideInlineMaxPairBytes 限制单对改动行做词级 Myers 的合计字节数：正常代码 /
// 日志行能享受行内高亮；超长行只画整行底色，避免一行就把单线程卡住。
const sideInlineMaxPairBytes = 2 << 10

// InlinePart 是同一行内按词切分的差异片段：Equal 两侧共有，Del 只在左侧，
// Add 只在右侧。Text 始终是对应侧原文。
type InlinePart struct {
	Text string
	Kind Kind
}

// SideCell 是并排对比中的一侧。Present 为 false 表示这一行在该侧不存在
// （例如新增行没有旧文本行）；LineNo 是它在原文本中从 1 开始的行号。
type SideCell struct {
	Present bool
	LineNo  int
	Text    string
	Kind    Kind
	Parts   []InlinePart
}

// SideRow 是并排对比的一行：左侧是旧文本，右侧是新文本。连续删除与新增
// 会按顺序配对成行，配对成功的行带词级 Parts 供行内着色。
type SideRow struct {
	Left  SideCell
	Right SideCell
}

// SideRows 把行级差异序列整理为并排视图的行。它不重新运行行差异算法：
// 输入必须是同一份 Lines / LinesOpt 输出，保证选项和统计口径一致。
func SideRows(lines []Line) []SideRow {
	out := make([]SideRow, 0, len(lines))
	oldNo, newNo := 1, 1
	var dels, adds []SideCell
	flush := func() {
		if len(dels) == 0 && len(adds) == 0 {
			return
		}
		n := len(dels)
		if len(adds) > n {
			n = len(adds)
		}
		for i := 0; i < n; i++ {
			var row SideRow
			if i < len(dels) {
				row.Left = dels[i]
			}
			if i < len(adds) {
				row.Right = adds[i]
			}
			if row.Left.Present && row.Right.Present && len(row.Left.Text)+len(row.Right.Text) <= sideInlineMaxPairBytes {
				row.Left.Parts, row.Right.Parts = sideInlineParts(row.Left.Text, row.Right.Text)
			}
			out = append(out, row)
		}
		dels, adds = nil, nil
	}
	for _, l := range lines {
		switch l.Kind {
		case Equal:
			flush()
			rightText := l.RightText
			if rightText == "" {
				// 兼容手工构造或未携带 RightText 的旧 Lines 结果。
				rightText = l.Text
			}
			out = append(out, SideRow{
				Left:  SideCell{Present: true, LineNo: oldNo, Text: l.Text, Kind: Equal},
				Right: SideCell{Present: true, LineNo: newNo, Text: rightText, Kind: Equal},
			})
			oldNo++
			newNo++
		case Del:
			dels = append(dels, SideCell{Present: true, LineNo: oldNo, Text: l.Text, Kind: Del})
			oldNo++
		case Add:
			adds = append(adds, SideCell{Present: true, LineNo: newNo, Text: l.Text, Kind: Add})
			newNo++
		}
	}
	flush()
	return out
}

// sideInlineParts 对已配对的删除 / 新增行做词级切分。这里不传忽略选项：
// 行级配对口径由 LinesOpt 决定，行内着色则忠实展示两侧原始文本。
func sideInlineParts(left, right string) ([]InlinePart, []InlinePart) {
	var lp, rp []InlinePart
	for _, l := range Words(left, right, Options{}) {
		switch l.Kind {
		case Equal:
			part := InlinePart{Text: l.Text, Kind: Equal}
			lp, rp = append(lp, part), append(rp, part)
		case Del:
			lp = append(lp, InlinePart{Text: l.Text, Kind: Del})
		case Add:
			rp = append(rp, InlinePart{Text: l.Text, Kind: Add})
		}
	}
	// 防御：词级结果必须能逐字拼回原文。若未来分词规则变化导致无法还原，
	// 宁可整行着色也不丢字符、不显示另一侧的文本。
	if joinInlineParts(lp) != left {
		lp = []InlinePart{{Text: left, Kind: Del}}
	}
	if joinInlineParts(rp) != right {
		rp = []InlinePart{{Text: right, Kind: Add}}
	}
	return lp, rp
}

func joinInlineParts(parts []InlinePart) string {
	total := 0
	for _, p := range parts {
		total += len(p.Text)
	}
	var b []byte
	b = make([]byte, 0, total)
	for _, p := range parts {
		b = append(b, p.Text...)
	}
	return string(b)
}
