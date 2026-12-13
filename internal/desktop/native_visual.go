package desktop

import (
	"fmt"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"leafmark/internal/richtext"
	"leafmark/internal/workspace"
)

// 侧栏、标签与切换控件的配色。深浅两套同一暖色相，层次靠填充明度区分，不描边。
type nativePalette struct{ glassTop, glassBottom, shadow, tab, switchBG, switchOn style.Color }

func nativeColors(dark bool) nativePalette {
	if dark {
		return nativePalette{style.Hex("#302d2a"), style.Hex("#282624"), style.Hex("#00000040"), style.Hex("#33302d"), style.Hex("#23211f"), style.Hex("#3d3935")}
	}
	return nativePalette{style.Hex("#f5f1e8"), style.Hex("#eee6da"), style.Hex("#7052391f"), style.Hex("#eeeae2"), style.Hex("#e8e0d5"), style.Hex(nativeLightPaper)}
}

// nativeGlass 是浮起的侧栏面板：轻微渐变加柔和阴影，不画描边。
func nativeGlass() ui.Element {
	c := ui.Current()
	return ui.Column().Style(
		style.Radius(18),
		style.Dynamic(func() style.Attr {
			p := nativeColors(c.Theme().Dark)
			return style.Of(
				ui.GradientFill(ui.LinearGradient{From: p.glassTop, To: p.glassBottom, Angle: 180}),
				style.Shadow(style.BoxShadow{X: 2, Y: 4, Blur: 20, Spread: 0, Color: p.shadow}),
			)
		}),
		style.Padding(16),
		style.Gap(14),
	)
}

// uiBaseFontSize 是界面设计稿对应的正文字号：字号设置取这个值时界面按原尺寸绘制。
const uiBaseFontSize = 16

// uiThemeFontSize 是默认字号下界面文字的基准字号。
const uiThemeFontSize = 12

// scaledPx 与 scaledNum 把设计稿里的字号、文字行高和随文图标按字号设置等比缩放，整个界面的文字随设置一起变化。
func scaledPx(v float32) func() style.Length {
	c := ui.Current()
	return func() style.Length { return style.Px(v * c.Theme().FontSize / uiThemeFontSize) }
}

func scaledNum(v float32) func() float32 {
	c := ui.Current()
	return func() float32 { return v * c.Theme().FontSize / uiThemeFontSize }
}

// 轻量 GPU 过渡配置：只在状态切换时插值绘制，静止后零帧开销，自动遵循系统减少动态效果设置。
var (
	uiColorTransition = &ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}
	uiBarTransition   = &ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond}, Opacity: true, Pose: true, ExitDuration: 100 * time.Millisecond}
	uiFloatTransition = &ui.Transition{Animation: ui.Animation{Duration: 130 * time.Millisecond}, Opacity: true, Pose: true, ExitDuration: 90 * time.Millisecond}
)

func nativeIconButton(icon, label string) ui.Element {
	b := ui.ButtonBase().Style(
		style.Width(28),
		style.Height(28),
		style.Radius(10),
		style.TextColor(style.Palette.TextMuted),
		style.Cursor(style.CursorPointer),
		ui.Animate(uiColorTransition),
		style.Hover(style.Background(style.Palette.Surface), style.TextColor(style.Palette.Text)),
	).Label(label).Tooltip(label)
	b.Children(func() { ui.Icon(nativeIcons[icon]).Style(style.Width(16), style.Height(16)) })
	return b
}

// nativeCloseButton 是标签上的小号关闭按钮。
func nativeCloseButton(label string) ui.Element {
	b := ui.ButtonBase().Style(
		style.Width(18),
		style.Height(18),
		style.Radius(6),
		style.TextColor(style.Palette.TextMuted),
		style.Cursor(style.CursorPointer),
		ui.Animate(uiColorTransition),
		style.Hover(style.Background(style.Palette.Border), style.TextColor(style.Palette.Text)),
	).Label(label)
	b.Children(func() { ui.Icon(nativeIcons["x"]).Style(style.Width(11), style.Height(11)) })
	return b
}

func nativeTextButton(label string) ui.Element {
	b := ui.ButtonBase().Style(
		style.Height(scaledPx(30)),
		style.Padding(4, 10),
		style.Radius(10),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(style.Palette.Surface)),
	).Label(label)
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(scaledNum(12)), style.SingleLine(true))
	})
	return b
}

// nativeTitleBarHeight 是标题栏高度；红绿灯、标签栏和侧栏品牌行的中心都落在它的一半处。
const nativeTitleBarHeight = 52

func (a *nativeApp) viewTitleBar() {
	c := ui.Current()
	barSig := c.TitleBar()
	winSize := c.Size()
	collapsed := ui.NewMemo(func() bool {
		return a.sidebarSig.Get() < 80 || winSize.Get().Width < 600
	})
	ui.Row().Style(
		style.Height(nativeTitleBarHeight),
		style.Dynamic(func() style.Attr {
			bar := barSig.Get()
			left := float32(12)
			if collapsed.Get() {
				left = max(8, bar.Left+8)
			}
			return style.Padding(8, max(12, bar.Right), 8, left)
		}),
		style.Gap(4),
		style.Align(style.Center),
	).DragWindow().Children(func() {
		ui.Show(collapsed, func() {
			nativeIconButton("panel-left", "展开侧栏").OnClick(func() {
				a.command("sidebar")
			})
		})
		// 滚动条位于裁剪区下方，标签仍可横向滚动；右侧操作始终完整显示。
		ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Height(36), style.Overflow(style.Clip)).Children(func() {
			ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.Height(48), style.NoShrink(true), style.Align(style.Start)).TrackScroll(a.tabScroll).Children(func() { a.viewTabs() })
		})
		nativeIconButton("plus", "新建文档").Style(style.NoShrink(true)).OnClick(func() {
			a.command("new")
		})
		nativeIconButton("download", "导出文档").Style(style.NoShrink(true)).Menu(a.exportMenu)
		nativeIconButton("ellipsis", "更多操作").Style(style.NoShrink(true)).Menu(a.actionMenu)
	})
}

func (a *nativeApp) exportMenu(m *ui.Menu) {
	m.Item("复制为富文本").OnClick(func() {
		a.command("copy-rich-html")
	})
	m.Item("文档体检（断链与缺图）…").OnClick(func() {
		a.command("doc-check")
	})
	m.Separator()
	m.Item("导出 HTML…").OnClick(func() {
		a.command("export-html")
	})
	m.Item("导出 PDF…").OnClick(func() {
		a.command("export-pdf")
	})
	m.Separator()
	m.Item("在浏览器中预览").OnClick(func() {
		a.previewExport(a.settings.Export)
	})
	m.Item("导出设置…").OnClick(func() {
		a.settingsOn, a.settingsSection = true, "export"
		a.notify()
	})
}

func (a *nativeApp) actionMenu(m *ui.Menu) {
	choose := func(items []struct{ id, label string }) {
		for _, item := range items {
			id := item.id
			entry := m.Item(item.label)
			if a.reading && editingCommand(id) {
				entry.Disabled(true)
			}
			entry.OnClick(func() {
				a.command(id)
			})
		}
	}
	choose([]struct{ id, label string }{{"new", "新建文档"}, {"open", "打开文件…"}, {"folder", "打开文件夹…"}})
	m.Separator()
	choose([]struct{ id, label string }{{"save", "保存文档"}, {"save-as", "另存为…"}, {"reload", "从磁盘重新加载"}, {"close-tab", "关闭标签"}})
	m.Submenu("导出", a.exportMenu)
	m.Separator()
	choose([]struct{ id, label string }{{"find", "查找"}})
	source := "切换到源码模式"
	if sourceMode(a.active()) {
		source = "切换到原位编辑"
	}
	reading := "进入阅读模式"
	if a.reading {
		reading = "退出阅读模式"
	}
	m.Item(reading).OnClick(func() {
		a.command("reading")
	})
	m.Item(source).OnClick(func() {
		a.command("source")
	})
	m.Submenu("格式", func(m *ui.Menu) {
		for _, item := range nativeFormats {
			if item.id == "" {
				m.Separator()
				continue
			}
			id := item.id
			entry := m.Item(item.label)
			// 阅读模式下正文不可改，格式菜单整组置灰。
			if a.reading {
				entry.Disabled(true)
			}
			entry.OnClick(func() {
				a.command(id)
			})
		}
	})
	m.Separator()
	m.Item("命令面板").OnClick(func() {
		a.command("command-palette")
	})
	m.Item("快捷键速查").OnClick(func() {
		a.command("shortcut-help")
	})
	m.Item("设置").OnClick(func() {
		a.command("settings")
	})
}

