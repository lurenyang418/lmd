package desktop

import (
	"strconv"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/nativeeditor"
)

// settingsPalette 用三档文字和填充层次组织设置页，分类图标保留独立的低饱和色。
type settingsPalette struct {
	paper, fill, fillStrong, ink, muted, faint, accent, selected, quoteRule style.Color
	iconTiles                                                               [5]style.Color
}

var (
	settingsPaletteOnce  sync.Once
	settingsLightPalette settingsPalette
	settingsDarkPalette  settingsPalette
)

func buildSettingsPalette(dark bool) settingsPalette {
	t := nativeTheme(dark)
	p := settingsPalette{
		paper: t.Background, fill: t.Surface, fillStrong: t.SurfacePressed,
		ink: t.Text, muted: t.TextMuted, faint: t.TextMuted.Alpha(.75),
		accent: t.Accent, selected: t.Accent.Alpha(.15).Over(t.Surface),
		quoteRule: nativeeditor.QuoteRule(t),
		iconTiles: [5]style.Color{style.Hex("#ad735c"), style.Hex("#8f7a65"), style.Hex("#8a7887"), style.Hex("#7c886a"), style.Hex("#73818a")},
	}
	if dark {
		p.iconTiles = [5]style.Color{style.Hex("#996a54"), style.Hex("#7c6b5a"), style.Hex("#776975"), style.Hex("#6e795e"), style.Hex("#65757d")}
	}
	return p
}

// settingsColors 返回缓存好的浅色或深色设置调色板，避免每帧重复构造主题。
func settingsColors(dark bool) settingsPalette {
	settingsPaletteOnce.Do(func() {
		settingsLightPalette = buildSettingsPalette(false)
		settingsDarkPalette = buildSettingsPalette(true)
	})
	if dark {
		return settingsDarkPalette
	}
	return settingsLightPalette
}

var settingsTabs = []struct{ id, label, icon string }{
	{"editor", "编辑器", "square-pen"},
	{"export", "导出", "download"},
	{"integrations", "集成", "plug"},
	{"shortcuts", "快捷键", "command"},
	{"general", "通用", "sliders-horizontal"},
}

func (a *nativeApp) closeSettings() {
	a.settingsOn, a.shortcutOpen, a.exportOpen, a.customThemeOpen, a.confirmClear = false, false, false, false, ""
	a.persistSettings()
	a.notify()
}

func settingsSectionIndex(id string) int {
	for i, tab := range settingsTabs {
		if tab.id == id {
			return i
		}
	}
	return 0
}

// viewSettings 是全窗口的设置页：左侧玻璃侧栏切换分类，右侧是该分类的选项。
func (a *nativeApp) viewSettings() {
	c := ui.Current()
	ui.Shortcut(0, ui.KeyEscape, func() {
		if !a.shortcutOpen && !a.updateOpen && !a.exportOpen && !a.customThemeOpen {
			a.closeSettings()
		}
	})
	winSize := c.Size()
	isNarrow := ui.NewMemo(func() bool { return winSize.Get().Width < 700 })
	isCompact := ui.NewMemo(func() bool { return winSize.Get().Width < 540 })

	page := ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Padding(8),
		style.Gap(8),
		style.Dynamic(func() style.Attr {
			p := settingsColors(c.Theme().Dark)
			dir := style.Horizontal
			if isCompact.Get() {
				dir = style.Vertical
			}
			return style.Of(style.Direction(dir), style.Background(p.paper), style.TextColor(p.ink))
		}),
	)
	page.Children(func() {
		a.viewSettingsSidebar(isNarrow, isCompact)
		barSig := c.TitleBar()
		main := ui.Column().Style(
			style.Grow(1),
			style.MinWidth(0),
			style.MinHeight(0),
			style.Dynamic(func() style.Attr {
				bar := barSig.Get()
				if isCompact.Get() {
					top := float32(18)
					if bar.Right > 0 {
						top = max(top, bar.Height)
					}
					return style.Padding(top, 10, 10, 10)
				}
				if isNarrow.Get() {
					top := float32(24)
					if bar.Right > 0 {
						top = max(top, bar.Height)
					}
					return style.Padding(top, 18, 16, 18)
				}
				top := float32(30)
				if bar.Right > 0 {
					top = max(top, bar.Height)
				}
				return style.Of(style.Padding(top, 30, 20, 30), style.Height(style.Fill))
			}),
		)
		main.Children(func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Margin(0, 0, 18, 0)).DragWindow().Children(func() {
				ui.Text(func() string {
					return settingsTabs[settingsSectionIndex(a.settingsSecSig.Get())].label
				}).Style(style.FontSize(scaledNum(28)), style.FontWeight(600), style.LetterSpacing(-.8), style.Grow(1), style.MinWidth(0))
				b := ui.ButtonBase().Style(
					style.Width(26),
					style.Height(26),
					style.Radius(4),
					style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).faint }),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(style.Palette.Surface)),
				).Label("关闭设置")
				b.Children(func() { ui.Icon(nativeIcons["x"]).Style(style.Width(18), style.Height(18)) })
				b.OnClick(func() {
					a.closeSettings()
				})
			})
			// 滚动区向右伸进外边距，让滚动条贴着页面右侧，不压在按钮和卡片边缘上。
			ui.ScrollView().Style(
				style.Grow(1),
				style.MinHeight(0),
				style.Dynamic(func() style.Attr {
					inset := float32(14)
					if isCompact.Get() {
						inset = 8
					}
					return style.Of(style.Margin(0, -inset, 0, 0), style.Padding(0, inset, 20, 0))
				}),
			).Children(func() {
				ui.DynamicOn(func() string {
					return settingsTabs[settingsSectionIndex(a.settingsSecSig.Get())].id
				}, func(secID string) {
					if secID == "editor" {
						a.viewSettingsEditor()
						return
					}
					if secID == "integrations" {
						a.viewSettingsIntegrations()
						return
					}
					if secID == "shortcuts" {
						a.viewSettingsShortcuts()
						return
					}
					ui.Dynamic(func() {
						_ = a.uiRev.Get()
						p := settingsColors(c.Theme().Dark)
						switch secID {
						case "export":
							a.viewSettingsExport(p)
						case "general":
							a.viewSettingsGeneral(p)
						}
					})
				})
			})
			ui.Row().Style(style.Padding(14, 0, 0, 0), style.Margin(6, 0, 0, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Icon(nativeIcons["check"]).Style(
					style.Width(scaledPx(13)),
					style.Height(scaledPx(13)),
					style.NoShrink(true),
					style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
				)
				ui.Text(func() string {
					_ = a.uiRev.Get()
					if a.settingsStatus != "" {
						return a.settingsStatus
					}
					return "调整即时生效"
				}).Style(
					style.FontSize(scaledNum(11)),
					style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
					style.Margin(0, 0, 0, -6),
				)
				ui.Spacer()
				ui.Dynamic(func() {
					p := settingsColors(c.Theme().Dark)
					settingsLink(p, "恢复默认设置").OnClick(func() {
						shortcuts := a.settings.Shortcuts
						a.changeSettings(func(s *nativeSettings) { *s = defaultNativeSettings(); s.Shortcuts = shortcuts })
						a.settingsStatus = "调整即时生效"
						a.notify()
					})
				})
			})
		})
	})
	a.viewShortcutDialog()
}

