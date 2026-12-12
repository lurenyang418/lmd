package desktop

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// viewShortcutHelpDialog 从统一快捷键注册表动态生成速查弹窗，支持实时搜索与跳转修改。
func (a *nativeApp) viewShortcutHelpDialog() {
	c := ui.Current()
	ui.Dialog(a.shortcutHelpOpenSig, func(panel ui.Element) {
		if mods, key, ok := parseShortcut(a.settings.Shortcuts.ShortcutHelp); ok {
			panel.OverlayShortcut(mods, key, func() {
				a.shortcutHelpOpen = false
				a.notify()
			})
		}
		mod := "Ctrl"
		if runtime.GOOS == "darwin" {
			mod = "⌘"
		}
		ui.Text("快捷键速查").Style(style.FontWeight(style.Bold), style.FontSize(scaledNum(20)))
		ui.Text(fmt.Sprintf("显示当前系统与自定义绑定（Mod 对应 %s），点击条目可前往修改。", mod)).Style(
			style.FontSize(scaledNum(12)),
			style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
		)
		ui.SearchField(a.shortcutHelpQuerySig).
			Placeholder("搜索命令或快捷键…").
			OnChange(func() { a.shortcutHelpQuery = a.shortcutHelpQuerySig.Peek() }).
			Label("筛选速查快捷键").
			Style(style.Width(500), style.Height(scaledPx(32)), style.Margin(6, 0)).
			AutoFocus()
		ui.ScrollView().Style(style.Width(500), style.MinHeight(0), style.MaxHeight(360), style.Padding(0, 8, 8, 0)).Children(func() {
			ui.Dynamic(func() {
				_ = a.uiRev.Get()
				query := a.shortcutHelpQuerySig.Get()
				a.shortcutHelpQuery = query
				p := settingsColors(c.Theme().Dark)
				categories := []string{"文件操作", "查找与视图", "Markdown 格式", "导出"}
				matched := 0
				for _, cat := range categories {
					category := cat
					var items []int
					for i, item := range shortcutActions {
						if item.category != category {
							continue
						}
						if shortcutMatches(query, item.label, item.category, *a.settings.Shortcuts.binding(item.id)) {
							items = append(items, i)
						}
					}
					if len(items) == 0 {
						continue
					}
					matched += len(items)
					settingsGroup(p, category, func() {
						for _, idx := range items {
							item := shortcutActions[idx]
							actionID := item.id
							b := ui.ButtonBase().Key("help:"+actionID).Style(style.Width(style.Fill), style.Padding(8, 0), style.Gap(16), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label("速查：" + item.label)
							b.Children(func() {
								ui.Text(item.label).Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink), style.Grow(1), style.MinWidth(0))
								ui.Box().Style(style.Padding(3, 7), style.Radius(4), style.Background(p.fillStrong)).Children(func() {
									ui.Text(formatShortcutDisplay(*a.settings.Shortcuts.binding(actionID))).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(10)), style.TextColor(p.ink))
								})
							})
							b.OnClick(func() {
								a.shortcutHelpOpen = false
								a.settingsOn, a.settingsSection = true, "shortcuts"
								a.shortcutOpen, a.shortcutAction = true, actionID
								a.shortcutCandidate, a.shortcutStatus, a.shortcutRecording = "", "", false
								a.notify()
							})
						}
					})
				}
				// 固定编辑器内建快捷键（不参与自定义改键，仅作速查提示）。
				fixed := []struct{ label, binding string }{
					{"撤销", "Mod-z"},
					{"重做", "Mod-Shift-z"},
					{"在当前块后新建段落", "Mod-Enter"},
					{"列表缩进 / 表格下一格", "Tab"},
					{"工作区全文搜索", "Mod-Alt-s"},
				}
				var fixedHits []int
				for i, item := range fixed {
					if shortcutMatches(query, item.label, "编辑器内建", item.binding) {
						fixedHits = append(fixedHits, i)
					}
				}
				if len(fixedHits) > 0 {
					matched += len(fixedHits)
					settingsGroup(p, "编辑器内建", func() {
						for _, idx := range fixedHits {
							item := fixed[idx]
							ui.Row().Key("help-fixed:"+item.label).Style(style.Width(style.Fill), style.Padding(8, 0), style.Gap(16), style.Align(style.Center)).Children(func() {
								ui.Text(item.label).Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink), style.Grow(1), style.MinWidth(0))
								ui.Box().Style(style.Padding(3, 7), style.Radius(4), style.Background(p.fillStrong)).Children(func() {
									ui.Text(formatShortcutDisplay(item.binding)).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(10)), style.TextColor(p.muted))
								})
							})
						}
					})
				}
				if matched == 0 {
					ui.Text("没有匹配的快捷键").Style(style.FontSize(scaledNum(12)), style.TextColor(p.muted), style.Padding(12, 0))
				}
			})
		})
		ui.Row().Style(style.Width(500), style.Gap(8), style.Align(style.Center), style.Padding(8, 0, 0, 0)).Children(func() {
			ui.Dynamic(func() {
				p := settingsColors(c.Theme().Dark)
				settingsLink(p, "前往快捷键设置").OnClick(func() {
					a.shortcutHelpOpen = false
					a.settingsOn, a.settingsSection = true, "shortcuts"
					a.notify()
				})
				ui.Spacer()
				settingsFilled(p, "关闭").OnClick(func() {
					a.shortcutHelpOpen = false
					a.notify()
				})
			})
		})
	})
}

