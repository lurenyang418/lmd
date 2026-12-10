package desktop

import (
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/workspace"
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
		{id: "quick-open", label: "快速打开文件", category: "文件操作", command: "quick-open", shortcut: "Mod-p", run: func() { a.command("quick-open") }},
		{id: "reopen-tab", label: "重新打开已关闭标签", category: "文件操作", command: "reopen-tab", shortcut: "Mod-Shift-t", run: func() { a.command("reopen-tab") }},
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
			ui.Dynamic(func() {
				settingsFilled(settingsColors(c.Theme().Dark), "关闭").OnClick(func() {
					a.paletteOpen = false
					a.notify()
				})
			})
		})
	})
}

type quickOpenItem struct {
	key      string
	label    string
	detail   string
	badge    string
	tabIndex int    // >= 0 表示切到已打开标签
	relPath  string // 工作区相对路径
	absPath  string // 绝对路径（已关闭标签等）
}

func (a *nativeApp) toggleQuickOpen() {
	if a.quickOpen {
		a.quickOpen = false
		a.notify()
		return
	}
	a.paletteOpen = false
	a.shortcutHelpOpen = false
	a.quickOpen = true
	a.quickQuery = ""
	a.quickIndex = 0
	a.notify()
}

func (a *nativeApp) collectQuickOpenItems() []quickOpenItem {
	var out []quickOpenItem
	seenAbs := map[string]bool{}
	for i, tab := range a.tabs {
		doc, ok := a.document(tab.id)
		if !ok {
			continue
		}
		name := doc.Name
		if name == "" {
			name = "未命名.md"
		}
		if doc.Path != "" {
			seenAbs[doc.Path] = true
		}
		out = append(out, quickOpenItem{
			key:      "tab:" + tab.id,
			label:    name,
			detail:   doc.Path,
			badge:    "已打开",
			tabIndex: i,
		})
	}
	var walk func(nodes []workspace.Node)
	walk = func(nodes []workspace.Node) {
		for _, node := range nodes {
			if node.Directory {
				walk(node.Children)
				continue
			}
			out = append(out, quickOpenItem{
				key:      "ws:" + node.Path,
				label:    node.Name,
				detail:   node.Path,
				badge:    "工作区",
				tabIndex: -1,
				relPath:  node.Path,
			})
		}
	}
	walk(a.tree)
	for i := len(a.closedTabs) - 1; i >= 0; i-- {
		path := a.closedTabs[i]
		if seenAbs[path] {
			continue
		}
		seenAbs[path] = true
		out = append(out, quickOpenItem{
			key:      "closed:" + path,
			label:    filepath.Base(path),
			detail:   path,
			badge:    "最近关闭",
			tabIndex: -1,
			absPath:  path,
		})
	}
	return out
}

func (a *nativeApp) filteredQuickOpenItems() []quickOpenItem {
	all := a.collectQuickOpenItems()
	q := strings.ToLower(strings.TrimSpace(a.quickQuery))
	if q == "" {
		return all
	}
	tokens := strings.Fields(q)
	var out []quickOpenItem
	for _, item := range all {
		hay := strings.ToLower(item.label + " " + item.detail + " " + item.badge)
		ok := true
		for _, tok := range tokens {
			if !strings.Contains(hay, tok) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, item)
		}
	}
	return out
}

func (a *nativeApp) runQuickOpenItem(item quickOpenItem) {
	a.quickOpen = false
	a.quickQuery = ""
	a.quickIndex = 0
	if item.tabIndex >= 0 {
		a.selectTab(item.tabIndex)
		return
	}
	if item.relPath != "" {
		a.openWorkspace(item.relPath)
		a.notify()
		return
	}
	if item.absPath != "" {
		a.enqueueOpen([]string{item.absPath})
	}
	a.notify()
}