func (a *nativeApp) viewSettingsSidebar(isNarrow, isCompact *ui.Memo[bool]) {
	c := ui.Current()
	winSize := c.Size()
	barSig := c.TitleBar()
	side := nativeGlass().Style(
		style.Gap(0),
		style.NoShrink(true),
		style.Dynamic(func() style.Attr {
			compact := isCompact.Get()
			narrow := isNarrow.Get()
			width := winSize.Get().Width
			barLeft := barSig.Get().Left
			if compact {
				return style.Of(style.Width(style.Fill), style.Radius(10), style.Padding(8))
			}
			w := sidebarWidth(a.sidebarWidthSig.Get(), width) - 16
			if narrow {
				if barLeft > 0 {
					return style.Of(style.Width(w), style.Height(style.Fill), style.Padding(48, 10, 16, 10))
				}
				return style.Of(style.Width(w), style.Height(style.Fill), style.Padding(20, 10, 16, 10))
			}
			if barLeft > 0 {
				return style.Of(style.Width(w), style.Height(style.Fill), style.Padding(48, 14, 18, 14))
			}
			return style.Of(style.Width(w), style.Height(style.Fill), style.Padding(24, 14, 18, 14))
		}),
	).Label("设置导航").Ref(&a.settingsSidebarEl)

	side.Children(func() {
		ui.Column().Style(
			style.Dynamic(func() style.Attr {
				if isCompact.Get() {
					return style.Of(style.Direction(style.Horizontal), style.Gap(3))
				}
				return style.Of(style.Direction(style.Vertical), style.Gap(6))
			}),
		).Label("设置分类").Children(func() {
			ui.Dynamic(func() {
				p := settingsColors(c.Theme().Dark)
				compact := isCompact.Get()
				section := settingsSectionIndex(a.settingsSecSig.Get())
				for i, tab := range settingsTabs {
					idx := i
					id := tab.id
					itemAttrs := []style.Attr{style.MinWidth(0)}
					if compact {
						itemAttrs = append(itemAttrs, style.Grow(1), style.Basis(0))
					} else {
						itemAttrs = append(itemAttrs, style.Width(style.Fill))
					}
					ui.Box().Key("settings:" + id).Style(itemAttrs...).Children(func() {
						selected := idx == section
						ink, weight := p.muted, 500
						btnAttrs := []style.Attr{
							style.Width(style.Fill),
							style.Height(scaledPx(42)),
							style.Radius(10),
							style.Cursor(style.CursorPointer),
						}
						if compact {
							btnAttrs = append(btnAttrs, style.Justify(style.Center), style.Padding(0, 4), style.Gap(5))
						} else {
							btnAttrs = append(btnAttrs, style.Justify(style.Start), style.Padding(0, 12), style.Gap(12))
						}
						if selected {
							ink, weight = p.ink, 600
							btnAttrs = append(btnAttrs, style.Background(p.selected))
						} else {
							btnAttrs = append(btnAttrs, style.Hover(style.Background(p.fill)))
						}
						b := ui.ButtonBase().Style(btnAttrs...).Label(tab.label)
						b.Children(func() {
							ui.Box().Style(style.Width(scaledPx(26)), style.Height(scaledPx(26)), style.NoShrink(true), style.Radius(7), style.Background(p.iconTiles[idx]), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
								ui.Icon(nativeIcons[tab.icon]).Style(style.Width(scaledPx(16)), style.Height(scaledPx(16)), style.TextColor(style.Hex("#ffffff")))
							})
							ui.Text(tab.label).Style(style.FontSize(scaledNum(13)), style.FontWeight(style.Weight(weight)), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
						})
						b.OnClick(func() {
							a.settingsSection, a.confirmClear = id, ""
							a.notify()
						})
					})
				}
			})
		})
		ui.Show(func() bool { return !isCompact.Get() }, func() {
			ui.Spacer()
			back := ui.ButtonBase().Style(style.Margin(12, 0, 0, 0), style.Padding(8, 0, 0, 0), style.Gap(7), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label("返回书写")
			back.Children(func() {
				ui.Box().Style(style.Padding(3, 6), style.Radius(4), style.Background(func() style.Color { return settingsColors(c.Theme().Dark).fillStrong })).Children(func() {
					ui.Text("Esc").Style(style.FontSize(scaledNum(10)), style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).ink }))
				})
				ui.Text("返回书写").Style(style.FontSize(scaledNum(11)), style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }))
			})
			back.OnClick(func() {
				a.closeSettings()
			})
		})
	})
}

