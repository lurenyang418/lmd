package desktop

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type paletteCommand struct {
	id       string
	label    string
	category string
	command  string
	shortcut string
	disabled bool
	run      func()
}

// paletteCommands 从统一的快捷键注册表与常用动作装配命令列表，复用现有 command() 执行通道。
func (a *nativeApp) paletteCommands() []paletteCommand {
	inSource := sourceMode(a.active())
	list := make([]paletteCommand, 0, len(shortcutActions)+12)
	for _, item := range shortcutActions {
		if item.id == "commandPalette" {
			continue
		}
		cmdName := item.command
		disabled := (a.reading && editingCommand(cmdName)) || (inSource && item.scope == scopeRichText)
		list = append(list, paletteCommand{
			id:       item.id,
			label:    item.label,
			category: item.category,
			command:  cmdName,
			shortcut: *a.settings.Shortcuts.binding(item.id),
			disabled: disabled,
			run:      func() { a.command(cmdName) },
		})
	}
	readingLabel := "进入阅读模式"
	if a.reading {
		readingLabel = "退出阅读模式"
	}
	sidebarLabel := "收起侧栏"
	if a.sidebar < 80 {
		sidebarLabel = "展开侧栏"
	}
	extras := []paletteCommand{
		{id: "reading", label: readingLabel, category: "查找与视图", command: "reading", run: func() { a.command("reading") }},
		{id: "sidebar", label: sidebarLabel, category: "查找与视图", command: "sidebar", run: func() { a.command("sidebar") }},
		{id: "folder", label: "打开文件夹…", category: "文件操作", command: "folder", run: func() { a.command("folder") }},
		{id: "reload", label: "从磁盘重新加载", category: "文件操作", command: "reload", run: func() { a.command("reload") }},
		{id: "export-preview", label: "在浏览器中预览导出", category: "导出", command: "export-preview", run: func() { a.previewExport(a.settings.Export) }},
		{id: "export-settings", label: "打开导出设置", category: "导出", command: "export-settings", run: func() { a.settingsOn, a.settingsSection = true, "export"; a.notify() }},
		{id: "bullet", label: "无序列表", category: "Markdown 格式", command: "bullet", disabled: a.reading || inSource, run: func() { a.command("bullet") }},
		{id: "ordered", label: "有序列表", category: "Markdown 格式", command: "ordered", disabled: a.reading || inSource, run: func() { a.command("ordered") }},
		{id: "task", label: "任务列表", category: "Markdown 格式", command: "task", disabled: a.reading || inSource, run: func() { a.command("task") }},
		{id: "table", label: "插入表格", category: "Markdown 格式", command: "table", disabled: a.reading || inSource, run: func() { a.command("table") }},
		{id: "hr", label: "插入分隔线", category: "Markdown 格式", command: "hr", disabled: a.reading || inSource, run: func() { a.command("hr") }},
	}
	return append(list, extras...)
}

func paletteMatches(query string, item paletteCommand) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	fields := strings.ToLower(item.label + " " + item.category + " " + item.command + " " + item.shortcut + " " + formatShortcutDisplay(item.shortcut))
	for _, token := range strings.Fields(q) {
		if !strings.Contains(fields, token) {
			return false
		}
	}
	return true
}

func (a *nativeApp) filteredPaletteCommands() []paletteCommand {
	all := a.paletteCommands()
	out := make([]paletteCommand, 0, len(all))
	for _, item := range all {
		if paletteMatches(a.paletteQuery, item) {
			out = append(out, item)
		}
	}
	return out
}

func (a *nativeApp) runPaletteCommand(item paletteCommand) {
	if item.disabled || item.run == nil {
		return
	}
	a.paletteOpen = false
	a.notify()
	item.run()
}