// nativeFormats 是“格式”菜单的全部条目，空 id 表示分隔线。
var nativeFormats = []struct{ id, label, icon string }{
	{"undo", "撤销", "undo"}, {"redo", "重做", "redo"}, {},
	{"bold", "加粗", "bold"}, {"italic", "斜体", "italic"}, {"strike", "删除线", "strikethrough"}, {"code", "行内代码", "code"}, {},
	{"paragraph", "正文", ""}, {"heading1", "一级标题", "heading-1"}, {"heading2", "二级标题", "heading-2"}, {"heading3", "三级标题", "heading-3"}, {},
	{"bullet", "无序列表", "list"}, {"ordered", "有序列表", "list-ordered"}, {"task", "任务列表", "list-checks"}, {"quote", "引用", "quote"}, {},
	{"link", "链接", "link"}, {"image", "图片", "image"}, {"table", "表格", "table"}, {"codeblock", "代码块", "square-code"}, {"hr", "分隔线", "minus"},
}

func (a *nativeApp) watchActiveEditorRev() {
	if tab := a.active(); tab != nil && tab.editor != nil {
		if rev, ok := tab.editor.(interface{ Revision() uint64 }); ok {
			_ = rev.Revision()
		}
	}
}

func (a *nativeApp) viewTabs() {
	c := ui.Current()
	ui.Dynamic(func() {
		_ = a.uiRev.Get()
		dark := c.Theme().Dark
		ui.Row().Style(style.Gap(6), style.Align(style.Start)).Children(func() {
			for i, tab := range a.tabs {
				index := i
				curTab := tab
				doc, _ := a.document(curTab.id)
				name := doc.Name
				if name == "" {
					name = "未命名.md"
				}
				active := i == a.current
				ui.Box().Key(curTab.id).Children(func() {
					rowAttrs := []style.Attr{
						style.Height(36),
						style.MaxWidth(240),
						style.Radius(10),
						style.Padding(0, 8),
						style.Align(style.Center),
					}
					if active {
						rowAttrs = append(rowAttrs, style.Background(nativeColors(dark).tab))
					}
					row := ui.Row().Style(rowAttrs...)
					if active && a.visibleTabID != curTab.id {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{})
						a.visibleTabID = curTab.id
					}
					row.Children(func() {
						btnAttrs := []style.Attr{
							style.Height(36),
							style.MaxWidth(200),
							style.MinWidth(0),
							style.Gap(8),
							style.Padding(0, 4),
							style.TextColor(style.Palette.TextMuted),
							style.Cursor(style.CursorPointer),
						}
						if active {
							btnAttrs = append(btnAttrs, style.TextColor(style.Palette.Text), style.FontWeight(500))
						}
						b := ui.ButtonBase().Style(btnAttrs...).Label(name)
						b.Children(func() {
							ui.Icon(nativeIcons["file-text"]).Style(style.Width(scaledPx(12)), style.Height(scaledPx(12)), style.NoShrink(true))
							ui.Text(name).Style(style.FontSize(scaledNum(12)), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
							if doc.Dirty {
								ui.Text("●").Style(style.FontSize(scaledNum(7)), style.TextColor(style.Palette.Accent))
							} else if active {
								// 仅在当前标签尚未标脏时局部订阅编辑器修订号，避免每次按键重建整条标签栏。
								ui.Show(func() bool {
									a.watchActiveEditorRev()
									return a.pendingEdit(curTab)
								}, func() {
									ui.Text("●").Style(style.FontSize(scaledNum(7)), style.TextColor(style.Palette.Accent))
								})
							} else if a.pendingEdit(curTab) {
								ui.Text("●").Style(style.FontSize(scaledNum(7)), style.TextColor(style.Palette.Accent))
							}
						})
						b.OnClick(func() {
							a.selectTab(index)
						})
						b.OnPointer(func(ev ui.PointerEvent) {
							switch ev.Kind {
							case ui.PointerPress:
								if ev.Button == 1 {
									a.selectTab(index)
									a.command("close-tab")
									return
								}
								if ev.Button == 0 && len(a.tabs) > 1 {
									a.tabDragID = curTab.id
									a.tabDragStartX = ev.Window.X
									a.tabDragMoved = false
								}
							case ui.PointerMove:
								if a.tabDragID != curTab.id {
									return
								}
								curIdx := -1
								for ti, t := range a.tabs {
									if t.id == curTab.id {
										curIdx = ti
										break
									}
								}
								if curIdx < 0 {
									a.tabDragID = ""
									return
								}
								const threshold float32 = 48
								if dx := ev.Window.X - a.tabDragStartX; dx >= threshold && curIdx+1 < len(a.tabs) {
									if a.moveTab(curIdx, curIdx+1) {
										a.tabDragStartX = ev.Window.X
										a.tabDragMoved = true
									}
								} else if dx <= -threshold && curIdx > 0 {
									if a.moveTab(curIdx, curIdx-1) {
										a.tabDragStartX = ev.Window.X
										a.tabDragMoved = true
									}
								}
							case ui.PointerRelease, ui.PointerCancel:
								if a.tabDragID == curTab.id {
									moved := a.tabDragMoved
									a.tabDragID = ""
									a.tabDragMoved = false
									if moved {
										a.persistSession()
									}
								}
							}
						})
						tabPath := doc.Path
						tabID := curTab.id
						row.ContextMenu(func(m *ui.Menu) {
							m.Item("关闭标签").OnClick(func() {
								a.selectTab(index)
								a.command("close-tab")
							})
							other := m.Item("关闭其他标签").OnClick(func() {
								a.closeOtherTabs(tabID)
							})
							if len(a.tabs) <= 1 {
								other.Disabled(true)
							}
							if tabPath != "" {
								m.Separator()
								m.Item("复制文件路径").OnClick(func() {
									mygo.Clipboard.WriteText(tabPath)
									a.notice = "已复制文件路径"
									a.notify()
								})
								revealLabel := "在文件夹中显示"
								if runtime.GOOS == "darwin" {
									revealLabel = "在访达中显示"
								} else if runtime.GOOS == "windows" {
									revealLabel = "在资源管理器中显示"
								}
								m.Item(revealLabel).OnClick(func() {
									mygo.Shell.ShowItemInFolder(tabPath)
								})
							}
						})
						nativeCloseButton("关闭 " + name).OnClick(func() {
							a.selectTab(index)
							a.command("close-tab")
						})
					})
				})
			}
		})
	})
}

func (a *nativeApp) viewSidebar() {
	// 顶部不留内边距：顶行自己占满标题栏高度，和红绿灯、标签栏共用一条中线。
	c := ui.Current()
	nativeGlass().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 16, 16, 16)).Label("文档导航").Ref(&a.sidebarEl).Children(func() {
		// 侧栏外边距 8 加行高的一半正好落在标题栏中线 26 上；固定高度不随窗口变矮而压缩，按钮不会上移。
		ui.Row().Style(
			style.Height(nativeTitleBarHeight-16),
			style.NoShrink(true),
			style.Margin(0, -6, 0, 0),
			style.Align(style.Center),
		).DragWindow().Children(func() {
			ui.Spacer()
			nativeIconButton("panel-left", "收起侧栏").Style(style.NoShrink(true)).OnClick(func() {
				a.command("sidebar")
			})
		})
		ui.Row().Style(
			style.Height(scaledPx(34)),
			style.NoShrink(true),
			style.Padding(3),
			style.Gap(3),
			style.Radius(10),
			style.Background(func() style.Color { return nativeColors(c.Theme().Dark).switchBG }),
		).Children(func() {
			for _, item := range []struct{ id, label string }{{"documents", "文档"}, {"outline", "大纲"}} {
				id, label := item.id, item.label
				isSelected := func() bool {
					m := a.sidebarModeSig.Get()
					return m == id || (m == "" && id == "outline")
				}
				b := ui.ButtonBase().Style(
					style.Grow(1),
					style.MinWidth(0),
					style.Height(scaledPx(28)),
					style.Radius(10),
					style.Cursor(style.CursorPointer),
					style.Dynamic(func() style.Attr {
						if !isSelected() {
							return style.Attr{}
						}
						p := nativeColors(c.Theme().Dark)
						return style.Of(
							style.Background(p.switchOn),
							style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: p.shadow}),
						)
					}),
				).Label(label)
				b.Children(func() {
					ui.Text(label).Style(
						style.FontSize(scaledNum(12)),
						style.TextColor(func() style.Color {
							if isSelected() {
								return style.Palette.Text
							}
							return style.Palette.TextMuted
						}),
						style.SingleLine(true),
					)
				})
				b.OnClick(func() {
					a.sidebarMode = id
					a.notify()
				})
			}
		})
		// 滚动区向右伸进面板的内边距，滚动条贴着面板边缘，不压在文件名上。
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Margin(0, -13, 0, 0), style.Padding(0, 13, 0, 0)).Children(func() {
			ui.Show(func() bool { return a.sidebarModeSig.Get() == "documents" }, func() {
				a.viewDocuments()
			}, func() {
				a.viewOutline()
			})
		})
	})
}

