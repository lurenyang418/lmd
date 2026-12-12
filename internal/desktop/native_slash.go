package desktop

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type slashAnchorProvider interface {
	SlashAnchor() (query string, x, y, lineH, viewW, viewH float32, ok bool)
	ConsumeSlash(markdown string) bool
}

type slashCommand struct {
	id       string
	label    string
	alias    string
	icon     string
	format   string // 非空时调用 editor.Format(format)
	markdown string // 非空时直接粘贴 Markdown 片段
}

var slashCommands = []slashCommand{
	{id: "heading1", label: "一级标题", alias: "h1 title", icon: "heading-1", format: "heading1"},
	{id: "heading2", label: "二级标题", alias: "h2", icon: "heading-2", format: "heading2"},
	{id: "heading3", label: "三级标题", alias: "h3", icon: "heading-3", format: "heading3"},
	{id: "codeblock", label: "代码块", alias: "code pre", icon: "square-code", format: "codeblock"},
	{id: "table", label: "表格", alias: "table grid", icon: "table", format: "table"},
	{id: "quote", label: "引用", alias: "quote", icon: "quote", format: "quote"},
	{id: "task", label: "任务列表", alias: "todo task check", icon: "list-checks", format: "task"},
	{id: "bullet", label: "无序列表", alias: "list ul", icon: "list", format: "bullet"},
	{id: "ordered", label: "有序列表", alias: "ol num", icon: "list-ordered", format: "ordered"},
	{id: "hr", label: "分隔线", alias: "hr divider line", icon: "minus", format: "hr"},
	{id: "math", label: "公式块", alias: "math latex tex", icon: "code", markdown: "$$\nE = mc^2\n$$"},
	{id: "callout", label: "提示块", alias: "callout tip note", icon: "quote", markdown: "> [!tip]\n> 写下提示内容"},
	{id: "mermaid", label: "流程图", alias: "mermaid diagram chart", icon: "square-code", markdown: "```mermaid\ngraph LR\n  A[开始] --> B[结束]\n```"},
}

func filterSlashCommands(query string) []slashCommand {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return slashCommands
	}
	var out []slashCommand
	for _, item := range slashCommands {
		hay := strings.ToLower(item.id + " " + item.label + " " + item.alias)
		if strings.Contains(hay, q) {
			out = append(out, item)
		}
	}
	return out
}

func (a *nativeApp) applySlashCommand(editor documentEditor, item slashCommand) {
	provider, ok := editor.(slashAnchorProvider)
	if !ok {
		return
	}
	if item.id == "ai" {
		if !provider.ConsumeSlash("") {
			return
		}
		a.syncEditor(a.active())
		a.openAIGenerate(editor)
		return
	}
	if !provider.ConsumeSlash(item.markdown) {
		return
	}
	if item.format != "" {
		editor.Format(item.format)
	}
	if f, ok := editor.(interface{ Focus() }); ok {
		f.Focus()
	}
	a.syncEditor(a.active())
	a.notify()
}

// viewSlashMenu 在空行输入 "/" 时于光标下方浮出轻量结构块插入菜单。
func (a *nativeApp) viewSlashMenu(editor documentEditor) {
	if a.reading {
		return
	}
	provider, ok := editor.(slashAnchorProvider)
	if !ok {
		return
	}
	query, x, y, lineH, viewW, viewH, shown := provider.SlashAnchor()
	if !shown {
		return
	}
	items := filterSlashCommands(query)
	if a.settings.AI.Enabled {
		aiItem := slashCommand{id: "ai", label: "AI 写作", alias: "ai 写作 续写 生成 润色 write generate", icon: "sparkles"}
		q := strings.ToLower(strings.TrimSpace(query))
		if q == "" || strings.Contains(aiItem.id, q) || strings.Contains(strings.ToLower(aiItem.label), q) || strings.Contains(aiItem.alias, q) {
			items = append([]slashCommand{aiItem}, items...)
		}
	}
	if len(items) == 0 {
		return
	}
	c := ui.Current()
	const menuW = float32(168)
	rowH := scaledNum(30)()
	naturalH := float32(len(items))*rowH + float32(max(len(items)-1, 0))*2 + 12
	menuH := min(naturalH, 280)
	left := max(12, min(x, viewW-menuW-12))
	top := y + lineH + 6
	if viewH > 0 {
		below := viewH - (y + lineH + 6) - 12
		above := y - 6 - 12
		if below < menuH && above > below {
			menuH = min(menuH, max(120, above))
			top = max(12, y-menuH-6)
		} else if below < menuH {
			menuH = max(120, below)
		}
	}
	bg, shadow := style.Palette.Background, style.Hex("#7052392e")
	if c.Theme().Dark {
		bg, shadow = style.Hex("#35322f"), style.Hex("#00000066")
	}
	p := settingsColors(c.Theme().Dark)
	menu := ui.ScrollView().Style(
		style.Position(style.Absolute),
		style.Left(left),
		style.Top(top),
		style.Width(menuW),
		style.Height(menuH),
		style.Padding(6),
		style.Radius(10),
		style.Background(bg),
		style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: 0, Color: shadow}),
	).KeepScrollbars(naturalH > menuH).Label("斜杠插入菜单")
	menu.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
			for _, item := range items {
				entry := item
				b := ui.ButtonBase().Key("slash:"+entry.id).Style(
					style.Width(style.Fill),
					style.Height(scaledPx(30)),
					style.Padding(0, 8),
					style.Gap(8),
					style.Radius(7),
					style.Justify(style.Start),
					style.Align(style.Center),
					style.Cursor(style.CursorPointer),
					ui.Animate(uiColorTransition),
					style.Hover(style.Background(p.fill)),
				).Label("插入：" + entry.label)
				b.Children(func() {
					ui.Icon(nativeIcons[entry.icon]).Style(style.Width(scaledPx(14)), style.Height(scaledPx(14)), style.NoShrink(true), style.TextColor(p.muted))
					ui.Text(entry.label).Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
				})
				b.OnClick(func() {
					a.applySlashCommand(editor, entry)
				})
			}
		})
	})
}