// settingsGroup 用填充色聚合带小标题的一组选项。
func settingsGroup(p settingsPalette, title string, rows func()) {
	ui.Column().Style(style.Width(style.Fill), style.Margin(0, 0, 18, 0)).Children(func() {
		ui.Text(title).Style(style.FontSize(scaledNum(11)), style.FontWeight(600), style.LetterSpacing(1), style.TextColor(p.muted), style.Margin(0, 0, 9, 0))
		ui.Column().Style(style.Width(style.Fill), style.Background(p.fill), style.Radius(10), style.Padding(0, 16)).Children(rows)
	})
}

// settingsRow 是一行选项：左边名称与说明，右边控件，行间靠留白区分。
func settingsRow(p settingsPalette, label, description string, control func()) {
	row := ui.Row().Style(style.Width(style.Fill), style.MinHeight(57), style.Padding(9, 0), style.Gap(16), style.Align(style.Center))
	row.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text(label).Style(style.FontSize(scaledNum(13)), style.FontWeight(500), style.TextColor(p.ink))
			if description != "" {
				ui.Text(description).Style(style.FontSize(scaledNum(11)), style.LineHeight(1.4), style.TextColor(p.muted))
			}
		})
		control()
	})
}

// settingsSelect 是下拉选择：外观是一枚带箭头的按钮，点开后用系统菜单选值。
func settingsSelect(p settingsPalette, label, current string, width float32, options []string, pick func(i int)) {
	b := ui.ButtonBase().Style(style.Width(scaledPx(width)), style.Height(scaledPx(30)), style.NoShrink(true), style.Radius(10), style.Background(p.fillStrong), style.Padding(0, 9, 0, 10), style.Gap(6), style.Cursor(style.CursorPointer)).Label("选择" + label)
	b.Children(func() {
		ui.Text(current).Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
		ui.Icon(nativeIcons["chevron-down"]).Style(style.Width(scaledPx(14)), style.Height(scaledPx(14)), style.NoShrink(true), style.TextColor(p.muted))
	})
	b.Menu(func(m *ui.Menu) {
		for i, option := range options {
			idx := i
			m.Item(option).OnClick(func() {
				pick(idx)
			})
		}
	})
}

// settingsSegmented 是分段选择。theme 为 true 时用外观页较大的样式。
func settingsSegmented(p settingsPalette, labels []string, selected int, theme bool, pick func(i int)) {
	gap := float32(2)
	if theme {
		gap = 3
	}
	ui.Row().Style(style.NoShrink(true), style.Padding(3), style.Gap(gap), style.Radius(10), style.Background(p.fillStrong)).Children(func() {
		for i, label := range labels {
			idx := i
			attrs := []style.Attr{style.Radius(10), style.Cursor(style.CursorPointer)}
			size := float32(11)
			if theme {
				attrs = append(attrs, style.Padding(8, 16))
				size = 12
			} else {
				attrs = append(attrs, style.Padding(5, 10))
			}
			color, weight := p.ink, 400
			if idx == selected {
				color = p.ink
				if !theme {
					weight = 500
				}
				attrs = append(attrs, style.Background(p.selected))
			}
			b := ui.ButtonBase().Style(attrs...).Label(label)
			b.Children(func() {
				ui.Text(label).Style(style.FontSize(scaledNum(size)), style.FontWeight(style.Weight(weight)), style.TextColor(color), style.SingleLine(true))
			})
			b.OnClick(func() {
				pick(idx)
			})
		}
	})
}

// settingsToggle 是 34×20 的胶囊开关。
func settingsToggle(p settingsPalette, label string, on bool, toggle func(bool)) {
	sig := ui.NewSignal(on)
	track, left := p.fillStrong, float32(3)
	if on {
		track, left = p.accent, 17
	}
	b := ui.SwitchBase(sig).Style(
		style.Width(34),
		style.Height(20),
		style.NoShrink(true),
		style.Radius(10),
		style.Cursor(style.CursorPointer),
		style.Background(track),
		ui.Animate(uiColorTransition),
	).Label("切换" + label)
	b.OnChange(func() {
		toggle(sig.Peek())
	})
	b.Children(func() {
		ui.Box().Style(
			style.Position(style.Absolute),
			style.Left(left),
			style.Top(3),
			style.Width(14),
			style.Height(14),
			style.Radius(7),
			style.Background(style.Hex("#ffffff")),
			style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: style.Hex("#54443222")}),
		)
	})
}

// settingsLink 是强调色的文字按钮。
func settingsLink(p settingsPalette, label string) ui.Element {
	b := ui.ButtonBase().Style(style.Radius(3), style.Padding(2, 2), style.Cursor(style.CursorPointer)).Label(label)
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(scaledNum(11)), style.TextColor(p.accent), style.SingleLine(true))
	})
	return b
}

// settingsIconSegmented 是图标分段选择，减少文字占位，悬停显示选项说明。
func settingsIconSegmented(p settingsPalette, icons, labels []string, selected int, pick func(i int)) {
	ui.Row().Style(style.NoShrink(true), style.Padding(3), style.Gap(2), style.Radius(10), style.Background(p.fillStrong)).Children(func() {
		for i, label := range labels {
			idx := i
			color := p.muted
			attrs := []style.Attr{
				style.Width(scaledPx(32)),
				style.Height(scaledPx(26)),
				style.Radius(8),
				style.Cursor(style.CursorPointer),
			}
			if idx == selected {
				color = p.ink
				attrs = append(attrs, style.Background(p.selected))
			} else {
				attrs = append(attrs, style.Hover(style.Background(p.fill)))
			}
			b := ui.ButtonBase().Style(attrs...).Label(label).Tooltip(label)
			b.Children(func() {
				ui.Icon(nativeIcons[icons[idx]]).Style(style.Width(scaledPx(14)), style.Height(scaledPx(14)), style.TextColor(color))
			})
			b.OnClick(func() {
				pick(idx)
			})
		}
	})
}