// sidebarHandleWidth 是侧栏右侧拖动手柄的宽度，占用侧栏与正文之间的空隙。
const sidebarHandleWidth = 6

// sidebarWidth 把侧栏宽度限制在拖动范围内，并给正文区至少留出 420。
func sidebarWidth(w, window float32) float32 {
	limit := max(sidebarMinWidth, min(sidebarMaxWidth, window-420))
	return min(limit, max(sidebarMinWidth, w))
}

// viewSidebarHandle 是侧栏右缘的拖动手柄：按住左右拖动改变宽度，双击恢复默认宽度。
func (a *nativeApp) viewSidebarHandle() {
	c := ui.Current()
	winSize := c.Size()
	hovered := ui.NewSignal(false)
	dragging := ui.NewSignal(false)
	var handle ui.Element
	handle = ui.Box().Key("sidebar-resize").Style(
		style.Width(sidebarHandleWidth),
		style.NoShrink(true),
		style.Height(style.Fill),
		style.Cursor(style.CursorResizeColumn),
		style.Align(style.Center),
		style.Justify(style.Center),
	).Label("调整侧栏宽度").Ref(&handle)
	handle.OnHover(func(in bool) { hovered.Set(in) })
	handle.OnPointer(func(ev ui.PointerEvent) {
		window := winSize.Peek().Width
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if ev.Clicks == 2 {
				a.sidebarDrag = false
				dragging.Set(false)
				a.settings.SidebarWidth = sidebarDefaultWidth
				a.persistSettings()
				a.notify()
				return
			}
			a.sidebarDrag = true
			dragging.Set(true)
			a.sidebarFrom = ev.Window.X
			a.sidebarStart = sidebarWidth(a.settings.SidebarWidth, window)
		case ui.PointerMove:
			if !a.sidebarDrag {
				return
			}
			next := sidebarWidth(a.sidebarStart+ev.Window.X-a.sidebarFrom, window)
			if next != a.settings.SidebarWidth {
				a.settings.SidebarWidth = next
				a.sidebarWidthSig.Set(next)
			}
		case ui.PointerRelease, ui.PointerCancel:
			if a.sidebarDrag {
				a.sidebarDrag = false
				dragging.Set(false)
				a.persistSettings()
				a.notify()
			}
		}
	})
	// 悬停或拖动时在空隙中间显出一道弱墨色短条，提示这里可以拖。
	handle.Children(func() {
		ui.Show(func() bool { return dragging.Get() || hovered.Get() }, func() {
			ui.Box().Style(style.Width(2), style.Height(36), style.Radius(1), style.Background(style.Palette.TextMuted.Alpha(.35)))
		})
	})
}

type nativeHeading struct {
	text      string
	level, at int
}

func nativeOutline(markdown string) []nativeHeading {
	doc := richtext.Parse(markdown)
	blocks := doc.Blocks()
	out := []nativeHeading{}
	// 与模型 Text 的线性化规则一致：每块之间一个换行，表格单元格用 tab 分隔。
	at := 0
	for _, b := range blocks {
		if b.Kind == richtext.Heading {
			var s strings.Builder
			for _, r := range b.Runs {
				s.WriteString(r.Text)
			}
			out = append(out, nativeHeading{s.String(), b.Level, at})
		}
		at += nativeBlockRunes(b) + 1
	}
	return out
}

// sourceOutlineMD 复用默认 goldmark 单例，避免源码大纲每次重建解析器。
var sourceOutlineMD = goldmark.New()

// sourceFrontMatterLen 返回文首 YAML 属性块的字节数，没有时为 0。
// 规则与 richtext.Parse 对齐：首行单独的 --- 起，后续行单独的 --- 或 ... 止，中间至少一行。
func sourceFrontMatterLen(markdown string) int {
	rest, ok := strings.CutPrefix(markdown, "---")
	if !ok {
		return 0
	}
	at := 3
	firstLineEnd := 0
	for line := range strings.SplitAfterSeq(rest, "\n") {
		trimmed := strings.TrimRight(line, " \t\r\n")
		if at == 3 {
			if trimmed != "" {
				return 0
			}
			firstLineEnd = at + len(line)
		} else if trimmed == "---" || trimmed == "..." {
			if at == firstLineEnd {
				return 0
			}
			return at + len(line)
		}
		at += len(line)
	}
	return 0
}

// nativeSourceOutline 使用解析器的源码位置，避免代码围栏里的 # 被误认为标题。
func nativeSourceOutline(markdown string) []nativeHeading {
	raw := []byte(markdown)
	// 用轻量行扫描跳过 YAML 属性块，保留字节位置但不参与标题解析。
	if front := sourceFrontMatterLen(markdown); front > 0 {
		for i := range front {
			if raw[i] != '\n' && raw[i] != '\r' {
				raw[i] = ' '
			}
		}
	}
	root := sourceOutlineMD.Parser().Parse(text.NewReader(raw))
	out := []nativeHeading{}
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		h, ok := node.(*ast.Heading)
		if !entering || !ok || h.Lines().Len() == 0 {
			return ast.WalkContinue, nil
		}
		at := h.Lines().At(0).Start
		// 跳到标题整行的起点，包含 ATX 标记；Setext 标题同样适用。
		for at > 0 && raw[at-1] != '\n' {
			at--
		}
		out = append(out, nativeHeading{richtext.InlineText(h, raw), h.Level, utf8.RuneCountInString(markdown[:at])})
		return ast.WalkContinue, nil
	})
	return out
}

func nativeBlockRunes(b richtext.Block) int {
	n := 0
	count := func(runs []richtext.Run) {
		for _, r := range runs {
			n += utf8.RuneCountInString(r.Text)
		}
	}
	switch b.Kind {
	case richtext.Code:
		return utf8.RuneCountInString(b.Code)
	case richtext.Horizontal, richtext.Image, richtext.Raw:
		return 1
	case richtext.TableBlock:
		if b.Table != nil {
			for ri, row := range b.Table.Rows {
				if ri > 0 {
					n++
				}
				for ci, cell := range row {
					if ci > 0 {
						n++
					}
					count(cell.Runs)
				}
			}
		}
	default:
		count(b.Runs)
	}
	return n
}

const (
	nativeOutlineGap       float32 = 2
	nativeOutlineRowHeight float32 = 34
)

type nativeOutlineRail struct {
	railX, top, bottom, barTop, barBottom float32
}

// nativeOutlineIndent 按标题级别给出紧凑缩进，把更多横向空间留给标题文字。
func nativeOutlineIndent(level int) float32 {
	return 16 + float32(max(1, min(level, 6))-1)*10
}

// nativeOutlineRailGeometry 计算垂直导轨与当前章节高亮竖条的几何位置。
func nativeOutlineRailGeometry(r ui.Rect, first, last bool) nativeOutlineRail {
	rowH := max(0, r.H-nativeOutlineGap)
	barInset := max(4, rowH*0.22)
	g := nativeOutlineRail{
		railX:     r.X + 6,
		top:       r.Y,
		bottom:    r.Y + r.H,
		barTop:    r.Y + barInset,
		barBottom: r.Y + rowH - barInset,
	}
	if first {
		g.top = r.Y + barInset
	}
	if last {
		g.bottom = r.Y + rowH - barInset
	}
	return g
}

func nativeDrawOutlineRail(p *ui.Painter, r ui.Rect, first, last, active bool, muted, accent style.Color) {
	g := nativeOutlineRailGeometry(r, first, last)
	if g.bottom > g.top {
		p.Line(g.railX, g.top, g.railX, g.bottom, 1, muted.Alpha(.2))
	}
	if active && g.barBottom > g.barTop {
		p.Fill(ui.Rect{X: g.railX - 1, Y: g.barTop, W: 2, H: g.barBottom - g.barTop}, accent, 1)
	}
}

