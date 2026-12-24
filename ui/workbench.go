package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"
)

// fillPages 列出「输入 + 结果」的铺满页：它们的页面不套外层 ScrollView，标题一行、
// 工具条一行，剩余高度全部给输入区与结果区，两个区域各自在框内滚动（设计规格：
// docs/superpowers/specs/2026-12-23-workbench-fill-layout-design.md）。
var fillPages = map[string]bool{
	"json": true, "escape": true, "convert": true, "text": true, "diff": true,
	"regex": true, "jwt": true, "cert": true, "compose": true,
}

// tSpace 是主题间距度量的简写：tSpace(n) == mgoUntrackTheme().Space(n)。
func tSpace(n float32) float32 { return mgoUntrackTheme().Space(n) }

// fillPageColumn 是铺满页的根列：吃掉外壳剩余高度（Grow，而不是 Height(Fill)——后者是
// 父容器的 100%，加上顶栏就会溢出窗口），内边距比普通页收紧，把空间留给内容。
func (a *App) fillPageColumn(t *ui.Theme) ui.Element {
	pad := t.Space(4)
	gap := t.Space(2)
	if a.isMobile() {
		pad = t.Space(3)
	}
	return ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Padding(pad), s.Gap(gap))
}

// fillSplit 把页面剩余高度（或宽度）对半分给两块区域：桌面左右、手机上下。
// 每块内部自己滚动；主轴上只用 Grow + Shrink + MinHeight(0)（不用 Height(Fill)，它会让
// 两块各占 100% 而溢出）；桌面左右时高度是交叉轴，Height(Fill) 才是对的。
func (a *App) fillSplit(t *ui.Theme, first, second func()) {
	half := func() ui.Element {
		return ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(t.Space(2)))
	}
	if a.isMobile() {
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(t.Space(2))).Children(func() {
			half().Children(first)
			half().Children(second)
		})
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(t.Space(3))).Children(func() {
		half().Style(s.Height(s.Fill), s.MinWidth(0)).Children(first)
		half().Style(s.Height(s.Fill), s.MinWidth(0)).Children(second)
	})
}

// fillSplitVertical 把剩余高度对半分给上下两块（桌面与手机相同），用于「两个输入 + 结果」
// 这类需要横向空间的页（如文本对比的左右对齐视图）。
func (a *App) fillSplitVertical(t *ui.Theme, first, second func()) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(t.Space(2))).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(t.Space(2))).Children(first)
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(t.Space(2))).Children(second)
	})
}

// fillHeader 是铺满页的标题行：标题与一行简介并排（窄时简介换到下一行），把高度让给内容；
// 手机上只留标题——简介会折成三四行，把上半屏的编辑器挤得只剩几行。
func (a *App) fillHeader(t *ui.Theme, title, desc string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
		ant.Title(title, ant.H4)
		if desc != "" && !a.isMobile() {
			hintParagraph(desc, ant.TextSecondary())
		}
	})
}

// editorFrame 是带行号编辑器的外框：与 ant 输入框同款描边 / 圆角 / 悬停与聚焦主色描边。
// 内层编辑器必须在 Children 闭包里创建（MyGo 在构造时把元素挂到当前父容器）。
func editorFrame(t *ui.Theme) ui.Element {
	hover := ant.HoverColor(t, t.Accent)
	return ui.Row().Style(
		s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Align(s.Stretch),
		s.Radius(t.Radius), s.Background(t.Surface),
		s.BorderWidth(1), s.BorderColor(t.Border),
		s.Hover(s.BorderColor(hover)),
		s.FocusWithin(s.BorderColor(hover), s.Shadow(s.BoxShadow{Spread: 2, Color: hover.Alpha(0.1)})),
	)
}