// settingsIconFilled 是填充色图标按钮，用于清理与编辑等动作。
func settingsIconFilled(p settingsPalette, icon, label, tip string) ui.Element {
	b := ui.ButtonBase().Style(
		style.Width(scaledPx(30)),
		style.Height(scaledPx(30)),
		style.NoShrink(true),
		style.Radius(10),
		style.Background(p.fillStrong),
		style.TextColor(p.muted),
		style.Cursor(style.CursorPointer),
		ui.Animate(uiColorTransition),
		style.Hover(style.Background(p.fill), style.TextColor(p.ink)),
	).Label(label).Tooltip(tip)
	b.Children(func() {
		ui.Icon(nativeIcons[icon]).Style(style.Width(scaledPx(15)), style.Height(scaledPx(15)))
	})
	return b
}

// settingsFilled 是填充色的小按钮，用于清理与自定义快捷键。
func settingsFilled(p settingsPalette, label string) ui.Element {
	b := ui.ButtonBase().Style(
		style.NoShrink(true),
		style.Radius(10),
		style.Padding(7, 10),
		style.Background(p.fillStrong),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(p.fill)),
	).Label(label)
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(scaledNum(11)), style.TextColor(p.ink), style.SingleLine(true))
	})
	return b
}

var (
	settingsFontIDs          = []string{"newsreader", "serif", "sans", "mono"}
	settingsFontLabels       = []string{"Newsreader", "系统衬线", "系统无衬线", "等宽"}
	settingsWidthIDs         = []string{"narrow", "comfort", "wide"}
	settingsWidthLabels      = []string{"窄", "舒适", "宽"}
	settingsThemeIDs         = []string{"light", "dark", "system"}
	settingsThemeLabels      = []string{"浅色", "深色", "跟随系统"}
	settingsLineHeightValues = make([]float32, 19)
	settingsLineHeightLabels = make([]string, 19)
	shortcutActionLabels     = make([]string, len(shortcutActions))
)

func init() {
	for i := range settingsLineHeightValues {
		v := float32(130+i*5) / 100
		settingsLineHeightValues[i] = v
		settingsLineHeightLabels[i] = strconv.FormatFloat(float64(v), 'f', -1, 32)
	}
	for i, item := range shortcutActions {
		shortcutActionLabels[i] = item.label
	}
}

func indexOf(list []string, value string) int {
	for i, item := range list {
		if item == value {
			return i
		}
	}
	return 0
}

func (a *nativeApp) viewSettingsEditor() {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Margin(0, 0, 18, 0)).Children(func() {
		ui.Text("排版与布局").Style(
			style.FontSize(scaledNum(11)),
			style.FontWeight(600),
			style.LetterSpacing(1),
			style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
			style.Margin(0, 0, 9, 0),
		)
		ui.Column().Style(
			style.Width(style.Fill),
			style.Background(func() style.Color { return settingsColors(c.Theme().Dark).fill }),
			style.Radius(10),
			style.Padding(0, 16),
		).Children(func() {
			// 正文字体使用可搜索组合框，保持稳定挂载，避免输入筛选时因界面刷新失焦。
			ui.Row().Style(style.Width(style.Fill), style.MinHeight(57), style.Padding(9, 0), style.Gap(16), style.Align(style.Center)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					ui.Text("正文字体").Style(
						style.FontSize(scaledNum(13)),
						style.FontWeight(500),
						style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).ink }),
					)
				})
				ui.Box().Style(
					style.Width(scaledPx(200)),
					style.Height(scaledPx(30)),
					style.NoShrink(true),
					style.Position(style.Relative),
				).Children(func() {
					cb := ui.Combobox(a.fontLabelSig, a.fontOptionsSig.Get)
					cb.Placeholder("搜索或选择字体…").OnChange(func() {
						a.pickEditorFont(a.fontLabelSig.Peek())
					})
					cb.Style(
						style.Width(style.Fill),
						style.Height(style.Fill),
						style.Radius(10),
						style.BorderWidth(0),
						style.Padding(0, 26, 0, 10),
						style.FontSize(scaledNum(12)),
						style.Dynamic(func() style.Attr {
							p := settingsColors(c.Theme().Dark)
							return style.Of(style.Background(p.fillStrong), style.TextColor(p.ink))
						}),
					).Label("选择正文字体")
					ui.Box().Style(
						style.Position(style.Absolute),
						style.Right(9),
						style.Top(0),
						style.Height(style.Fill),
						style.Align(style.Center),
						style.Justify(style.Center),
					).PassThrough(true).Children(func() {
						ui.Icon(nativeIcons["chevron-down"]).Style(
							style.Width(scaledPx(14)),
							style.Height(scaledPx(14)),
							style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
						)
					})
				})
			})
			ui.Dynamic(func() {
				_ = a.uiRev.Get()
				p := settingsColors(c.Theme().Dark)
				settingsRow(p, "字号", "", func() {
					ui.Row().Style(style.NoShrink(true), style.Height(scaledPx(30)), style.Padding(0, 6), style.Gap(3), style.Align(style.Center), style.Radius(10), style.Background(p.fillStrong)).Children(func() {
						step := func(label, sign string, delta float32, disabled bool) {
							attrs := []style.Attr{style.Width(scaledPx(23)), style.Height(scaledPx(26)), style.Radius(10)}
							if disabled {
								attrs = append(attrs, style.Opacity(.45))
							} else {
								attrs = append(attrs, style.Cursor(style.CursorPointer))
							}
							b := ui.ButtonBase().Style(attrs...).Label(label).Disabled(disabled)
							b.Children(func() {
								ui.Text(sign).Style(style.FontSize(scaledNum(16)), style.TextColor(p.ink))
							})
							b.OnClick(func() {
								a.setFont(a.settings.FontSize + delta)
							})
						}
						step("减小字号", "−", -1, a.settings.FontSize <= 12)
						ui.Text(strconv.Itoa(int(a.settings.FontSize))).Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink), style.Width(scaledPx(25)), style.TextAlign(style.End)).Label("字号")
						ui.Text("px").Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink), style.Margin(0, 7, 0, 0))
						step("增大字号", "+", 1, a.settings.FontSize >= 28)
					})
				})
				settingsRow(p, "行高", "", func() {
					current := ""
					for i, v := range settingsLineHeightValues {
						if v == a.settings.LineHeight {
							current = settingsLineHeightLabels[i]
							break
						}
					}
					if current == "" {
						current = strconv.FormatFloat(float64(a.settings.LineHeight), 'f', -1, 32)
					}
					settingsSelect(p, "行高", current, 105, settingsLineHeightLabels, func(i int) {
						a.changeSettings(func(s *nativeSettings) { s.LineHeight = settingsLineHeightValues[i] })
					})
				})
				settingsRow(p, "阅读宽度", "", func() {
					settingsSegmented(p, settingsWidthLabels, indexOf(settingsWidthIDs, a.settings.ReadingWidth), false, func(i int) {
						a.changeSettings(func(s *nativeSettings) { s.ReadingWidth = settingsWidthIDs[i] })
					})
				})
			})
		})
	})
	ui.Dynamic(func() {
		_ = a.uiRev.Get()
		p := settingsColors(c.Theme().Dark)
		settingsGroup(p, "书写与保存", func() {
			settingsRow(p, "自动保存", "停止输入两秒后保存已有路径的文档。", func() {
				settingsToggle(p, "自动保存", a.settings.AutoSave, func(on bool) {
					a.changeSettings(func(s *nativeSettings) { s.AutoSave = on })
				})
			})
		})
	})
}

