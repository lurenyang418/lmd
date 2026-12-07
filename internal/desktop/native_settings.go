package desktop

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/nativeeditor"
	"leafmark/internal/richtext"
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
		iconTiles: [5]style.Color{style.Hex("#ad735c"), style.Hex("#b08b50"), style.Hex("#8f7a65"), style.Hex("#7c886a"), style.Hex("#73818a")},
	}
	if dark {
		p.iconTiles = [5]style.Color{style.Hex("#996a54"), style.Hex("#957c50"), style.Hex("#7c6b5a"), style.Hex("#6e795e"), style.Hex("#65757d")}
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

var settingsTabs = []struct{ id, label, icon, intro string }{
	{"editor", "编辑器", "square-pen", "为自己的书写节奏，留一点空间。"},
	{"appearance", "外观", "sun", "让每一份 Markdown，都有适合阅读的样子。"},
	{"export", "导出", "download", "为导出的 HTML 与 PDF 选择独立的排版风格与页面设置。"},
	{"shortcuts", "快捷键", "command", "当前快捷键绑定。"},
	{"general", "通用", "sliders-horizontal", "管理书写习惯与本机数据。"},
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
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).DragWindow().Children(func() {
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
			ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 0, 20, 0)).Children(func() {
				ui.Text(func() string {
					return settingsTabs[settingsSectionIndex(a.settingsSecSig.Get())].intro
				}).Style(
					style.FontSize(scaledNum(13)),
					style.LineHeight(1.5),
					style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
					style.Margin(9, 0, 22, 0),
				)
				ui.DynamicOn(func() string {
					return settingsTabs[settingsSectionIndex(a.settingsSecSig.Get())].id
				}, func(secID string) {
					if secID == "editor" {
						a.viewSettingsEditor()
						return
					}
					if secID == "shortcuts" {
						a.viewSettingsShortcuts()
						return
					}
					ui.Dynamic(func() {
						_ = a.uiRev.Get()
						p := settingsColors(c.Theme().Dark)
						narrow := isNarrow.Get()
						switch secID {
						case "appearance":
							a.viewSettingsAppearance(p, narrow)
						case "export":
							a.viewSettingsExport(p)
						case "general":
							a.viewSettingsGeneral(p)
						}
					})
				})
			})
			ui.Row().Style(style.Padding(10, 0, 0, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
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
		ui.Show(func() bool { return !isCompact.Get() }, func() {
			ui.Text("lmd").Style(
				style.FontSize(scaledNum(22)),
				style.FontWeight(600),
				style.LetterSpacing(-.7),
				style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).ink }),
				style.Margin(0, 12),
			)
			ui.Text("设置").Style(
				style.FontSize(scaledNum(12)),
				style.TextColor(func() style.Color { return settingsColors(c.Theme().Dark).muted }),
				style.Margin(7, 12, 28, 12),
			)
		})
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
	b := ui.ButtonBase().Style(style.Width(width), style.Height(scaledPx(30)), style.NoShrink(true), style.Radius(10), style.Background(p.fillStrong), style.Padding(0, 9, 0, 10), style.Gap(6), style.Cursor(style.CursorPointer)).Label("选择" + label)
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
					settingsSelect(p, "行高", current, scaled(105), settingsLineHeightLabels, func(i int) {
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

func (a *nativeApp) viewSettingsAppearance(p settingsPalette, narrow bool) {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(36), style.Margin(0, 0, 24, 0), style.Gap(16), style.Align(style.Center)).Children(func() {
		ui.Text("外观模式").Style(style.FontSize(scaledNum(13)), style.FontWeight(500), style.TextColor(p.ink), style.Grow(1), style.MinWidth(0))
		settingsSegmented(p, settingsThemeLabels, indexOf(settingsThemeIDs, a.settings.Theme), true, func(i int) { a.setTheme(settingsThemeIDs[i]) })
	})
	dir := style.Horizontal
	if narrow {
		dir = style.Vertical
	}
	previews := ui.Column().Style(style.Width(style.Fill), style.Gap(18), style.Direction(dir))
	const book = `"Newsreader", "Songti SC", "STSong", "Noto Serif CJK SC", serif`
	previews.Children(func() {
		for _, dark := range []bool{false, true} {
			preview := settingsColors(dark)
			name := "lmd 浅色"
			if dark {
				name = "lmd 深色"
			}
			cardAttrs := []style.Attr{
				style.Grow(1),
				style.Basis(0),
				style.MinWidth(0),
				style.MinHeight(340),
				style.Padding(24),
				style.Gap(18),
				style.Radius(10),
				style.Background(preview.fill),
			}
			// 跟随系统时突出当前实际生效的主题；抵消描边宽度以保持内容位置。
			if dark == c.Theme().Dark {
				cardAttrs = append(cardAttrs, style.BorderWidth(2), style.BorderColor(p.accent), style.Padding(22))
			}
			card := ui.Column().Key(name).Style(cardAttrs...).Label(name + "预览")
			card.Children(func() {
				ui.Text(name).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(11)), style.TextColor(preview.muted))
				ui.Text("在宁静中，\n看见清晰。").Style(style.Font(book), style.FontSize(scaledNum(29)), style.LineHeight(1.1), style.TextColor(preview.ink))
				ui.Text("写下一点，再读一遍。\n让下一个想法，慢慢成形。").Style(style.Font(book), style.FontSize(scaledNum(16)), style.LineHeight(1.6), style.TextColor(preview.muted))
				ui.Box().Style(style.BorderColor(preview.quoteRule), style.Padding(3, 0, 3, 12), style.BorderWidth(0, 0, 0, 2)).Children(func() {
					ui.Text("为重要的事，留一点空间。").Style(style.Font(book), style.FontSize(scaledNum(15)), style.Italic(true), style.TextColor(preview.muted))
				})
				ui.Text("循着一个小小的念头 ↗").Style(style.FontSize(scaledNum(12)), style.TextColor(preview.accent))
			})
		}
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Margin(24, 0), style.Align(style.Center)).Children(func() {
		ui.Icon(nativeIcons["monitor"]).Style(style.Width(scaledPx(16)), style.Height(scaledPx(16)), style.NoShrink(true), style.TextColor(p.muted))
		ui.Text("跟随系统时，自动使用对应的浅色或深色主题。").Style(style.FontSize(scaledNum(12)), style.TextColor(p.muted))
	})
	ui.Box().Style(style.Width(style.Fill), style.Padding(16, 0, 0, 0)).Children(func() {
		ui.Text("应用于所有打开的文档").Style(style.FontSize(scaledNum(12)), style.TextColor(p.muted))
	})
}