// viewShortcutDialog 是快捷键设置对话框：选择动作、录制组合键、校验冲突后应用。
func (a *nativeApp) viewShortcutDialog() {
	c := ui.Current()
	ui.Dialog(a.shortcutOpenSig, func(panel ui.Element) {
		ui.Dynamic(func() {
			_ = a.uiRev.Get()
			p := settingsColors(c.Theme().Dark)
			mod := "Ctrl"
			if runtime.GOOS == "darwin" {
				mod = "⌘"
			}
			ui.Text("快捷键设置").Style(style.Font(`"Newsreader", "Songti SC", "STSong", serif`), style.FontSize(scaledNum(26)))
			ui.Text(fmt.Sprintf("选择动作，然后录制组合键。Mod 在本机对应 %s。", mod)).Style(style.FontSize(scaledNum(12)), style.LineHeight(1.8), style.TextColor(p.muted))
			ui.Text("动作").Style(style.FontSize(scaledNum(12)), style.Margin(10, 0, 0, 0))
			settingsSelect(p, "动作", shortcutLabel(a.shortcutAction), 424, shortcutActionLabels, func(i int) {
				a.shortcutAction, a.shortcutCandidate, a.shortcutStatus, a.shortcutRecording = shortcutActions[i].id, "", "", false
				a.notify()
			})
			current := a.settings.Shortcuts.binding(a.shortcutAction)
			if current == nil {
				return
			}
			ui.Text("当前绑定："+*current).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(11)), style.TextColor(p.muted), style.Margin(6, 0))
			text := "点击录制组合键"
			if a.shortcutCandidate != "" {
				text = a.shortcutCandidate
			} else if a.shortcutRecording {
				text = "请按下组合键…"
			}
			accent := p.accent
			recBG := p.fillStrong
			if a.shortcutRecording || a.shortcutCandidate != "" {
				recBG = p.selected
			}
			var recorder ui.Element
			recorder = ui.ButtonBase().Style(style.Width(424), style.MinHeight(62), style.Radius(10), style.Background(recBG), style.Cursor(style.CursorPointer)).Label("录制组合键").Focusable().Ref(&recorder)
			recorder.Children(func() {
				ui.Text(text).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(13)), style.TextColor(p.ink))
			})
			recorder.OnClick(func() {
				a.shortcutRecording, a.shortcutCandidate, a.shortcutStatus = true, "", ""
				a.notify()
			})
			if a.shortcutRecording {
				recorder.AutoFocus()
				recorder.OnKey(func(ev ui.KeyEvent) bool {
					if ev.Key == ui.KeyEscape {
						return false
					}
					a.recordShortcut(recordedShortcut(ev.Mods, ev.Key))
					return true
				})
			}
			ui.Text("至少包含一个 Mod、Ctrl、Meta 或 Alt；Escape 返回。").Style(style.FontSize(scaledNum(12)), style.LineHeight(1.8), style.TextColor(p.muted))
			ui.Text(a.shortcutStatus).Style(style.FontSize(scaledNum(12)), style.TextColor(p.muted), style.MinHeight(24), style.Width(424))
			ui.Row().Style(style.Width(424), style.Gap(8), style.Justify(style.End), style.Padding(18, 0, 0, 0)).Children(func() {
				settingsFilled(p, "恢复默认").OnClick(func() {
					a.changeSettings(func(s *nativeSettings) { s.Shortcuts = defaultNativeShortcuts() })
					a.shortcutCandidate, a.shortcutRecording, a.shortcutStatus = "", false, "绑定已生效并保存。"
					a.notify()
				})
				applyAttrs := []style.Attr{style.Radius(10), style.Padding(7, 10), style.Background(accent)}
				if a.shortcutCandidate == "" {
					applyAttrs = append(applyAttrs, style.Opacity(.45))
				} else {
					applyAttrs = append(applyAttrs, style.Cursor(style.CursorPointer))
				}
				apply := ui.ButtonBase().Style(applyAttrs...).Label("应用绑定").Disabled(a.shortcutCandidate == "")
				apply.Children(func() {
					ui.Text("应用绑定").Style(style.FontSize(scaledNum(11)), style.TextColor(style.Palette.AccentText))
				})
				apply.OnClick(func() {
					if a.shortcutCandidate == "" {
						return
					}
					action, candidate := a.shortcutAction, a.shortcutCandidate
					a.changeSettings(func(s *nativeSettings) { *s.Shortcuts.binding(action) = candidate })
					a.shortcutCandidate, a.shortcutRecording, a.shortcutStatus = "", false, "绑定已生效并保存。"
					a.notify()
				})
				settingsFilled(p, "返回").OnClick(func() {
					a.shortcutOpen = false
					a.shortcutRecording = false
					a.notify()
				})
			})
		})
	})
}

// recordShortcut 校验一次录制到的组合键，可用时成为待应用的候选。
func (a *nativeApp) recordShortcut(raw string) {
	if raw == "" {
		return // 只按了修饰键，继续等待
	}
	a.shortcutCandidate = ""
	shortcut, problem := validateShortcut(raw)
	if problem != "" {
		a.shortcutStatus = problem
		a.notify()
		return
	}
	if other := shortcutConflict(a.settings.Shortcuts, a.shortcutAction, shortcut); other != "" {
		a.shortcutStatus = "与“" + shortcutLabel(other) + "”冲突，请录制其他组合键。"
		a.notify()
		return
	}
	a.shortcutCandidate, a.shortcutRecording, a.shortcutStatus = shortcut, false, "组合键可用，点击应用绑定。"
	a.notify()
}