func (a *nativeApp) viewSettingsIntegrations() {
	a.viewSettingsImageHost()
	a.viewSettingsAI()
}

func settingsInputRow(label, desc, placeholder string, sig *ui.Signal[string], password bool, onEdit func(string)) {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(54), style.Padding(8, 0), style.Gap(16), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Text(label).Style(
				style.FontSize(scaledNum(13)),
				style.FontWeight(500),
				style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).ink }),
			)
			if desc != "" {
				ui.Text(desc).Style(
					style.FontSize(scaledNum(11)),
					style.LineHeight(1.4),
					style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
				)
			}
		})
		if !password {
			ui.TextInput(sig).
				Placeholder(placeholder).
				OnChange(func() {
					onEdit(sig.Peek())
				}).
				Label(label).
				Style(
					style.Width(scaledPx(260)),
					style.Height(scaledPx(30)),
					style.NoShrink(true),
					style.Radius(10),
					style.BorderWidth(0),
					style.Padding(0, 10),
					style.FontSize(scaledNum(12)),
					style.Dynamic(func() style.Attr {
						p := settingsColors(c.Theme().Dark)
						return style.Of(style.Background(p.fillStrong), style.TextColor(p.ink))
					}),
				)
			return
		}
		// 密文输入框与显隐按钮放在同一底色行内横向排布，避免长文本与小眼睛重叠。
		showSecret := ui.NewSignal(false)
		ui.Row().Style(
			style.Width(scaledPx(260)),
			style.Height(scaledPx(30)),
			style.NoShrink(true),
			style.Radius(10),
			style.Padding(0, 3, 0, 0),
			style.Gap(2),
			style.Align(style.Center),
			style.Dynamic(func() style.Attr {
				return style.Background(settingsColors(c.Theme().Dark).fillStrong)
			}),
		).Children(func() {
			ui.TextInput(sig).
				Placeholder(placeholder).
				Password(func() bool { return !showSecret.Get() }).
				OnChange(func() {
					onEdit(sig.Peek())
				}).
				Label(label).
				Style(
					style.Grow(1),
					style.MinWidth(0),
					style.Height(style.Fill),
					style.Background(style.Transparent),
					style.BorderWidth(0),
					style.Padding(0, 4, 0, 10),
					style.FontSize(scaledNum(12)),
					style.Dynamic(func() style.Attr {
						return style.TextColor(settingsColors(c.Theme().Dark).ink)
					}),
				)
			ui.Dynamic(func() {
				visible := showSecret.Get()
				iconName, tip := "eye", "显示密钥"
				if visible {
					iconName, tip = "eye-off", "隐藏密钥"
				}
				btn := ui.ButtonBase().Style(
					style.Width(scaledPx(24)),
					style.Height(scaledPx(24)),
					style.NoShrink(true),
					style.Radius(7),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(style.Palette.Surface)),
				).Label(tip).Tooltip(tip)
				btn.Children(func() {
					ui.Icon(nativeIcons[iconName]).Style(style.Width(scaledPx(14)), style.Height(scaledPx(14)))
				})
				btn.OnClick(func() {
					showSecret.Set(!visible)
				})
			})
		})
	})
}