func nativeEmptyOutline() {
	ui.Column().Style(style.Width(style.Fill), style.Padding(28, 0, 8, 0), style.Gap(10), style.Align(style.Center)).Children(func() {
		ink := style.Palette.TextMuted
		ui.Box().Style(style.Width(36), style.Height(36), style.NoShrink(true), style.Radius(10), style.Background(style.Palette.Surface), style.Align(style.Center), style.Justify(style.Center)).Label("大纲空状态图标").Children(func() {
			ui.Icon(nativeIcons["list"]).Style(style.Width(18), style.Height(18), style.TextColor(ink.Alpha(.55)))
		})
		ui.Text("文档中的标题会显示在这里").Style(style.FontSize(scaledNum(11)), style.TextColor(ink), style.TextAlign(style.Center), style.Width(style.Fill))
	})
}

func (a *nativeApp) viewOutline() {
	c := ui.Current()
	ui.Dynamic(func() {
		_ = a.uiRev.Get()
		_ = a.editorKeySig.Get()
		a.watchActiveEditorRev()
		theme := c.Theme()
		tab := a.active()
		if tab == nil || tab.editor == nil {
			return
		}
		markdown := tab.editor.Markdown()
		isSource := sourceMode(tab)
		if markdown != a.outlineMarkdown || isSource != a.outlineSource || a.outlineHeadings == nil {
			a.outlineMarkdown, a.outlineSource = markdown, isSource
			if isSource {
				a.outlineHeadings = nativeSourceOutline(markdown)
			} else {
				a.outlineHeadings = nativeOutline(markdown)
			}
		}
		headings := a.outlineHeadings
		start, _ := tab.editor.Selection()
		active := -1
		for i, h := range headings {
			if h.at <= start {
				active = i
			}
		}
		for i, h := range headings {
			idx, heading := i, h
			mutedColor, accentColor := theme.TextMuted, theme.Accent
			ui.Box().Key(fmt.Sprintf("heading:%d", heading.at)).Style(style.Width(style.Fill)).DrawOver(func(p *ui.Painter, r ui.Rect) {
				nativeDrawOutlineRail(p, r, idx == 0, idx == len(headings)-1, idx == active, mutedColor, accentColor)
			}).Children(func() {
				indent := nativeOutlineIndent(heading.level)
				textColor := style.Palette.TextMuted
				fontSize := float32(12)
				weight := 400
				switch {
				case heading.level == 1:
					fontSize = 12.5
					weight = 500
					textColor = theme.Text.Mix(theme.TextMuted, .2)
				case heading.level >= 3:
					fontSize = 11.5
					textColor = style.Palette.TextMuted.Alpha(.9)
				}
				attrs := []style.Attr{
					style.Width(style.Fill),
					style.Height(scaledPx(nativeOutlineRowHeight)),
					style.Margin(0, 0, nativeOutlineGap, 0),
					style.Padding(6, 8, 6, indent),
					style.Radius(8),
					style.Justify(style.Start),
					style.TextColor(textColor),
					style.Cursor(style.CursorPointer),
				}
				if idx == active {
					attrs = append(attrs, style.Background(style.Palette.Accent.Alpha(.08)), style.TextColor(style.Palette.Text), style.FontWeight(600))
				} else {
					attrs = append(attrs, style.Hover(style.Background(style.Palette.Surface)))
					if weight != 400 {
						attrs = append(attrs, style.FontWeight(weight))
					}
				}
				b := ui.ButtonBase().Style(attrs...).Label("大纲：" + heading.text)
				b.Children(func() {
					ui.Text(heading.text).Style(style.FontSize(scaledNum(fontSize)), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
				})
				b.OnClick(func() {
					tab.editor.SetSelection(heading.at, heading.at)
					a.notify()
				})
			})
		}
		if len(headings) == 0 {
			nativeEmptyOutline()
		}
	})
}

func (a *nativeApp) viewDocuments() {
	c := ui.Current()
	ui.SearchField(a.navQuerySig).
		Placeholder("筛选 Markdown…").
		OnChange(func() {
			a.navQuery = a.navQuerySig.Peek()
		}).
		Label("筛选 Markdown 文件").
		Style(
			style.Height(scaledPx(30)),
			style.Width(style.Fill),
			style.FontSize(scaledNum(12)),
			style.Radius(10),
			style.BorderWidth(0),
			style.Background(func() style.Color { return nativeColors(c.Theme().Dark).switchBG }),
		)
	ui.Dynamic(func() {
		_ = a.uiRev.Get()
		query := a.navQuerySig.Get()
		a.navQuery = query
		dark := c.Theme().Dark
		// 工作区标题：左侧是带底色的文件夹图块，名称用主文字加粗，和下面的文件列表左缘对齐。
		ui.Row().Style(style.Height(scaledPx(36)), style.Margin(6, 0, 2, 0), style.Gap(2), style.Align(style.Center)).Children(func() {
			name := a.folderName
			if name == "" {
				name = "打开文件夹…"
			}
			b := ui.ButtonBase().Style(
				style.Grow(1),
				style.MinWidth(0),
				style.Height(scaledPx(36)),
				style.Radius(10),
				style.Padding(0, 8, 0, 4),
				style.Justify(style.Start),
				style.Gap(9),
				style.Cursor(style.CursorPointer),
				style.Hover(style.Background(style.Palette.Surface)),
			).Label(name)
			b.Children(func() {
				ui.Box().Style(
					style.Width(scaledPx(26)),
					style.Height(scaledPx(26)),
					style.NoShrink(true),
					style.Radius(8),
					style.Background(nativeColors(dark).switchBG),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.TextColor(style.Palette.TextMuted),
				).Children(func() {
					ui.Icon(nativeIcons["folder"]).Style(style.Width(scaledPx(14)), style.Height(scaledPx(14)))
				})
				ink := style.Palette.Text
				if a.folderName == "" {
					ink = style.Palette.TextMuted
				}
				ui.Text(name).Style(style.FontSize(scaledNum(13)), style.FontWeight(600), style.TextColor(ink), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
				if len(a.projects) > 0 {
					ui.Icon(nativeIcons["chevron-down"]).Style(style.Width(scaledPx(12)), style.Height(scaledPx(12)), style.NoShrink(true), style.TextColor(style.Palette.TextMuted))
				}
			})
			if len(a.projects) > 0 {
				projects := append([]workspace.Folder(nil), a.projects...)
				curPath := a.folderPath
				b.Menu(func(m *ui.Menu) {
					for _, proj := range projects {
						p := proj
						label := p.Name
						if p.Path == curPath {
							label = "✓ " + label
						}
						m.Item(label).OnClick(func() {
							a.switchProject(p.Path)
						})
					}
					m.Separator()
					m.Item("打开其他文件夹…").OnClick(func() { a.command("folder") })
					if curPath != "" {
						m.Item("从列表移除当前项目").OnClick(func() { a.removeProject(curPath) })
					}
				})
			} else {
				b.OnClick(func() {
					a.command("folder")
				})
			}
			if a.folderName != "" {
				nativeIconButton("search", "在工作区中搜索").Tooltip("工作区全文搜索").OnClick(func() {
					a.command("workspace-search")
				})
			}
			nativeIconButton("ellipsis", "文档导航操作").Menu(func(m *ui.Menu) {
				m.Item("打开文件…").OnClick(func() { a.command("open") })
				m.Item("打开文件夹…").OnClick(func() { a.command("folder") })
				m.Separator()
				m.Item("在工作区中搜索…").Disabled(a.folderName == "").OnClick(func() { a.command("workspace-search") })
				m.Item("在工作区新建文档…").Disabled(a.folderName == "").OnClick(func() { a.command("new-file") })
				m.Item("在工作区新建文件夹…").Disabled(a.folderName == "").OnClick(func() { a.command("new-folder") })
				m.Item("刷新").OnClick(func() { a.reloadNavigation() })
			})
		})
		var matched map[string]bool
		if q := strings.TrimSpace(query); q != "" {
			matched = a.matchedTreePaths(strings.ToLower(q))
		}
		a.viewTree(a.tree, 0, matched)
	})
}

// matchedTreePaths 缓存 (treeGen, 树切片, lowerQuery) 对应的过滤结果，避免每帧重复递归与转小写。
func (a *nativeApp) matchedTreePaths(lowerQuery string) map[string]bool {
	gen := a.treeGen.Load()
	var ptr *workspace.Node
	if len(a.tree) > 0 {
		ptr = &a.tree[0]
	}
	if a.navFilterMap != nil && a.navTreeGen == gen && a.navTreePtr == ptr && a.navTreeLen == len(a.tree) && a.navFilterKey == lowerQuery {
		return a.navFilterMap
	}
	matched := make(map[string]bool)
	collectTreeMatches(a.tree, lowerQuery, matched)
	a.navTreeGen = gen
	a.navTreePtr = ptr
	a.navTreeLen = len(a.tree)
	a.navFilterKey = lowerQuery
	a.navFilterMap = matched
	return matched
}

func collectTreeMatches(nodes []workspace.Node, lowerQuery string, out map[string]bool) bool {
	any := false
	for _, n := range nodes {
		childHit := false
		if len(n.Children) > 0 {
			childHit = collectTreeMatches(n.Children, lowerQuery, out)
		}
		if strings.Contains(strings.ToLower(n.Name), lowerQuery) || childHit {
			out[n.Path] = true
			any = true
		}
	}
	return any
}

func nativeNavigationItem(name string, inset float32) ui.Element {
	b := ui.ButtonBase().Style(
		style.Width(style.Fill),
		style.Height(scaledPx(32)),
		style.Radius(10),
		style.Padding(4, 8, 4, inset),
		style.Justify(style.Start),
		style.Gap(6),
		style.TextColor(style.Palette.TextMuted),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(style.Palette.Surface)),
	).Label(name)
	b.Children(func() {
		ui.Icon(nativeIcons["file-text"]).Style(style.Width(scaledPx(14)), style.Height(scaledPx(14)), style.NoShrink(true))
		ui.Text(name).Style(style.FontSize(scaledNum(13)), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
	})
	return b
}

func (a *nativeApp) viewTree(nodes []workspace.Node, depth int, matched map[string]bool) {
	filtering := matched != nil
	for _, node := range nodes {
		current := node
		if filtering && !matched[current.Path] {
			continue
		}
		ui.Box().Key("tree:" + current.Path).Style(style.Width(style.Fill)).Children(func() {
			if !current.Directory {
				nativeNavigationItem(current.Name, float32(8+depth*12)).ContextMenu(a.treeMenu(current)).OnClick(func() {
					a.openWorkspace(current.Path)
				})
				return
			}
			open := filtering || a.openDirs[current.Path]
			icon := "chevron-right"
			if open {
				icon = "chevron-down"
			}
			b := ui.ButtonBase().Style(
				style.Width(style.Fill),
				style.Height(scaledPx(32)),
				style.Radius(10),
				style.Padding(4, 8, 4, float32(8+depth*12)),
				style.Justify(style.Start),
				style.Gap(6),
				style.TextColor(style.Palette.TextMuted),
				style.Cursor(style.CursorPointer),
				style.Hover(style.Background(style.Palette.Surface)),
			).Label(current.Name)
			b.Children(func() {
				ui.Icon(nativeIcons[icon]).Style(style.Width(scaledPx(12)), style.Height(scaledPx(12)), style.NoShrink(true))
				ui.Icon(nativeIcons["folder"]).Style(style.Width(scaledPx(14)), style.Height(scaledPx(14)), style.NoShrink(true))
				ui.Text(current.Name).Style(style.FontSize(scaledNum(13)), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			})
			b.ContextMenu(a.treeMenu(current))
			b.OnClick(func() {
				a.openDirs[current.Path] = !a.openDirs[current.Path]
				a.notify()
			})
			if open {
				a.viewTree(current.Children, depth+1, matched)
			}
		})
	}
}

func (a *nativeApp) viewEditor() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0)).Children(func() {
		ui.Show(a.findOnSig, func() {
			a.viewFind()
		})
		ui.Show(func() bool {
			_ = a.uiRev.Get()
			tab := a.active()
			return tab != nil && a.conflicts[tab.id]
		}, func() {
			a.viewConflictBanner()
		})
		ui.DynamicOn(a.editorKeySig.Get, func(key nativeEditorKey) {
			if key.ed == nil {
				ui.Text("没有打开的文档").Style(style.Padding(24))
				return
			}
			ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
				key.ed.View()
				a.viewFormatBar(key.ed)
				a.viewTableBar(key.ed)
				ui.Dynamic(func() {
					_ = a.uiRev.Get()
					if rev, ok := key.ed.(interface{ Revision() uint64 }); ok {
						_ = rev.Revision()
					}
					a.viewCodeBlockAction(key.ed)
					a.viewSlashMenu(key.ed)
				})
			})
		})
		a.viewStatus()
	})
}