// inputEditor 返回（并缓存）某个输入信号对应的编辑器状态：带行号、占位符、软换行，
// 关掉自动补括号 / 折叠 / 缩进线——这是粘贴和处理文本的工具，不是写代码的 IDE。
func (a *App) inputEditor(sig *ui.Signal[string], ph, aria string) *editor.State {
	if a.editors == nil {
		a.editors = map[*ui.Signal[string]]*editor.State{}
	}
	if st, ok := a.editors[sig]; ok {
		return st
	}
	st := &editor.State{
		Buffer:         editor.NewBuffer(sig.Peek()),
		LineNumbers:    editor.LineNumbersOn,
		SoftWrap:       true,
		NoAutoClose:    true,
		NoFolding:      true,
		NoIndentGuides: true,
		Placeholder:    ph,
		Label:          aria,
	}
	a.editors[sig] = st
	return st
}

// editorInput 渲染「带行号的多行输入」并桥接编辑器与信号：
//   - 编辑器里打字 / 粘贴 → 写回信号并调用 onChange（沿用各页的自动执行防抖）；
//   - 信号被程序改写（清空 / 填入示例 / 用作输入 / 首页带入）→ 同步到编辑器。
//
// 两个 Watch 都只在内容真的不同时才写，不会互相触发成环。
func (a *App) editorInput(sig *ui.Signal[string], ph, aria string, onChange func()) ui.Element {
	t := mgoUntrackTheme()
	st := a.inputEditor(sig, ph, aria)
	ui.Watch(sig.Get, func(text, _ string) {
		if st.Buffer.String() != text {
			st.Buffer.Set(text)
		}
	})
	ui.Watch(st.Version, func(_, _ uint64) {
		text := st.Buffer.String()
		if sig.Peek() != text {
			sig.Set(text)
			if onChange != nil {
				onChange()
			}
		}
	})
	frame := editorFrame(t)
	frame.Children(func() {
		el := focusOnEnter(editor.View(st))
		el.Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0))
	})
	return frame
}

// codeViewer 渲染只读的带行号结果视图：内容变化时同步到缓冲区（保留滚动位置），
// 框内滚动，超长结果不再需要「展开全部」。key 标识调用点，让同一个位置复用同一份状态。
func (a *App) codeViewer(key, text string) ui.Element {
	return a.codeViewerWithFolding(key, text, false)
}

// jsonCodeViewer 为 JSON 结果打开编辑器自带的缩进 / 括号折叠（只读视图仍可折叠，
// 复制按钮始终复制完整结果）。仅 JSON 结果使用，避免所有只读文本都出现折叠箭头。
func (a *App) jsonCodeViewer(key, text string) ui.Element {
	return a.codeViewerWithFolding(key, text, true)
}

func (a *App) codeViewerWithFolding(key, text string, folding bool) ui.Element {
	t := mgoUntrackTheme()
	if a.viewers == nil {
		a.viewers = map[string]*editor.State{}
	}
	st, ok := a.viewers[key]
	if !ok {
		st = &editor.State{
			Buffer:         editor.NewBuffer(text),
			ReadOnly:       true,
			LineNumbers:    editor.LineNumbersOn,
			SoftWrap:       true,
			NoFolding:      !folding,
			NoIndentGuides: true,
			Label:          a.t("common.result_region"),
		}
		a.viewers[key] = st
	} else if st.Buffer.String() != text {
		st.Buffer.Set(text)
	}
	frame := editorFrame(t)
	frame.Children(func() {
		editor.View(st).Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0))
	})
	return frame
}

// tabState 返回（并缓存）某个结果区的 tab 选中下标信号。
func (a *App) tabState(key string) *ui.Signal[int] {
	if a.tabs == nil {
		a.tabs = map[string]*ui.Signal[int]{}
	}
	if sel, ok := a.tabs[key]; ok {
		return sel
	}
	sel := ui.NewSignal(0)
	a.tabs[key] = sel
	return sel
}

// fillResultCard 是铺满页的结果卡：标题行（标题点明操作，可带一行上下文说明）+「复制结果」
// 与可选的附加按钮，下方是撑满剩余高度的只读带行号视图。读信号，随信号变化重建；
// 结果为空时不渲染。
func (a *App) fillResultCard(key, title, note string, out *ui.Signal[string], extra ...func()) {
	ui.Dynamic(func() {
		val := out.Get()
		if strings.TrimSpace(val) == "" {
			return
		}
		actions := make([]func(), 0, len(extra)+1)
		actions = append(actions, func() { a.linkButton(a.t("common.copy_result"), func() { a.copyText(out.Peek()) }) })
		actions = append(actions, extra...)
		a.resultHeader(title, note, actions...)
		a.codeViewer(key, a.clip(val))
	})
}