func (a *nativeApp) viewSettingsShortcuts() {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Margin(0, 0, 16, 0), style.Gap(10), style.Align(style.Center)).Children(func() {
		ui.Dynamic(func() {
			p := settingsColors(c.Theme().Dark)
			settingsFilled(p, "自定义快捷键…").OnClick(func() {
				a.shortcutOpen, a.shortcutAction = true, shortcutActions[0].id
				a.shortcutCandidate, a.shortcutStatus, a.shortcutRecording = "", "", false
				a.notify()
			})
		})
		ui.SearchField(a.shortcutQuerySig).
			Placeholder("搜索动作或快捷键…").
			OnChange(func() { a.shortcutQuery = a.shortcutQuerySig.Peek() }).
			Label("搜索快捷键").
			Style(style.Height(scaledPx(30)), style.Grow(1), style.MinWidth(0))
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
	ui.Text("恢复默认设置只影响偏好设置，不清理文档。").Style(style.FontSize(scaledNum(11)), style.LineHeight(1.4), style.TextColor(p.muted), style.Margin(4, 0, 0, 0))
	for _, item := range []struct{ label, description string }{
		{"清理恢复草稿", "删除用于意外退出后恢复的草稿。"},
		{"清理历史记录", "清理应用保存的历史记录。"},
	} {
		label := item.label
		ui.Column().Key("clear:" + label).Style(style.Width(style.Fill)).Children(func() {
			settingsRow(p, label, item.description, func() {
				settingsFilled(p, label).Label("开始" + label).OnClick(func() {
					a.confirmClear = label
					a.notify()
				})
			})
			if a.confirmClear != label {
				return
			}
			ui.Column().Style(style.Width(style.Fill), style.Padding(12), style.Margin(10, 0, 0, 0), style.Gap(10), style.Radius(5), style.Background(p.fillStrong)).Children(func() {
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

// releaseNoteBlock 缓存更新日志解析后的块、纯文本和标题版本号判定，避免动画帧重复解析 Markdown。
type releaseNoteBlock struct {
	block     richtext.Block
	text      string
	isVersion bool
}

var releaseNotesCache struct {
	mu       sync.Mutex
	ready    bool
	markdown string
	blocks   []releaseNoteBlock
}

// parseReleaseNoteBlocks 允许测试统计 Markdown 解析次数，正式运行调用 richtext.Parse。
var parseReleaseNoteBlocks = func(markdown string) []richtext.Block {
	return richtext.Parse(markdown).Blocks()
}

func cachedReleaseNoteBlocks(markdown string) []releaseNoteBlock {
	releaseNotesCache.mu.Lock()
	defer releaseNotesCache.mu.Unlock()
	if releaseNotesCache.ready && releaseNotesCache.markdown == markdown {
		return releaseNotesCache.blocks
	}
	parsed := parseReleaseNoteBlocks(markdown)
	items := make([]releaseNoteBlock, len(parsed))
	for i, b := range parsed {
		var sb strings.Builder
		for _, r := range b.Runs {
			sb.WriteString(r.Text)
		}
		text := sb.String()
		isVersion := false
		if b.Kind == richtext.Heading {
			_, isVersion = parseVersion(text)
		}
		items[i] = releaseNoteBlock{
			block:     b,
			text:      text,
			isVersion: isVersion,
		}
	}
	releaseNotesCache.ready = true
	releaseNotesCache.markdown = markdown
	releaseNotesCache.blocks = items
	return items
}

// viewReleaseNotes 把 Markdown 写成的更新日志排成小标题、段落与列表，不露出标记符号。
func viewReleaseNotes(markdown string, muted style.Color) {
	items := cachedReleaseNoteBlocks(markdown)
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		for i, item := range items {
			b, text := item.block, item.text
			switch b.Kind {
			case richtext.Heading:
				top := float32(10)
				if i == 0 {
					top = 0
				}
				// 跨版本升级时日志按版本分节，版本号标题比分类标题醒目一级。
				if item.isVersion {
					if i > 0 {
						top = 18
					}
					ui.Text(text).Style(style.FontSize(scaledNum(16)), style.FontWeight(700), style.LineHeight(1.5), style.Margin(top, 0, 0, 0))
					break
				}
				ui.Text(text).Style(style.FontSize(scaledNum(14)), style.FontWeight(600), style.LineHeight(1.5), style.Margin(top, 0, 0, 0))
			case richtext.List, richtext.Task:
				marker := "•"
				if b.Ordered {
					marker = strconv.Itoa(max(1, b.Start)) + "."
				}
				ui.Row().Key("note:"+strconv.Itoa(i)).Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(8), style.Padding(0, 0, 0, float32(6+max(b.Level-1, 0)*16))).Children(func() {
					ui.Text(marker).Style(style.FontSize(scaledNum(13)), style.LineHeight(1.8), style.TextColor(muted), style.NoShrink(true))
					ui.Text(text).Style(style.FontSize(scaledNum(13)), style.LineHeight(1.8), style.Grow(1), style.MinWidth(0))
				})
			case richtext.Code:
				ui.Text(strings.TrimRight(b.Code, "\n")).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(12)), style.LineHeight(1.7))
			case richtext.Horizontal, richtext.Image:
			case richtext.Raw:
				ui.Text(strings.TrimSpace(b.Raw)).Style(style.FontSize(scaledNum(13)), style.LineHeight(1.8))
			default:
				if text != "" {
					ui.Text(text).Style(style.FontSize(scaledNum(13)), style.LineHeight(1.8))
				}
			}
		}
	})
}

// drawScrollFade 在可滚动卡片的上下边缘叠加同底色渐变遮罩，避免文字半行硬切并提示可继续滚动；
// 右侧留出滚动条区域，避免遮暗滚动条滑块。
func drawScrollFade(painter *ui.Painter, r ui.Rect, radius float32, bg style.Color, scrollY, scrollMaxY, rightInset float32) {
	w := r.W - rightInset
	if w <= 0 || r.H <= 0 {
		return
	}
	showTop := scrollY > 1
	showBottom := scrollMaxY > 1 && scrollY < scrollMaxY-1
	if !showTop && !showBottom {
		return
	}
	clear := bg.Alpha(0)
	painter.Clip(r, radius, func() {
		if showTop {
			h := min(float32(24), r.H/3)
			painter.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: w, H: h}, ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: bg, At: 0},
					{Color: bg, At: 0.2},
					{Color: clear, At: 1},
				},
			}, 0)
		}
		if showBottom {
			h := min(float32(36), r.H/3)
			painter.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H - h, W: w, H: h}, ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: clear, At: 0},
					{Color: bg, At: 0.8},
					{Color: bg, At: 1},
				},
			}, 0)
		}
	})
}