func (a *nativeApp) viewSettingsImageHost() {
	c := ui.Current()
	s3InputRow := settingsInputRow

	ui.Column().Style(style.Width(style.Fill), style.Margin(0, 0, 22, 0)).Children(func() {
		ui.Text("图床上传").Style(
			style.FontSize(scaledNum(11)),
			style.FontWeight(600),
			style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
			style.Margin(0, 0, 8, 2),
		)
		ui.Column().Style(
			style.Width(style.Fill),
			style.Background(func() style.Color { return settingsColors(c.Theme().Dark).fill }),
			style.Radius(10),
			style.Padding(0, 16),
		).Children(func() {
			ui.Dynamic(func() {
				_ = a.uiRev.Get()
				p := settingsColors(c.Theme().Dark)
				settingsRow(p, "上传图片到 S3 图床", "拖放、粘贴或插入图片时先上传至 S3 兼容存储并插入 URL。", func() {
					settingsToggle(p, "上传图片到 S3 图床", a.settings.ImageHost.Enabled, func(on bool) {
						a.s3TestStatus = ""
						a.changeSettings(func(s *nativeSettings) { s.ImageHost.Enabled = on })
					})
				})
			})
			ui.Show(a.s3EnabledSig.Get, func() {
				s3InputRow("Endpoint", "支持 AWS S3、Cloudflare R2、OSS、COS、MinIO 等。", "https://...", a.s3EndpointSig, false, func(v string) {
					a.s3TestStatus = ""
					a.changeSettings(func(s *nativeSettings) { s.ImageHost.Endpoint = v })
				})
				s3InputRow("Bucket", "", "存储桶名称", a.s3BucketSig, false, func(v string) {
					a.s3TestStatus = ""
					a.changeSettings(func(s *nativeSettings) { s.ImageHost.Bucket = v })
				})
				s3InputRow("Region", "R2 等服务可保持 auto。", "auto", a.s3RegionSig, false, func(v string) {
					a.s3TestStatus = ""
					a.changeSettings(func(s *nativeSettings) { s.ImageHost.Region = v })
				})
				s3InputRow("Access Key ID", "", "访问密钥 ID", a.s3AccessKeySig, false, func(v string) {
					a.s3TestStatus = ""
					a.changeSettings(func(s *nativeSettings) { s.ImageHost.AccessKeyID = v })
				})
				s3InputRow("Secret Access Key", "仅保存在本机 0600 权限文件中。", "访问密钥 Secret", a.s3SecretKeySig, true, func(v string) {
					a.s3TestStatus = ""
					a.changeSettings(func(s *nativeSettings) { s.ImageHost.SecretAccessKey = v })
				})
				s3InputRow("访问域名（Public URL）", "选填，用于拼接公开访问或 CDN 链接。", "https://img.example.com", a.s3PublicURLSig, false, func(v string) {
					a.changeSettings(func(s *nativeSettings) { s.ImageHost.PublicURL = v })
				})
				s3InputRow("路径前缀", "选填，支持 {year}、{month}、{day} 占位符。", "images/{year}/{month}", a.s3PathPrefixSig, false, func(v string) {
					a.changeSettings(func(s *nativeSettings) { s.ImageHost.PathPrefix = v })
				})
				ui.Dynamic(func() {
					_ = a.uiRev.Get()
					p := settingsColors(c.Theme().Dark)
					settingsRow(p, "Path-Style 路径模式", "自建 MinIO 等不支持子域名桶访问时开启。", func() {
						settingsToggle(p, "Path-Style 路径模式", a.settings.ImageHost.ForcePathStyle, func(on bool) {
							a.s3TestStatus = ""
							a.changeSettings(func(s *nativeSettings) { s.ImageHost.ForcePathStyle = on })
						})
					})
					settingsRow(p, "上传失败时回退到本地", "断网或上传失败时自动保存到本地 assets 目录。", func() {
						settingsToggle(p, "上传失败时回退到本地", !a.settings.ImageHost.DisableFallbackLocal, func(on bool) {
							a.changeSettings(func(s *nativeSettings) { s.ImageHost.DisableFallbackLocal = !on })
						})
					})
					ui.Row().Style(style.Width(style.Fill), style.MinHeight(48), style.Padding(8, 0, 12, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
						btn := settingsFilled(p, "测试连接")
						if a.s3TestBusy {
							btn.Disabled(true).Style(style.Opacity(.5), style.Cursor(style.CursorDefault))
						} else {
							btn.OnClick(func() {
								a.testS3Connection()
							})
						}
						if a.s3TestStatus != "" {
							ui.Text(a.s3TestStatus).Style(style.FontSize(scaledNum(11)), style.LineHeight(1.4), style.TextColor(p.muted), style.Grow(1), style.MinWidth(0))
						}
					})
				})
			})
		})
	})
}