// resultTabBar 只渲染「多个结果段落」的 tab 导航（不渲染内容），由 workbench 的右栏头调用。
// labels 少于两段时不渲染 tab 头（单结果页用栏头标题代替）。
func (a *App) resultTabBar(key string, labels []string) {
	if len(labels) <= 1 {
		return
	}
	sel := a.tabState(key)
	items := make([]ant.TabItem, len(labels))
	for i, l := range labels {
		items[i] = ant.Tab(l)
	}
	ant.Tabs(sel, items, ant.TabsSize(ant.Small))
}

// resultTabBody 渲染当前选中的 tab 内容（与 resultTabBar 共用同一个 tab 信号）。
// labels 与 bodies 一一对应；只有一段时直接渲染它，不出 tab 头。
func (a *App) resultTabBody(key string, labels []string, bodies ...func()) {
	if len(labels) == 0 {
		return
	}
	if len(labels) == 1 {
		bodies[0]()
		return
	}
	sel := a.tabState(key)
	ui.Dynamic(func() {
		i := sel.Get()
		if i < 0 || i >= len(bodies) {
			i = 0
		}
		bodies[i]()
	})
}

// resultTabs 是栏头与内容连排的便捷形式（diff 等纵向布局的结果区直接使用）：
// resultTabBar + resultTabBody。
func (a *App) resultTabs(key string, labels []string, bodies ...func()) {
	a.resultTabBar(key, labels)
	a.resultTabBody(key, labels, bodies...)
}

// paneTitle 是 workbench 栏头里的栏名（「输入」「测试文本」）：和右栏的 tab 行 /
// 结果标题行同处一行头栏，因此下面两个内容框的顶边与底边始终对齐。
func (a *App) paneTitle(text string) {
	ant.Paragraph(text, ant.TextStrong())
}

// workbench 是铺满页的统一骨架（2026-12-23 按实机反馈重排）：
//   - tools：整行工具区，放在标题下方、两个内容框之上——模式选择、选项、次要输入、
//     示例 / 清空 / 运行、暂停与错误提示都在这里；整页宽度让它们不再挤在左栏底部换行，
//     更不会把输入框压扁或截断；
//   - 栏头：左栏的栏名（「输入」/「测试文本」）与右栏的 tab + 结果标题 / 动作放在同一个
//     Row 里底部对齐，因此下边左右两个框的顶边严格对齐；
//   - 内容区：左（输入）、右（结果）各占一半，填满剩余高度并各自在框内滚动。手机端
//     工具区在上，输入区与结果区上下各占剩余高度的一半。
func (a *App) workbench(t *ui.Theme, tools, leftHead, rightHead, left, right func()) {
	noop := func() {}
	if tools == nil {
		tools = noop
	}
	if leftHead == nil {
		leftHead = noop
	}
	if rightHead == nil {
		rightHead = noop
	}
	if a.isMobile() {
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(t.Space(2))).Children(func() {
			tools()
			half := func(head, body func()) {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(t.Space(1))).Children(func() {
					head()
					body()
				})
			}
			half(leftHead, left)
			half(rightHead, right)
		})
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(t.Space(3))).Children(func() {
		tools()
		// 栏头 Row：左右两列等宽，顶部对齐。resultHeader 在窄桌面会占两行（标题行 +
		// 动作行）；End 对齐会把左栏名压到动作行，造成「解析结果」在上、左栏名却与
		// 复制按钮同行的错位，并在结果出现 / 消失时只移动左栏标题。Start 让两栏标题
		// 始终共用同一条顶线。
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(leftHead)
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(rightHead)
		})
		// 两个内容框：同一 Row 里的两个等宽列，顶边相同、底边相同（各 Grow/Shrink 吃满剩余高度）。
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(t.Space(3))).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MinHeight(0)).Children(left)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MinHeight(0)).Children(right)
		})
	})
}