// updateProgress 返回更新窗口的提示文字与进度（0–1）。shown 为 false 时不画进度条，
// fraction 为负表示还不知道总大小。
func (a *nativeApp) updateProgress(installed bool) (hint string, fraction float64, shown bool) {
	switch {
	case installed:
		return "更新已安装，重启应用即可使用新版本。", 1, true
	case a.updateError != "":
		return a.updateError, 0, false
	case !a.updateDownloading:
		return "安装完成后可重启应用以使用新版本，重启前会检查未保存的文档。", 0, false
	case a.updateTotal <= 0 && a.updateDownloaded <= 0:
		return "正在连接下载，请稍候…", -1, true
	case a.updateTotal <= 0:
		return "正在下载更新，请稍候…", -1, true
	case a.updateDownloaded >= a.updateTotal:
		// 下载结束不代表安装成功：保留满格进度，等待签名校验与替换完成。
		return "下载完成，正在校验并安装更新…", 1, true
	}
	fraction = float64(a.updateDownloaded) / float64(a.updateTotal)
	return fmt.Sprintf("正在下载更新… %d%%", int(fraction*100)), fraction, true
}

// viewUpdateDialog 展示新版本的更新日志；确认后下载安装并显示进度，装好后可直接重启。
// 它挂在主视图上，书写界面和设置页里都能弹出。
func (a *nativeApp) viewUpdateDialog() {
	c := ui.Current()
	ui.Dialog(a.updateOpenSig, func(panel ui.Element) {
		if a.updates == nil {
			return
		}
		p := settingsColors(c.Theme().Dark)
		status := a.updates.Status()
		version := status.Version
		if version == "" {
			version = "开发版"
		}
		notes := status.Notes
		if notes == "" {
			notes = "此版本未提供更新日志。"
		}
		ui.Text("发现新版本 "+status.Available).Style(style.FontWeight(style.Bold), style.FontSize(scaledNum(18)))
		ui.Text("当前版本："+version).Style(style.FontSize(scaledNum(12)), style.TextColor(p.muted))
		ui.Text("更新日志").Style(style.FontSize(scaledNum(13)), style.FontWeight(600))
		notesBg := p.fillStrong
		var notesScrollY, notesScrollMaxY float32
		var notesBox ui.Element
		notesBox = ui.ScrollView().
			Style(style.Width(500), style.MinHeight(0), style.MaxHeight(320), style.Padding(16, 20, 22, 16), style.Radius(8), style.Background(notesBg)).
			TrackScroll(a.updateNotesScroll).KeepScrollbars(true).
			DrawOver(func(painter *ui.Painter, r ui.Rect) {
				drawScrollFade(painter, r, 8, notesBg, notesScrollY, notesScrollMaxY, 14)
			}).
			Ref(&notesBox)
		notesBox.Children(func() {
			ui.Dynamic(func() {
				_ = a.uiRev.Get()
				curNotes := a.updates.Status().Notes
				if curNotes == "" {
					curNotes = "此版本未提供更新日志。"
				}
				viewReleaseNotes(curNotes, settingsColors(c.Theme().Dark).muted)
			})
		})
		ui.Effect(func() {
			if a.updateNotesScroll != nil {
				notesScrollY = a.updateNotesScroll.Y()
				notesScrollMaxY = a.updateNotesScroll.MaxY()
				if notesBox.Valid() {
					notesBox.Repaint()
				}
			}
		})
		ui.Dynamic(func() {
			_ = a.uiRev.Get()
			curP := settingsColors(c.Theme().Dark)
			curStatus := a.updates.Status()
			hint, fraction, shown := a.updateProgress(curStatus.Installed)
			ui.Text(hint).Style(style.FontSize(scaledNum(12)), style.LineHeight(1.6), style.TextColor(curP.muted), style.Width(500))
			if shown {
				accent := curP.accent
				track := curP.fillStrong
				frac := fraction
				ui.Box().Style(style.Width(500), style.Height(6), style.NoShrink(true)).Label("更新下载进度").Draw(func(painter *ui.Painter, r ui.Rect) {
					painter.Fill(r, track, 3)
					bar := ui.Rect{X: r.X, Y: r.Y, W: r.W * float32(frac), H: r.H}
					if frac < 0 {
						phase := float32(painter.Now().UnixMilli()%1400) / 1400
						bar.W = r.W * .3
						bar.X = r.X + (r.W-bar.W)*phase
						painter.RepaintAfter(40 * time.Millisecond)
					}
					if bar.W > 0 {
						painter.Fill(bar, accent, 3)
					}
				})
			}
			ui.Row().Style(style.Width(500), style.NoShrink(true), style.Gap(8), style.Justify(style.End)).Children(func() {
				later := "取消"
				if curStatus.Installed {
					later = "稍后"
				}
				ui.Button(later).Style(style.BorderWidth(0), style.BorderColor(style.Transparent), style.Cursor(style.CursorPointer)).OnClick(func() {
					a.dismissUpdate()
				})
				if curStatus.Installed {
					ui.PrimaryButton("重启应用").Style(style.Cursor(style.CursorPointer)).OnClick(func() {
						if err := a.updates.Restart(); err != nil {
							a.updateError = err.Error()
							a.notify()
						}
					})
				} else {
					attrs := []style.Attr{}
					if !a.updateDownloading {
						attrs = append(attrs, style.Cursor(style.CursorPointer))
					}
					upgrade := ui.PrimaryButton("确定升级").Disabled(a.updateDownloading).Style(attrs...)
					upgrade.OnClick(func() {
						a.installUpdate()
					})
				}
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
