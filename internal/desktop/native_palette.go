package desktop

import (
	"strings"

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
		{id: "export-settings", label: "打开导出设置", category: "导出", command: "export-settings", run: func() { a.settingsOn, a.settingsSection = true, "export" }},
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
	item.run()
}

// viewCommandPalette 是原生命令面板：支持关键词筛选、上下键选择与回车执行。
func (a *nativeApp) viewCommandPalette(c *ui.Context) {
	if !a.paletteOpen {
		return
	}
	p := settingsColors(c.Theme().Dark)
	ui.Modal(c, &a.paletteOpen, func() {
		if mods, key, ok := parseShortcut(a.settings.Shortcuts.CommandPalette); ok && c.Shortcut(mods, key) {
			a.paletteOpen = false
			return
		}
		items := a.filteredPaletteCommands()
		if len(items) == 0 {
			a.paletteIndex = 0
		} else if a.paletteIndex >= len(items) {
			a.paletteIndex = len(items) - 1
		} else if a.paletteIndex < 0 {
			a.paletteIndex = 0
		}

		ui.Text(c, "命令面板").Bold().FontSize(scaled(c, 18))
		field := ui.SearchField(c, &a.paletteQuery).Label("命令搜索").Placeholder("输入命令名称、分类或快捷键…").Width(500).Height(scaled(c, 34)).Margin(4, 0, 6, 0).AutoFocus()
		if field.Changed() {
			a.paletteIndex = 0
		}
		if len(items) > 0 {
			if c.Shortcut(0, ui.KeyDown) {
				a.paletteIndex = (a.paletteIndex + 1) % len(items)
			} else if c.Shortcut(0, ui.KeyUp) {
				a.paletteIndex = (a.paletteIndex - 1 + len(items)) % len(items)
			} else if field.Submitted() || c.Shortcut(0, ui.KeyEnter) {
				a.runPaletteCommand(items[a.paletteIndex])
				return
			}
		}

		ui.Scroll(c).Width(500).MinHeight(0).MaxHeight(340).Padding(0, 6, 4, 0).Children(func() {
			if len(items) == 0 {
				ui.Text(c, "没有匹配的命令").FontSize(scaled(c, 12)).TextColor(p.muted).Padding(16, 4)
				return
			}
			for i, item := range items {
				idx := i
				entry := item
				selected := idx == a.paletteIndex
				b := ui.ButtonBase(c.Key("palette:"+entry.id)).FillWidth().Height(scaled(c, 36)).Padding(0, 12).Gap(10).Radius(8).AlignItems(ui.Center).Label("命令：" + entry.label)
				if entry.disabled {
					b.Disabled(true).Opacity(.45)
				} else {
					b.Cursor(ui.CursorPointer)
					if selected {
						b.Background(p.selected)
					} else if b.Hovered() {
						b.Background(p.fill)
					}
				}
				b.Children(func() {
					ui.Text(c, entry.category).FontSize(scaled(c, 10)).TextColor(p.muted).Width(scaled(c, 74)).Shrink(0).SingleLine()
					ui.Text(c, entry.label).FontSize(scaled(c, 12)).TextColor(p.ink).Grow(1).MinWidth(0).SingleLine()
					if entry.shortcut != "" {
						ui.Box(c).Padding(3, 7).Radius(4).Background(p.fillStrong).Shrink(0).Children(func() {
							ui.Text(c, formatShortcutDisplay(entry.shortcut)).Font(sourceFontFamily).FontSize(scaled(c, 10)).TextColor(p.ink)
						})
					}
				})
				if !entry.disabled && b.Clicked() {
					a.runPaletteCommand(entry)
				}
			}
		})
		ui.Row(c).Width(500).Padding(6, 0, 0, 0).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "↑↓ 选择 · Enter 执行 · Esc 关闭").FontSize(scaled(c, 11)).TextColor(p.muted)
			ui.Spacer(c)
			if settingsFilled(c, p, "关闭").Clicked() {
				a.paletteOpen = false
			}
		})
	})
}