// viewCommandPalette 是原生命令面板：支持关键词筛选、上下键选择与回车执行。
func (a *nativeApp) viewCommandPalette() {
	c := ui.Current()
	ui.Dialog(a.paletteOpenSig, func(panel ui.Element) {
		if mods, key, ok := parseShortcut(a.settings.Shortcuts.CommandPalette); ok {
			panel.OverlayShortcut(mods, key, func() {
				a.paletteOpen = false
				a.notify()
			})
		}
		moveSelection := func(delta int) {
			a.paletteQuery = a.paletteQuerySig.Peek()
			items := a.filteredPaletteCommands()
			if len(items) == 0 {
				a.paletteIndex = 0
				a.notify()
				return
			}
			a.paletteIndex = (a.paletteIndex + delta + len(items)) % len(items)
			a.notify()
		}
		runCurrent := func() {
			if !a.paletteOpen {
				return
			}
			a.paletteQuery = a.paletteQuerySig.Peek()
			items := a.filteredPaletteCommands()
			if len(items) == 0 {
				return
			}
			idx := min(max(a.paletteIndex, 0), len(items)-1)
			a.runPaletteCommand(items[idx])
		}
		panel.OverlayShortcut(0, ui.KeyDown, func() { moveSelection(1) })
		panel.OverlayShortcut(0, ui.KeyUp, func() { moveSelection(-1) })
		panel.OverlayShortcut(0, ui.KeyEnter, runCurrent)

		ui.Text("命令面板").Style(s.FontWeight(s.Bold), s.FontSize(scaledNum(18)))
		ui.SearchField(a.paletteQuerySig).
			Placeholder("输入命令名称、分类或快捷键…").
			OnChange(func() {
				a.paletteQuery = a.paletteQuerySig.Peek()
				a.paletteIndex = 0
				a.notify()
			}).
			OnSubmit(runCurrent).
			OnTextKey(func(tk ui.TextKey) bool {
				switch tk.Key {
				case ui.KeyDown:
					moveSelection(1)
					return true
				case ui.KeyUp:
					moveSelection(-1)
					return true
				}
				return false
			}).
			Label("命令搜索").
			Style(s.Width(500), s.Height(scaledPx(34)), s.Margin(4, 0, 6, 0)).
			AutoFocus()

		ui.ScrollView().Style(s.Width(500), s.MinHeight(0), s.MaxHeight(340), s.Padding(0, 6, 4, 0)).Children(func() {
			ui.Dynamic(func() {
				_ = a.uiRev.Get()
				q := a.paletteQuerySig.Get()
				a.paletteQuery = q
				p := settingsColors(c.Theme().Dark)
				items := a.filteredPaletteCommands()
				if len(items) == 0 {
					a.paletteIndex = 0
					ui.Text("没有匹配的命令").Style(s.FontSize(scaledNum(12)), s.TextColor(p.muted), s.Padding(16, 4))
					return
				}
				if a.paletteIndex >= len(items) {
					a.paletteIndex = len(items) - 1
				} else if a.paletteIndex < 0 {
					a.paletteIndex = 0
				}
				for i, item := range items {
					idx := i
					entry := item
					selected := idx == a.paletteIndex
					attrs := []s.Attr{
						s.Width(s.Fill),
						s.Height(scaledPx(36)),
						s.Padding(0, 12),
						s.Gap(10),
						s.Radius(8),
						s.Align(s.Center),
					}
					if entry.disabled {
						attrs = append(attrs, s.Opacity(.45))
					} else {
						attrs = append(attrs, s.Cursor(s.CursorPointer))
						if selected {
							attrs = append(attrs, s.Background(p.selected))
						} else {
							attrs = append(attrs, s.Hover(s.Background(p.fill)))
						}
					}
					b := ui.ButtonBase().Key("palette:"+entry.id).Style(attrs...).Label("命令：" + entry.label)
					if entry.disabled {
						b.Disabled(true)
					}
					b.Children(func() {
						ui.Text(entry.category).Style(s.FontSize(scaledNum(10)), s.TextColor(p.muted), s.Width(scaledPx(74)), s.NoShrink(true), s.SingleLine(true))
						ui.Text(entry.label).Style(s.FontSize(scaledNum(12)), s.TextColor(p.ink), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
						if entry.shortcut != "" {
							ui.Box().Style(s.Padding(3, 7), s.Radius(4), s.Background(p.fillStrong), s.NoShrink(true)).Children(func() {
								ui.Text(formatShortcutDisplay(entry.shortcut)).Style(s.Font(sourceFontFamily), s.FontSize(scaledNum(10)), s.TextColor(p.ink))
							})
						}
					})
					if !entry.disabled {
						b.OnClick(func() {
							a.runPaletteCommand(entry)
						})
					}
				}
			})
		})
		ui.Row().Style(s.Width(500), s.Padding(6, 0, 0, 0), s.Align(s.Center)).Children(func() {
			ui.Text("↑↓ 选择 · Enter 执行 · Esc 关闭").Style(s.FontSize(scaledNum(11)), s.TextColor(s.Palette.TextMuted))
			ui.Spacer()
			settingsFilled(settingsColors(c.Theme().Dark), "关闭").OnClick(func() {
				a.paletteOpen = false
				a.notify()
			})
		})
	})
}