// viewQuickOpen 提供 Mod+P 文件快速跳转弹窗。
func (a *nativeApp) viewQuickOpen() {
	c := ui.Current()
	ui.Dialog(a.quickOpenSig, func(panel ui.Element) {
		panel.OverlayShortcut(ui.Cmd, ui.KeyP, func() {
			a.quickOpen = false
			a.notify()
		})
		moveSelection := func(delta int) {
			items := a.filteredQuickOpenItems()
			if len(items) == 0 {
				a.quickIndex = 0
				return
			}
			a.quickIndex = (a.quickIndex + delta + len(items)) % len(items)
			a.notify()
		}
		runCurrent := func() {
			if !a.quickOpen {
				return
			}
			items := a.filteredQuickOpenItems()
			if len(items) == 0 {
				return
			}
			idx := a.quickIndex
			if idx < 0 || idx >= len(items) {
				idx = 0
			}
			a.runQuickOpenItem(items[idx])
		}
		panel.OverlayShortcut(0, ui.KeyDown, func() { moveSelection(1) })
		panel.OverlayShortcut(0, ui.KeyUp, func() { moveSelection(-1) })
		panel.OverlayShortcut(0, ui.KeyEnter, runCurrent)

		ui.Text("快速打开").Style(s.FontWeight(s.Bold), s.FontSize(scaledNum(18)))
		ui.SearchField(a.quickQuerySig).
			Placeholder("输入文件名或路径…").
			OnChange(func() {
				a.quickQuery = a.quickQuerySig.Peek()
				a.quickIndex = 0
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
			Label("快速打开搜索").
			Style(s.Width(500), s.Height(scaledPx(34)), s.Margin(4, 0, 6, 0), s.BorderWidth(0), s.Radius(10), s.Background(s.Palette.Surface)).
			AutoFocus()

		ui.ScrollView().Style(s.Width(500), s.MinHeight(0), s.MaxHeight(340), s.Padding(0, 6, 4, 0)).Children(func() {
			ui.Dynamic(func() {
				_ = a.uiRev.Get()
				q := a.quickQuerySig.Get()
				a.quickQuery = q
				p := settingsColors(c.Theme().Dark)
				items := a.filteredQuickOpenItems()
				if len(items) == 0 {
					a.quickIndex = 0
					ui.Text("没有匹配的文档").Style(s.FontSize(scaledNum(12)), s.TextColor(p.muted), s.Padding(16, 4))
					return
				}
				if a.quickIndex >= len(items) {
					a.quickIndex = len(items) - 1
				} else if a.quickIndex < 0 {
					a.quickIndex = 0
				}
				for i, item := range items {
					idx := i
					entry := item
					selected := idx == a.quickIndex
					attrs := []s.Attr{
						s.Width(s.Fill),
						s.Height(scaledPx(38)),
						s.Padding(0, 12),
						s.Gap(10),
						s.Radius(8),
						s.Align(s.Center),
						s.Cursor(s.CursorPointer),
					}
					if selected {
						attrs = append(attrs, s.Background(p.selected))
					} else {
						attrs = append(attrs, s.Hover(s.Background(p.fill)))
					}
					b := ui.ButtonBase().Key("quick:"+entry.key).Style(attrs...).Label("打开：" + entry.label)
					b.Children(func() {
						ui.Icon(nativeIcons["file-text"]).Style(s.Width(scaledPx(14)), s.Height(scaledPx(14)), s.NoShrink(true), s.TextColor(p.muted))
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
							ui.Text(entry.label).Style(s.FontSize(scaledNum(12)), s.TextColor(p.ink), s.SingleLine(true))
							if entry.detail != "" && entry.detail != entry.label {
								ui.Text(entry.detail).Style(s.FontSize(scaledNum(10)), s.TextColor(p.muted), s.SingleLine(true))
							}
						})
						ui.Box().Style(s.Padding(2, 7), s.Radius(4), s.Background(p.fillStrong), s.NoShrink(true)).Children(func() {
							ui.Text(entry.badge).Style(s.FontSize(scaledNum(10)), s.TextColor(p.muted))
						})
					})
					b.OnClick(func() {
						a.runQuickOpenItem(entry)
					})
				}
			})
		})
		ui.Row().Style(s.Width(500), s.Padding(6, 0, 0, 0), s.Align(s.Center)).Children(func() {
			ui.Text("↑↓ 选择 · Enter 打开 · Esc 关闭").Style(s.FontSize(scaledNum(11)), s.TextColor(s.Palette.TextMuted))
			ui.Spacer()
			ui.Dynamic(func() {
				settingsFilled(settingsColors(c.Theme().Dark), "关闭").OnClick(func() {
					a.quickOpen = false
					a.notify()
				})
			})
		})
	})
}