// tableBarProvider 由真实编辑器实现，用于表格光标悬浮工具条。
type tableBarProvider interface {
	TableAnchor() (x, y, viewW float32, ok bool)
	TableAction(action string) bool
}

var nativeTableBarItems = []struct{ id, label, tip string }{
	{"row-below", "+行", "在下方插入行"},
	{"row-delete", "−行", "删除当前行"},
	{"col-right", "+列", "在右侧插入列"},
	{"col-delete", "−列", "删除当前列"},
	{"", "", ""},
	{"align-left", "左", "当前列左对齐"},
	{"align-center", "中", "当前列居中对齐"},
	{"align-right", "右", "当前列右对齐"},
}

// viewTableBar 在光标进入表格且无选区时于表格上方浮出极简操作条，用 ui.Show 避免闪烁。
func (a *nativeApp) viewTableBar(editor documentEditor) {
	c := ui.Current()
	provider, ok := editor.(tableBarProvider)
	if !ok {
		return
	}
	calcPos := func() (left, top float32, shown bool) {
		_ = a.uiRev.Get()
		if rev, ok := editor.(interface{ Revision() uint64 }); ok {
			_ = rev.Revision()
		}
		if a.reading {
			return 0, 0, false
		}
		x, y, viewW, ok := provider.TableAnchor()
		if !ok {
			return 0, 0, false
		}
		const barW = float32(256)
		left = max(8, min(x, viewW-barW-8))
		top = max(6, y-38)
		return left, top, true
	}
	ui.Show(func() bool {
		_, _, shown := calcPos()
		return shown
	}, func() {
		bar := ui.Row().Style(
			style.Position(style.Absolute),
			style.Dynamic(func() style.Attr {
				left, top, _ := calcPos()
				bg, shadow := style.Palette.Background, style.Hex("#7052392e")
				if c.Theme().Dark {
					bg, shadow = style.Hex("#35322f"), style.Hex("#00000066")
				}
				return style.Of(
					style.Left(left),
					style.Top(top),
					style.Background(bg),
					style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: shadow}),
				)
			}),
			style.Padding(4, 6),
			style.Gap(2),
			style.Align(style.Center),
			style.Radius(8),
			ui.Animate(uiFloatTransition),
			style.Enter(style.Opacity(0), style.Y(4)),
			style.Exit(style.Opacity(0), style.Y(3)),
		).Label("表格工具条")
		bar.Children(func() {
			for _, item := range nativeTableBarItems {
				if item.id == "" {
					ui.Box().Style(style.Width(1), style.Height(14), style.Margin(0, 3), style.Background(style.Palette.Border))
					continue
				}
				act := item
				b := ui.ButtonBase().Style(
					style.Height(24),
					style.Padding(0, 6),
					style.Radius(6),
					style.TextColor(style.Palette.TextMuted),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(style.Palette.Surface), style.TextColor(style.Palette.Text)),
				).Label(act.tip).Tooltip(act.tip)
				b.Children(func() {
					ui.Text(act.label).Style(style.FontSize(scaledNum(11)), style.FontWeight(500))
				})
				b.OnClick(func() {
					if provider.TableAction(act.id) {
						a.syncEditor(a.active())
						a.notify()
					}
					if f, ok := editor.(interface{ Focus() }); ok {
						f.Focus()
					}
				})
			}
		})
	})
}

// selectionAnchorer 由真实编辑器实现，报告选区起点在编辑区内的位置。
type selectionAnchorer interface {
	SelectionAnchor() (x, y, lineH, viewW float32, ok bool)
}