func (a *nativeApp) viewSettingsAI() {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Margin(0, 0, 22, 0)).Children(func() {
		ui.Text("AI 助手").Style(
			style.FontSize(scaledNum(11)),
			style.FontWeight(600),
			style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
			style.Margin(0, 0, 8, 2),
		)
		ui.Column().Style(
			style.Width(style.Fill),
			style.Background(func() style.Color { return settingsColors(c.Theme().Dark).fill }),
			style.Radius(10),
			style.Padding(0, 16),
		).Children(func() {
			ui.Dynamic(func() {
				_ = a.uiRev.Get()
				p := settingsColors(c.Theme().Dark)
				settingsRow(p, "启用 AI 写作助手", "选中文字时浮出改写入口，空行输入 / 可调用 AI 生成内容。", func() {
					settingsToggle(p, "启用 AI 写作助手", a.settings.AI.Enabled, func(on bool) {
						a.aiTestStatus = ""
						a.changeSettings(func(s *nativeSettings) { s.AI.Enabled = on })
					})
				})
			})
			ui.Show(a.aiEnabledSig.Get, func() {
				settingsInputRow("Base URL", "支持 OpenAI、DeepSeek、通义、OpenRouter 及本机 Ollama。", "https://api.openai.com/v1", a.aiBaseURLSig, false, func(v string) {
					a.aiTestStatus = ""
					a.changeSettings(func(s *nativeSettings) { s.AI.BaseURL = v })
				})
				settingsInputRow("API Key", "仅保存在本机 0600 权限文件中，本机 Ollama 可留空。", "sk-...", a.aiAPIKeySig, true, func(v string) {
					a.aiTestStatus = ""
					a.changeSettings(func(s *nativeSettings) { s.AI.APIKey = v })
				})
				// Model 支持直接输入，也可点击右侧刷新按钮拉取远端 /models 列表后搜索选择。
				ui.Row().Style(style.Width(style.Fill), style.MinHeight(54), style.Padding(8, 0), style.Gap(16), style.Align(style.Center)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
						ui.Text("Model").Style(
							style.FontSize(scaledNum(13)),
							style.FontWeight(500),
							style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).ink }),
						)
						ui.Text("可直接输入模型名，或点击右侧按钮拉取远端列表。").Style(
							style.FontSize(scaledNum(11)),
							style.LineHeight(1.4),
							style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
						)
					})
					ui.Row().Style(style.Width(scaledPx(260)), style.NoShrink(true), style.Gap(6), style.Align(style.Center)).Children(func() {
						ui.Box().Style(
							style.Grow(1),
							style.MinWidth(0),
							style.Height(scaledPx(30)),
							style.Position(style.Relative),
						).Children(func() {
							cb := ui.Combobox(a.aiModelSig, a.aiModelsSig.Get)
							cb.Placeholder("输入或选择模型…").OnChange(func() {
								a.aiTestStatus = ""
								a.changeSettings(func(s *nativeSettings) { s.AI.Model = a.aiModelSig.Peek() })
							})
							cb.Style(
								style.Width(style.Fill),
								style.Height(style.Fill),
								style.Radius(10),
								style.BorderWidth(0),
								style.Padding(0, 26, 0, 10),
								style.FontSize(scaledNum(12)),
								style.Dynamic(func() style.Attr {
									p := settingsColors(c.Theme().Dark)
									return style.Of(style.Background(p.fillStrong), style.TextColor(p.ink))
								}),
							).Label("选择或输入模型")
							ui.Box().Style(
								style.Position(style.Absolute),
								style.Right(8),
								style.Top(0),
								style.Height(style.Fill),
								style.Align(style.Center),
								style.Justify(style.Center),
							).PassThrough(true).Children(func() {
								ui.Icon(nativeIcons["chevron-down"]).Style(
									style.Width(scaledPx(14)),
									style.Height(scaledPx(14)),
									style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
								)
							})
						})
						ui.Dynamic(func() {
							_ = a.uiRev.Get()
							p := settingsColors(c.Theme().Dark)
							btn := settingsIconFilled(p, "refresh-cw", "拉取模型列表", "拉取远端模型列表")
							if a.aiModelsBusy {
								btn.Disabled(true).Style(style.Opacity(.45), style.Cursor(style.CursorDefault))
							} else {
								btn.OnClick(func() {
									a.fetchAIModels()
								})
							}
						})
					})
				})
				ui.Dynamic(func() {
					_ = a.uiRev.Get()
					p := settingsColors(c.Theme().Dark)
					ui.Row().Style(style.Width(style.Fill), style.MinHeight(48), style.Padding(8, 0, 12, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
						btn := settingsFilled(p, "测试连接")
						if a.aiTestBusy {
							btn.Disabled(true).Style(style.Opacity(.5), style.Cursor(style.CursorDefault))
						} else {
							btn.OnClick(func() {
								a.testAIConnection()
							})
						}
						if a.aiTestStatus != "" {
							ui.Text(a.aiTestStatus).Style(style.FontSize(scaledNum(11)), style.LineHeight(1.4), style.TextColor(p.muted), style.Grow(1), style.MinWidth(0))
						}
					})
				})
			})
		})
	})
}

func (a *nativeApp) viewSettingsShortcuts() {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Margin(0, 0, 16, 0), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.SearchField(a.shortcutQuerySig).
			Placeholder("搜索动作或快捷键…").
			OnChange(func() { a.shortcutQuery = a.shortcutQuerySig.Peek() }).
			Label("搜索快捷键").
			Style(
				style.Height(scaledPx(30)),
				style.Grow(1),
				style.MinWidth(0),
				style.Radius(10),
				style.BorderWidth(0),
				style.Background(func() style.Color { return settingsColors(c.Theme().Dark).fill }),
			)
		ui.Dynamic(func() {
			p := settingsColors(c.Theme().Dark)
			settingsIconFilled(p, "square-pen", "自定义快捷键…", "自定义快捷键").OnClick(func() {
				a.shortcutOpen, a.shortcutAction = true, shortcutActions[0].id
				a.shortcutCandidate, a.shortcutStatus, a.shortcutRecording = "", "", false
				a.notify()
			})
		})
	})
	ui.Dynamic(func() {
		_ = a.uiRev.Get()
		query := a.shortcutQuerySig.Get()
		a.shortcutQuery = query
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
					b := ui.ButtonBase().Key("shortcut:"+actionID).Style(style.Width(style.Fill), style.Padding(10, 0), style.Gap(16), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label("修改" + item.label + "快捷键")
					b.Children(func() {
						ui.Text(item.label).Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink), style.Grow(1), style.MinWidth(0))
						ui.Box().Style(style.Padding(4, 8), style.Radius(4), style.Background(p.fillStrong)).Children(func() {
							ui.Text(formatShortcutDisplay(*a.settings.Shortcuts.binding(actionID))).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(10)), style.TextColor(p.ink))
						})
					})
					b.OnClick(func() {
						a.shortcutOpen, a.shortcutAction = true, actionID
						a.shortcutCandidate, a.shortcutStatus, a.shortcutRecording = "", "", false
						a.notify()
					})
				}
			})
		}
		if matched == 0 {
			ui.Text("没有匹配的快捷键").Style(style.FontSize(scaledNum(12)), style.TextColor(p.muted), style.Padding(12, 0))
		}
	})
}