// fillToolbar 是铺满页的工具条：左侧是模式 / 选项（小一号控件， editors 才是主角），
// 右侧是动作（示例 / 清空 / 运行），窄时自动换行。
func (a *App) fillToolbar(left func(), right func()) {
	if a.isMobile() {
		// 窄屏左侧选项与右侧动作各自独占一行：右侧整组靠右、允许组内换行，
		// 不再挤在左侧控件的剩余宽度里变成每按钮一行（英文 diff 曾膨胀到 4 行）。
		ui.Column().Style(s.Width(s.Fill), s.Gap(tSpace(2))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(tSpace(2)), s.Wrap(true), s.Align(s.Center)).Children(left)
			ui.Row().Style(s.Width(s.Fill), s.Gap(tSpace(2)), s.Wrap(true), s.Justify(s.End), s.Align(s.Center)).Children(right)
		})
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(tSpace(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
		left()
		// 把右侧动作当成一个会整体换行的组：空间不够时 group 仍保持在同一行并靠右，
		// 不再把「清空」之类的最后一个按钮单独甩到下一行行首。
		ui.Row().Style(
			s.Grow(1), s.Gap(tSpace(2)), s.Wrap(true),
			s.Justify(s.End), s.Align(s.Center),
		).Children(right)
	})
}

// smallText 是工具条里的次要文字按钮（示例 / 清空）：小一号、去内边距，视觉上不与主按钮争。
func (a *App) smallText(label string, fn func()) ui.Element {
	return ant.Button(label, ant.ButtonText(), ant.Size(ant.Small), ant.OnClick(fn)).Style(s.Padding(0, tSpace(1)))
}

// resultHeader 是结果区的标题行：左侧「结果 · <操作>」（可带一行上下文说明），右侧是
// 动作按钮；与下方的只读视图共用一条左网格线。
func (a *App) resultHeader(title, note string, actions ...func()) {
	// 标题行与动作行始终分层：动作组不再靠 Grow 抢标题同行剩余宽度。960 DIP 的桌面
	// 最小窗口半个结果栏只有约 340 DIP（比 390 手机的内容区还窄），放进同行会被挤到
	// 标题前面 / 拆成孤立按钮。现在标题稳定在上，全部动作作为一组靠右在下。
	ui.Column().Style(s.Width(s.Fill), s.Gap(tSpace(1))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(tSpace(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Paragraph(title, ant.TextStrong())
			if note != "" {
				hintParagraph(note, ant.TextSecondary())
			}
		})
		if len(actions) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(tSpace(2)), s.Wrap(true), s.Justify(s.End), s.Align(s.Center)).Children(func() {
				for _, fn := range actions {
					fn()
				}
			})
		}
	})
}

// emptyHint 是结果区没有内容时的空状态：在剩余空间里居中放 ant.Empty（浅灰线性图标 +
// 一句引导）。空状态同样放在与输入 / 结果编辑器一致的描边面板里（Surface 背景、圆角、
// 细边框、撑满剩余高度），这样空结果时右栏不是一片空白背景，左右两块面板仍顶底对齐。
func (a *App) emptyHint(text string) {
	t := mgoUntrackTheme()
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0),
		s.Align(s.Center), s.Justify(s.Center),
		s.Radius(t.Radius), s.Background(t.Surface),
		s.BorderWidth(1), s.BorderColor(t.Border),
	).Children(func() {
		ant.Empty(ant.EmptyDescription(text))
	})
}

// resultPanel 给「自定义内容」的结果区（文本统计小卡、智能识别候选、正则反馈 / 预设、
// JWT 解析 / 签发、证书列表）套上与输入编辑器同形的描边面板：Surface 背景、圆角、
// 1px Border、内边距，撑满右栏剩余高度并与左输入框同顶同底。只读视图 codeViewer /
// editorFrame 与空状态 emptyHint 自己已经带同样面板，不再套这一层。
func (a *App) resultPanel(children func()) {
	t := mgoUntrackTheme()
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0),
		s.Padding(t.Space(3)), s.Gap(t.Space(2)),
		s.Radius(t.Radius), s.Background(t.Surface),
		s.BorderWidth(1), s.BorderColor(t.Border),
	).Children(children)
}