// nativeFormatBar 是选区浮动格式栏的按钮顺序。
var nativeFormatBar = []struct{ id, label, icon string }{
	{"bold", "加粗", "bold"}, {"italic", "斜体", "italic"}, {"strike", "删除线", "strikethrough"}, {"code", "行内代码", "code"},
	{"heading1", "一级标题", "heading-1"}, {"heading2", "二级标题", "heading-2"}, {"heading3", "三级标题", "heading-3"},
	{"bullet", "无序列表", "list"}, {"ordered", "有序列表", "list-ordered"}, {"task", "任务列表", "list-checks"}, {"quote", "引用", "quote"},
	{"link", "链接", "link"}, {"image", "图片", "image"}, {"table", "表格", "table"}, {"codeblock", "代码块", "square-code"}, {"hr", "分隔线", "minus"},
}

type codeBlockActionProvider interface {
	CodeBlockAction() (rightX, topY float32, lang, code string, ok bool)
}

// viewCodeBlockAction 在悬停的代码块右上角浮出语言标识与一键复制按钮。
func (a *nativeApp) viewCodeBlockAction(editor documentEditor) {
	provider, ok := editor.(codeBlockActionProvider)
	if !ok {
		return
	}
	rightX, topY, lang, code, shown := provider.CodeBlockAction()
	if !shown || code == "" {
		return
	}
	c := ui.Current()
	bg := style.Palette.Background.Alpha(.9)
	if c.Theme().Dark {
		bg = style.Hex("#2e2b28e6")
	}
	pillW := float32(34)
	if lang != "" {
		pillW += float32(len(lang))*7 + 12
	}
	left := max(8, rightX-pillW-8)
	pill := ui.Row().Style(
		style.Position(style.Absolute),
		style.Left(left),
		style.Top(topY),
		style.Padding(2, 4, 2, 8),
		style.Gap(4),
		style.Align(style.Center),
		style.Radius(7),
		style.Background(bg),
	).Label("代码块操作")
	if lang == "" {
		pill.Style(style.Padding(2, 4))
	}
	pill.Children(func() {
		if lang != "" {
			ui.Text(lang).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(10)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
		}
		copyBtn := nativeIconButton("copy", "复制代码").Style(style.Width(24), style.Height(24), style.Radius(6))
		copyBtn.OnClick(func() {
			mygo.Clipboard.WriteText(code)
			a.notice = "已复制代码"
			a.notify()
		})
	})
}

// viewFormatBar 只在选中文字后浮出，贴在选区上方；放不下时落到选区下方。
// 用 ui.Show 控制显隐并响应式更新坐标，避免 uiRev/Revision 变化时反复重建并重播入场动画导致闪烁。
func (a *nativeApp) viewFormatBar(editor documentEditor) {
	c := ui.Current()
	anchor, ok := editor.(selectionAnchorer)
	if !ok {
		return
	}
	watchRev := func() {
		_ = a.uiRev.Get()
		if rev, ok := editor.(interface{ Revision() uint64 }); ok {
			_ = rev.Revision()
		}
	}
	calcPos := func() (left, top float32, shown bool) {
		watchRev()
		if a.reading {
			return 0, 0, false
		}
		x, y, lineH, viewW, ok := anchor.SelectionAnchor()
		if !ok {
			return 0, 0, false
		}
		barW := float32(560)
		if a.settings.AI.Enabled {
			barW += 42
		}
		const barH = 46
		left = max(8, min(x-12, viewW-barW-8))
		top = y - barH - 6
		if top < 6 {
			top = y + lineH + 6
		}
		return left, top, true
	}
	ui.Show(func() bool {
		_, _, shown := calcPos()
		return shown
	}, func() {
		bar := ui.Row().Style(
			style.Position(style.Absolute),
			style.Dynamic(func() style.Attr {
				left, top, _ := calcPos()
				bg, shadow := style.Palette.Background, style.Hex("#7052392e")
				if c.Theme().Dark {
					bg, shadow = style.Hex("#35322f"), style.Hex("#00000066")
				}
				return style.Of(
					style.Left(left),
					style.Top(top),
					style.Background(bg),
					style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: 0, Color: shadow}),
				)
			}),
			style.Padding(6, 8),
			style.Gap(2),
			style.Align(style.Center),
			style.Radius(9),
			ui.Animate(uiFloatTransition),
			style.Enter(style.Opacity(0), style.Y(6)),
			style.Exit(style.Opacity(0), style.Y(4)),
		).Label("格式工具栏")
		bar.Children(func() {
			for _, item := range nativeFormatBar {
				id := item.id
				nativeIconButton(item.icon, item.label).Style(style.Width(32), style.Height(32)).OnClick(func() {
					a.command(id)
					// 点按钮会带走键盘焦点，格式生效后交还给正文。
					if f, ok := editor.(interface{ Focus() }); ok {
						f.Focus()
					}
				})
			}
			ui.Show(a.aiEnabledSig.Get, func() {
				ui.Box().Style(style.Width(1), style.Height(18), style.Margin(0, 4), style.Background(style.Palette.Border))
				nativeIconButton("sparkles", "AI 改写").Tooltip("AI 润色 / 改写").Style(style.Width(32), style.Height(32), style.TextColor(style.Palette.Accent)).OnClick(func() {
					a.openAIRewrite(editor)
				})
			})
		})
	})
}

func (a *nativeApp) viewConflictBanner() {
	ui.Row().Style(
		style.Padding(6, 16),
		style.Gap(10),
		style.Align(style.Center),
		style.Background(style.Palette.Surface),
		ui.Animate(uiBarTransition),
		style.Enter(style.Opacity(0), style.Y(-6)),
		style.Exit(style.Opacity(0), style.Y(-4)),
	).Label("文件冲突提示").Children(func() {
		ui.Text("磁盘文件已被外部修改，当前标签有未保存改动。").Style(style.FontSize(scaledNum(12)), style.TextColor(style.Palette.Text), style.Grow(1), style.MinWidth(0))
		nativeTextButton("重新加载").OnClick(func() {
			a.reloadActive(true)
		})
		nativeTextButton("另存为").OnClick(func() {
			a.command("save-as")
		})
		nativeIconButton("x", "忽略冲突提示").OnClick(func() {
			if tab := a.active(); tab != nil {
				delete(a.conflicts, tab.id)
				a.notify()
			}
		})
	})
}