func (a *nativeApp) viewSettingsGeneral(p settingsPalette) {
	if a.updates != nil {
		status := a.updates.Status()
		version := status.Version
		if version == "" {
			version = "开发版"
		}
		note := a.updateNote
		switch {
		case a.updateBusy:
			note = "正在检查更新…"
		case status.Installed:
			note = "更新已安装，下次启动生效。请先保存文档后再关闭应用。"
		case !status.Enabled:
			note = "开发版或安装目录不可写时无法自动更新。"
		case status.Available != "":
			note = "新版本 " + status.Available + " 可供安装。"
		}
		settingsGroup(p, "软件更新", func() {
			settingsRow(p, "lmd", "当前版本："+version, func() {
				ui.Row().Style(style.NoShrink(true), style.Gap(14), style.Align(style.Center)).Children(func() {
					disabled := !status.Enabled || status.Installed || a.updateBusy
					check := settingsLink(p, "检查更新")
					if disabled {
						check.Disabled(true).Style(style.Opacity(.45), style.Cursor(style.CursorDefault))
					} else {
						check.OnClick(func() {
							a.checkUpdate()
						})
					}
					switch {
					case status.Installed:
						settingsLink(p, "重启应用").OnClick(func() {
							if err := a.updates.Restart(); err != nil {
								a.notice = err.Error()
								a.notify()
							}
						})
					case status.Available != "":
						settingsLink(p, "查看更新").OnClick(func() {
							// 重新打开更新窗口时清理上次取消或关闭前遗留的过时错误提示。
							if !a.updateOpen || a.updateError == (updateCanceledError{}).Error() {
								a.updateError = ""
							}
							a.updateOpen = true
							a.notify()
						})
					}
				})
			})
			if note != "" {
				ui.Text(note).Style(style.FontSize(scaledNum(11)), style.LineHeight(1.4), style.TextColor(p.muted), style.Padding(10, 0))
			}
		})
	}
	settingsGroup(p, "外观", func() {
		settingsRow(p, "外观模式", "浅色、深色，或跟随系统自动切换。", func() {
			settingsIconSegmented(p, []string{"sun", "moon", "monitor"}, settingsThemeLabels, indexOf(settingsThemeIDs, a.settings.Theme), func(i int) { a.setTheme(settingsThemeIDs[i]) })
		})
	})
	if supportsExplorerContextMenu() {
		settingsGroup(p, "系统集成", func() {
			settingsRow(p, "资源管理器右键菜单", "在文件夹及 Markdown 文件的右键菜单中显示「用 lmd 打开」。", func() {
				settingsToggle(p, "资源管理器右键菜单", a.explorerMenuOn, func(on bool) {
					a.setExplorerContextMenuEnabled(on)
				})
			})
		})
	}
	settingsGroup(p, "书写习惯", func() {
		settingsRow(p, "专注模式", "淡化当前段落之外的文字。", func() {
			settingsToggle(p, "专注模式", a.settings.FocusMode, func(on bool) {
				a.changeSettings(func(s *nativeSettings) { s.FocusMode = on })
			})
		})
		settingsRow(p, "打字机模式", "让光标所在行保持在视窗中央。", func() {
			settingsToggle(p, "打字机模式", a.settings.Typewriter, func(on bool) {
				a.changeSettings(func(s *nativeSettings) { s.Typewriter = on })
			})
		})
	})
	settingsGroup(p, "本机数据", func() {
		for _, item := range []struct{ label, description string }{
			{"清理恢复草稿", "删除用于意外退出后恢复的草稿。"},
			{"清理历史记录", "清理应用保存的历史记录。"},
		} {
			label := item.label
			ui.Column().Key("clear:" + label).Style(style.Width(style.Fill)).Children(func() {
				settingsRow(p, label, item.description, func() {
					settingsIconFilled(p, "trash-2", "开始"+label, label).OnClick(func() {
						a.confirmClear = label
						a.notify()
					})
				})
				if a.confirmClear != label {
					return
				}
				ui.Column().Style(style.Width(style.Fill), style.Padding(12), style.Margin(0, 0, 12, 0), style.Gap(10), style.Radius(8), style.Background(p.fillStrong)).Children(func() {
					ui.Text("清理后无法恢复，是否继续？").Style(style.FontSize(scaledNum(11)), style.TextColor(p.ink))
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						settingsFilled(p, "确认清理").OnClick(func() {
							a.clearData(label)
						})
						settingsLink(p, "取消").OnClick(func() {
							a.confirmClear = ""
							a.notify()
						})
					})
				})
			})
		}
	})
	ui.Text("恢复默认设置只影响偏好设置，不清理文档。").Style(style.FontSize(scaledNum(11)), style.LineHeight(1.4), style.TextColor(p.muted), style.Margin(2, 0, 0, 0))
}

// clearData 执行设置页里的清理操作。
func (a *nativeApp) clearData(label string) {
	a.confirmClear = ""
	if label == "清理恢复草稿" {
		a.clearRecovery()
		a.settingsStatus = label + "完成"
		a.notify()
		return
	}
	a.clearSession()
	if a.workspace == nil {
		a.settingsStatus = label + "完成"
		a.notify()
		return
	}
	a.notify()
	a.writes.Go(func() {
		err := a.workspace.ClearRecent()
		a.update(func() {
			if err != nil {
				a.settingsStatus = "清理未完成，请稍后重试。"
				return
			}
			a.settingsStatus = label + "完成"
			a.reloadNavigation()
		})
	})
}