func (a *nativeApp) viewFind() {
	ui.Row().Style(
		style.Padding(4, 12),
		style.Gap(6),
		style.Align(style.Center),
		style.Background(style.Palette.Surface),
		ui.Animate(uiBarTransition),
		style.Enter(style.Opacity(0), style.Y(-6)),
		style.Exit(style.Opacity(0), style.Y(-4)),
	).Children(func() {
		searchField := ui.SearchField(a.findQuerySig).
			OnChange(func() {
				a.findQuery = a.findQuerySig.Peek()
				a.runFind()
			}).
			OnSubmit(func() {
				a.findQuery = a.findQuerySig.Peek()
				a.runFindDir(1)
			}).
			Label("查找")
		searchField.Style(style.Height(scaledPx(30)), style.Grow(1), style.MinWidth(0), style.BorderWidth(0), style.Radius(8), style.Background(style.Palette.Background))
		searchField.OnKey(func(k ui.KeyEvent) bool {
			if k.Key == ui.KeyEnter && k.Mods == ui.Shift {
				a.findQuery = a.findQuerySig.Peek()
				a.runFindDir(-1)
				return true
			}
			return false
		})
		caseBtn := ui.ButtonBase().Style(
			style.Width(scaledPx(26)),
			style.Height(scaledPx(26)),
			style.NoShrink(true),
			style.Radius(7),
			style.Cursor(style.CursorPointer),
			style.Dynamic(func() style.Attr {
				_ = a.uiRev.Get()
				if a.findCase {
					return style.Of(style.Background(style.Palette.Accent.Alpha(.15)), style.TextColor(style.Palette.Accent))
				}
				return style.Of(style.TextColor(style.Palette.TextMuted), style.Hover(style.Background(style.Palette.Background), style.TextColor(style.Palette.Text)))
			}),
		).Label("区分大小写").Tooltip("区分大小写")
		caseBtn.Children(func() {
			ui.Text("Aa").Style(style.FontSize(scaledNum(11)), style.FontWeight(600))
		})
		caseBtn.OnClick(func() {
			a.findCase = !a.findCase
			a.findQuery = a.findQuerySig.Peek()
			a.runFind()
		})
		ui.Show(func() bool { _ = a.uiRev.Get(); return a.findNote != "" }, func() {
			ui.Text(func() string { _ = a.uiRev.Get(); return a.findNote }).Style(style.FontSize(scaledNum(11)), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		})
		nativeIconButton("chevron-up", "上一个").OnClick(func() {
			a.findQuery = a.findQuerySig.Peek()
			a.runFindDir(-1)
		})
		nativeIconButton("chevron-down", "下一个").OnClick(func() {
			a.findQuery = a.findQuerySig.Peek()
			a.runFindDir(1)
		})
		// 替换框是文本输入，保持文本光标；阅读模式下不能替换，也不暗示可点击。
		replaceField := ui.TextInput(a.replaceTextSig).
			Placeholder("替换为").
			OnChange(func() { a.replaceText = a.replaceTextSig.Peek() }).
			Label("替换为").
			Style(style.Height(scaledPx(30)), style.Grow(1), style.MinWidth(0), style.BorderWidth(0), style.Radius(8), style.Background(style.Palette.Background))
		if a.findFocusReplace {
			replaceField.AutoFocus()
			a.findFocusReplace = false
		}
		replace := func(label string, all bool) {
			button := nativeTextButton(label).
				Disabled(func() bool { _ = a.uiRev.Get(); return a.reading }).
				Style(style.Dynamic(func() style.Attr {
					_ = a.uiRev.Get()
					if !a.reading {
						return style.Attr{}
					}
					return style.Of(style.Cursor(style.CursorDefault), style.Opacity(.45))
				}))
			button.OnClick(func() {
				a.findQuery = a.findQuerySig.Peek()
				a.replaceText = a.replaceTextSig.Peek()
				a.runReplace(all)
			})
		}
		replace("替换", false)
		replace("全部替换", true)
		nativeIconButton("x", "关闭查找").OnClick(func() {
			a.findOn = false
			a.notify()
		})
	})
}

// nativeWordCount 按 Markdown 原文统计字数：汉字逐字计数，其他文字和数字按连续词计数。
func nativeWordCount(markdown string) int {
	count, inWord := 0, false
	for _, r := range markdown {
		switch {
		case r < 128:
			isWord := (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
			if isWord && !inWord {
				count++
			}
			inWord = isWord
		case unicode.Is(unicode.Han, r):
			count++
			inWord = false
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			if !inWord {
				count++
			}
			inWord = true
		case !unicode.IsMark(r):
			inWord = false
		}
	}
	return count
}
type nativeDocStats struct {
	words      int
	chars      int
	han        int
	lines      int
	paragraphs int
	minutes    int
}

func computeNativeDocStats(markdown string) nativeDocStats {
	words := nativeWordCount(markdown)
	chars, han := 0, 0
	for _, r := range markdown {
		chars++
		if unicode.Is(unicode.Han, r) {
			han++
		}
	}
	lines := 0
	if markdown != "" {
		lines = strings.Count(markdown, "\n") + 1
	}
	paragraphs := 0
	inPara := false
	for _, ln := range strings.Split(markdown, "\n") {
		if strings.TrimSpace(ln) != "" {
			if !inPara {
				paragraphs++
				inPara = true
			}
		} else {
			inPara = false
		}
	}
	return nativeDocStats{
		words:      words,
		chars:      chars,
		han:        han,
		lines:      lines,
		paragraphs: paragraphs,
		minutes:    max(1, (words+299)/300),
	}
}

func buildMarkdownTOC(markdown string) string {
	headings := nativeOutline(markdown)
	if len(headings) == 0 {
		return ""
	}
	minLevel := headings[0].level
	for _, h := range headings[1:] {
		if h.level < minLevel {
			minLevel = h.level
		}
	}
	var sb strings.Builder
	for i, h := range headings {
		if i > 0 {
			sb.WriteByte('\n')
		}
		indent := strings.Repeat("  ", max(0, h.level-minLevel))
		sb.WriteString(indent)
		sb.WriteString("- ")
		sb.WriteString(strings.TrimSpace(h.text))
	}
	return sb.String()
}

func (a *nativeApp) viewStatus() {
	ui.Dynamic(func() {
		_ = a.uiRev.Get()
		_ = a.editorKeySig.Get()
		a.watchActiveEditorRev()
		tab := a.active()
		count := 0
		selWords := 0
		curMD := ""
		status := "就绪"
		if tab != nil && tab.editor != nil {
			// 字数随原文缓存，避免每次重新扫描整篇文档。
			markdown := tab.editor.Markdown()
			curMD = markdown
			if markdown != a.statsMarkdown || a.statsWords < 0 {
				a.statsMarkdown, a.statsWords = markdown, nativeWordCount(markdown)
			}
			count = a.statsWords
			if sel, ok := tab.editor.(interface{ SelectedMarkdown() string }); ok {
				if picked := sel.SelectedMarkdown(); picked != "" {
					selWords = nativeWordCount(picked)
				}
			}
			doc, _ := a.document(tab.id)
			status = "已保存"
			if doc.Path == "" {
				status = "未保存"
			}
			if doc.Dirty || a.pendingEdit(tab) {
				status = "未保存"
			}
			if a.saving[tab.id] {
				status = "正在保存…"
			}
			if a.conflicts[tab.id] {
				status = "文件冲突，请另存为"
			}
		}
		ui.Row().Style(style.Height(scaledPx(34)), style.Padding(0, 24), style.Gap(12), style.Align(style.Center), style.FontSize(scaledNum(11)), style.TextColor(style.Palette.TextMuted)).Label("状态栏").Children(func() {
			wordLabel := fmt.Sprintf("%d 字", count)
			if selWords > 0 {
				wordLabel = fmt.Sprintf("已选 %d / %d 字", selWords, count)
			}
			statsBtn := ui.ButtonBase().Style(
				style.Padding(3, 6),
				style.Radius(6),
				style.Gap(12),
				style.Align(style.Center),
				style.Cursor(style.CursorPointer),
				style.Hover(style.Background(style.Palette.Surface), style.TextColor(style.Palette.Text)),
			).Label("文档字数统计").Tooltip("点击查看详细统计与目录")
			statsBtn.Children(func() {
				ui.Text(wordLabel)
				ui.Text(fmt.Sprintf("%d 分钟阅读", max(1, (count+299)/300)))
			})
			mdSnap := curMD
			statsBtn.Menu(func(m *ui.Menu) {
				st := computeNativeDocStats(mdSnap)
				m.Item(fmt.Sprintf("总字数：%d", st.words)).Disabled(true)
				m.Item(fmt.Sprintf("字符数：%d（汉字 %d）", st.chars, st.han)).Disabled(true)
				m.Item(fmt.Sprintf("段落数：%d · 行数：%d", st.paragraphs, st.lines)).Disabled(true)
				m.Item(fmt.Sprintf("预计阅读：%d 分钟", st.minutes)).Disabled(true)
				toc := buildMarkdownTOC(mdSnap)
				m.Separator()
				m.Item("复制 Markdown 目录").Disabled(toc == "").OnClick(func() {
					mygo.Clipboard.WriteText(toc)
					a.notice = "已复制文档目录"
					a.notify()
				})
			})
			ui.Spacer()
			ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
				ui.Text(status)
				ui.Text("UTF-8")
				// 按钮用图标表达原位编辑与源码切换，悬停显示说明，阅读状态单独标注。
				inSource := sourceMode(tab)
				mode, tip := "• 原位编辑", "切换到源码模式"
				toggleColor := style.Palette.TextMuted
				if inSource {
					mode, tip = "• 源码模式", "返回原位编辑"
					toggleColor = style.Palette.Accent
				}
				if a.reading {
					if inSource {
						mode = "• 源码只读"
					} else {
						mode = "• 阅读模式"
					}
				}
				ui.Text(mode)
				toggle := ui.ButtonBase().Style(
					style.Width(scaledPx(24)),
					style.Height(scaledPx(24)),
					style.Radius(6),
					style.TextColor(toggleColor),
					style.Cursor(style.CursorPointer),
					ui.Animate(uiColorTransition),
					style.Hover(style.Background(style.Palette.Surface), style.TextColor(style.Palette.Text)),
				).Label("切换原位编辑与源码").Tooltip(tip)
				toggle.Children(func() {
					ui.Icon(nativeIcons["code-xml"]).Style(style.Width(scaledPx(14)), style.Height(scaledPx(14)))
				})
				toggle.OnClick(func() {
					a.command("source")
				})
			})
		})
	})
}

// 图标路径取自项目安装的 lucide，沿用其 ISC 授权。
var nativeIcons = map[string]*ui.SVG{
	"square-pen":         ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.375 2.625a1 1 0 0 1 3 3l-9.013 9.014a2 2 0 0 1-.853.505l-2.873.84a.5.5 0 0 1-.62-.62l.84-2.873a2 2 0 0 1 .506-.852z"/></svg>`)),
	"sun":                ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/></svg>`)),
	"command":            ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M15 6v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3"/></svg>`)),
	"sliders-horizontal": ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M10 5H3"/><path d="M12 19H3"/><path d="M14 3v4"/><path d="M16 17v4"/><path d="M21 12h-9"/><path d="M21 19h-5"/><path d="M21 5h-7"/><path d="M8 10v4"/><path d="M8 12H3"/></svg>`)),
	"check":              ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg>`)),
	"monitor":            ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect width="20" height="14" x="2" y="3" rx="2"/><line x1="8" x2="16" y1="21" y2="21"/><line x1="12" x2="12" y1="17" y2="21"/></svg>`)),
	"heading-1":          ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12h8"/><path d="M4 18V6"/><path d="M12 18V6"/><path d="m17 12 3-2v8"/></svg>`)),
	"heading-2":          ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12h8"/><path d="M4 18V6"/><path d="M12 18V6"/><path d="M21 18h-4c0-4 4-3 4-6 0-1.5-2-2.5-4-1"/></svg>`)),
	"heading-3":          ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12h8"/><path d="M4 18V6"/><path d="M12 18V6"/><path d="M17.5 10.5c1.7-1 3.5 0 3.5 1.5a2 2 0 0 1-2 2"/><path d="M17 17.5c2 1.5 4 .3 4-1.5a2 2 0 0 0-2-2"/></svg>`)),
	"list-ordered":       ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M11 5h10"/><path d="M11 12h10"/><path d="M11 19h10"/><path d="M4 4h1v5"/><path d="M4 9h2"/><path d="M6.5 20H3.4c0-1 2.6-1.925 2.6-3.5a1.5 1.5 0 0 0-2.6-1.02"/></svg>`)),
	"table":              ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v18"/><rect width="18" height="18" x="3" y="3" rx="2"/><path d="M3 9h18"/><path d="M3 15h18"/></svg>`)),
	"square-code":        ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="m10 9-3 3 3 3"/><path d="m14 15 3-3-3-3"/><rect x="3" y="3" width="18" height="18" rx="2"/></svg>`)),
	"minus":              ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/></svg>`)),
	"refresh-cw":         ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/></svg>`)),
	"folder-plus":        ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M12 10v6"/><path d="M9 13h6"/><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/></svg>`)),
	"file-plus":          ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z"/><path d="M14 2v5a1 1 0 0 0 1 1h5"/><path d="M9 15h6"/><path d="M12 18v-6"/></svg>`)),
	"download":           ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M12 15V3"/><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/></svg>`)),
	"code-xml":           ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="m18 16 4-4-4-4"/><path d="m6 8-4 4 4 4"/><path d="m14.5 4-5 16"/></svg>`)),
	"leaf":               ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M11 20a10 10 0 0010-10 25.9 25.9 0 00-1.04-7.281 1 1 0 00-1.755-.325C15.833 5.5 13 5.5 9.8 6.1A7 7 0 0011 20"/><path d="M2 21a5 5 0 012.911-4.544C7.613 15.212 8.351 15.24 11 13"/></svg>`)),
	"panel-left":         ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/></svg>`)),
	"file-text":          ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z"/><path d="M14 2v5a1 1 0 0 0 1 1h5"/><path d="M10 9H8"/><path d="M16 13H8"/><path d="M16 17H8"/></svg>`)),
	"plus":               ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/><path d="M12 5v14"/></svg>`)),
	"x":                  ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`)),
	"ellipsis":           ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/></svg>`)),
	"settings":           ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M9.671 4.136a2.34 2.34 0 0 1 4.659 0 2.34 2.34 0 0 0 3.319 1.915 2.34 2.34 0 0 1 2.33 4.033 2.34 2.34 0 0 0 0 3.831 2.34 2.34 0 0 1-2.33 4.033 2.34 2.34 0 0 0-3.319 1.915 2.34 2.34 0 0 1-4.659 0 2.34 2.34 0 0 0-3.32-1.915 2.34 2.34 0 0 1-2.33-4.033 2.34 2.34 0 0 0 0-3.831A2.34 2.34 0 0 1 6.35 6.051a2.34 2.34 0 0 0 3.319-1.915"/><circle cx="12" cy="12" r="3"/></svg>`)),
	"folder":             ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/></svg>`)),
	"chevron-right":      ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="m9 18 6-6-6-6"/></svg>`)),
	"chevron-up":         ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="m18 15-6-6-6 6"/></svg>`)),
	"chevron-down":       ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`)),
	"search":             ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="m21 21-4.34-4.34"/><circle cx="11" cy="11" r="8"/></svg>`)),
	"bold":               ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M6 12h9a4 4 0 0 1 0 8H7a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1h7a4 4 0 0 1 0 8"/></svg>`)),
	"italic":             ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><line x1="19" x2="10" y1="4" y2="4"/><line x1="14" x2="5" y1="20" y2="20"/><line x1="15" x2="9" y1="4" y2="20"/></svg>`)),
	"strikethrough":      ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M16 4H9a3 3 0 0 0-2.83 4"/><path d="M14 12a4 4 0 0 1 0 8H6"/><line x1="4" x2="20" y1="12" y2="12"/></svg>`)),
	"code":               ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="m16 18 6-6-6-6"/><path d="m8 6-6 6 6 6"/></svg>`)),
	"heading":            ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M6 12h12"/><path d="M6 20V4"/><path d="M18 20V4"/></svg>`)),
	"quote":              ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M16 3a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2 1 1 0 0 1 1 1v1a2 2 0 0 1-2 2 1 1 0 0 0-1 1v2a1 1 0 0 0 1 1 6 6 0 0 0 6-6V5a2 2 0 0 0-2-2z"/><path d="M5 3a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2 1 1 0 0 1 1 1v1a2 2 0 0 1-2 2 1 1 0 0 0-1 1v2a1 1 0 0 0 1 1 6 6 0 0 0 6-6V5a2 2 0 0 0-2-2z"/></svg>`)),
	"list":               ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3 5h.01"/><path d="M3 12h.01"/><path d="M3 19h.01"/><path d="M8 5h13"/><path d="M8 12h13"/><path d="M8 19h13"/></svg>`)),
	"list-checks":        ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M13 5h8"/><path d="M13 12h8"/><path d="M13 19h8"/><path d="m3 17 2 2 4-4"/><path d="m3 7 2 2 4-4"/></svg>`)),
	"link":               ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>`)),
	"image":              ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2" ry="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21"/></svg>`)),
	"undo":               ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7v6h6"/><path d="M21 17a9 9 0 0 0-9-9 9 9 0 0 0-6 2.3L3 13"/></svg>`)),
	"redo":               ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M21 7v6h-6"/><path d="M3 17a9 9 0 0 1 9-9 9 9 0 0 1 6 2.3l3 2.7"/></svg>`)),
	"arrow-left":         ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="m12 19-7-7 7-7"/><path d="M19 12H5"/></svg>`)),
	"moon":               ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401"/></svg>`)),
	"copy":               ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/></svg>`)),
	"eye":                ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0"/><circle cx="12" cy="12" r="3"/></svg>`)),
	"eye-off":            ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49"/><path d="M14.084 14.158a3 3 0 0 1-4.242-4.242"/><path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143"/><path d="m2 2 20 20"/></svg>`)),
	"sparkles":           ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M9.937 15.5A2 2 0 0 0 8.5 14.063l-6.135-1.582a.5.5 0 0 1 0-.962L8.5 9.936A2 2 0 0 0 9.937 8.5l1.582-6.135a.5.5 0 0 1 .963 0L14.063 8.5A2 2 0 0 0 15.5 9.937l6.135 1.581a.5.5 0 0 1 0 .964L15.5 14.063a2 2 0 0 0-1.437 1.437l-1.582 6.135a.5.5 0 0 1-.963 0z"/><path d="M20 3v4"/><path d="M22 5h-4"/><path d="M4 17v2"/><path d="M5 18H3"/></svg>`)),
	"plug":               ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22v-5"/><path d="M9 8V2"/><path d="M15 8V2"/><path d="M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8Z"/></svg>`)),
	"trash-2":            ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/><line x1="10" x2="10" y1="11" y2="17"/><line x1="14" x2="14" y1="11" y2="17"/></svg>`)),
}
