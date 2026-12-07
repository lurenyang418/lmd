package desktop

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/exporttheme"
)

var (
	exportThemeIDs     []string
	exportThemeLabels  []string
	exportPageSizeIDs  = []string{exporttheme.PageA4, exporttheme.PageA5, exporttheme.PageLetter}
	exportPageLabels   = []string{"A4", "A5", "Letter"}
	exportOrientLabels = []string{"纵向", "横向"}
	exportMarginIDs    = []string{exporttheme.MarginCompact, exporttheme.MarginStandard, exporttheme.MarginWide}
	exportMarginLabels = []string{"紧凑", "标准", "宽裕"}
	customFontLabels   = []string{"衬线体", "无衬线"}
)

func init() {
	presets := exporttheme.Presets()
	exportThemeIDs = make([]string, len(presets))
	exportThemeLabels = make([]string, len(presets))
	for i, p := range presets {
		exportThemeIDs[i] = p.ID
		exportThemeLabels[i] = p.Name
	}
}

func (a *nativeApp) exportThemeOptions() (ids, labels []string) {
	ids = make([]string, 0, len(exportThemeIDs)+len(a.customExportThemes))
	labels = make([]string, 0, len(exportThemeLabels)+len(a.customExportThemes))
	ids = append(ids, exportThemeIDs...)
	labels = append(labels, exportThemeLabels...)
	for _, t := range a.customExportThemes {
		ids = append(ids, t.ID)
		labels = append(labels, t.Name+"（自定义）")
	}
	return ids, labels
}

func (a *nativeApp) openExportDialog(format string) {
	if tab := a.active(); tab == nil || tab.editor == nil {
		return
	}
	a.exportFormat = format
	a.exportDraft = a.settings.Export.Normalized()
	a.exportOpen = true
	a.notify()
}

func (a *nativeApp) openCustomThemeEditor(edit *exporttheme.Theme) {
	a.customThemeStatus = ""
	if edit == nil {
		base := exporttheme.Resolve(exporttheme.DefaultConfig(), false)
		a.customThemeEditID = ""
		a.customThemeName = ""
		a.customThemePaper = base.Paper
		a.customThemeInk = base.Ink
		a.customThemeAccent = base.Accent
		a.customThemeCodeBG = base.CodeSurface
		a.customThemeSans = false
		a.customThemeMono = false
	} else {
		a.customThemeEditID = edit.ID
		a.customThemeName = edit.Name
		a.customThemePaper = edit.Paper
		a.customThemeInk = edit.Ink
		a.customThemeAccent = edit.Accent
		a.customThemeCodeBG = edit.CodeSurface
		a.customThemeSans = strings.Contains(strings.ToLower(edit.BodyFont), "sans-serif")
		a.customThemeMono = edit.Monochrome
	}
	a.customThemeOpen = true
	a.notify()
}

func (a *nativeApp) saveCustomThemeDraft() bool {
	id := a.customThemeEditID
	if id == "" {
		id = exporttheme.MakeCustomThemeID(a.customThemeName, a.customExportThemes)
	}
	fontKind := "serif"
	if a.customThemeSans {
		fontKind = "sans"
	}
	candidate := exporttheme.Theme{
		ID:          id,
		Name:        a.customThemeName,
		Paper:       a.customThemePaper,
		Ink:         a.customThemeInk,
		Heading:     a.customThemeInk,
		Accent:      a.customThemeAccent,
		Surface:     a.customThemeCodeBG,
		CodeSurface: a.customThemeCodeBG,
		Callout:     a.customThemeCodeBG,
		Rule:        a.customThemeAccent,
		BodyFont:    exporttheme.BodyFontPreset(fontKind),
		HeadingFont: exporttheme.BodyFontPreset(fontKind),
		Monochrome:  a.customThemeMono,
	}
	clean, err := exporttheme.ValidateCustomTheme(candidate)
	if err != nil {
		a.customThemeStatus = err.Error()
		a.notify()
		return false
	}
	replaced := false
	for i := range a.customExportThemes {
		if a.customExportThemes[i].ID == clean.ID {
			a.customExportThemes[i] = clean
			replaced = true
			break
		}
	}
	if !replaced {
		a.customExportThemes = append(a.customExportThemes, clean)
	}
	a.persistCustomExportThemes()
	a.changeSettings(func(s *nativeSettings) { s.Export.Theme = clean.ID })
	a.customThemeOpen = false
	a.customThemeStatus = ""
	a.notice = "已保存自定义导出主题：" + clean.Name
	a.notify()
	return true
}

func (a *nativeApp) deleteCustomTheme(id string) {
	kept := make([]exporttheme.Theme, 0, len(a.customExportThemes))
	for _, t := range a.customExportThemes {
		if t.ID != id {
			kept = append(kept, t)
		}
	}
	a.customExportThemes = kept
	a.persistCustomExportThemes()
	if a.settings.Export.Theme == id {
		a.changeSettings(func(s *nativeSettings) { s.Export.Theme = exporttheme.ThemeDefault })
	}
	a.notice = "已删除自定义主题"
	a.notify()
}

func (a *nativeApp) importCustomThemeDialog() {
	win := a.window()
	existing := append([]exporttheme.Theme(nil), a.customExportThemes...)
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win, Title: "导入导出主题",
			Filters: []mygo.FileFilter{{Name: "导出主题 JSON", Extensions: []string{"json"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		raw, readErr := os.ReadFile(paths[0])
		if readErr != nil {
			a.update(func() { a.notice = "读取主题文件失败：" + readErr.Error() })
			return
		}
		imported, parseErr := exporttheme.ParseThemeFile(raw, existing)
		a.update(func() {
			if parseErr != nil {
				a.notice = "导入主题失败：" + parseErr.Error()
				return
			}
			a.customExportThemes = append(a.customExportThemes, imported)
			a.persistCustomExportThemes()
			a.changeSettings(func(s *nativeSettings) { s.Export.Theme = imported.ID })
			a.notice = "已导入主题：" + imported.Name
		})
	}()
}

func (a *nativeApp) exportCustomThemeDialog(t exporttheme.Theme) {
	win := a.window()
	go func() {
		target, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: win, Title: "导出主题配置", DefaultPath: exportName(t.Name, ".json"),
			Filters:           []mygo.FileFilter{{Name: "导出主题 JSON", Extensions: []string{"json"}}},
			CreateDirectories: true,
		})
		if err != nil || target == "" {
			return
		}
		raw, mErr := exporttheme.MarshalThemeFile(t)
		if mErr == nil {
			mErr = os.WriteFile(target, raw, 0644)
		}
		a.update(func() {
			if mErr != nil {
				a.notice = "导出主题失败：" + mErr.Error()
				return
			}
			a.notice = "已导出主题 " + filepath.Base(target)
		})
	}()
}

// viewExportThemePreview 用原生界面绘制选中导出主题的版式缩略卡，不引入 WebView。
func viewExportThemePreview(cfg exporttheme.Config, appDark bool, custom []exporttheme.Theme) {
	t := exporttheme.ResolveWithCustom(cfg, appDark, custom)
	paper := style.Hex(t.Paper)
	ink := style.Hex(t.Ink)
	heading := style.Hex(t.Heading)
	muted := style.Hex(t.Muted)
	accent := style.Hex(t.Accent)
	surface := style.Hex(t.Surface)
	codeBg := style.Hex(t.CodeSurface)
	rule := style.Hex(t.Rule)

	card := ui.Column().Style(style.Width(style.Fill), style.Padding(18, 20), style.Gap(10), style.Radius(10), style.Background(paper)).Label("导出主题预览")
	card.Children(func() {
		if cfg.ShowHeader {
			ui.Text("页眉 · 当前文档标题").Style(style.Font(t.BodyFont), style.FontSize(scaledNum(10)), style.TextColor(muted))
		}
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(t.Name).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(11)), style.TextColor(muted), style.Grow(1), style.MinWidth(0))
			orient := "纵向"
			if cfg.Landscape {
				orient = "横向"
			}
			meta := exportPageLabels[indexOf(exportPageSizeIDs, cfg.PageSize)] + " · " + orient + " · " + strconv.Itoa(int(cfg.FontSize)) + "px"
			if cfg.CoverPage {
				meta += " · 封面"
			}
			if cfg.ShowTOC {
				meta += " · 目录"
			}
			ui.Text(meta).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(10)), style.TextColor(muted))
		})
		ui.Text("文档排版示例").Style(style.Font(t.HeadingFont), style.FontSize(scaledNum(20)), style.FontWeight(style.Weight(t.HeadingWeight)), style.TextColor(heading))
		ui.Text("独立于编辑器主题，HTML 与 PDF 使用同一套纸面与字体层次。").Style(style.Font(t.BodyFont), style.FontSize(scaledNum(13)), style.LineHeight(t.LineHeight), style.TextColor(ink))
		quoteAttrs := []style.Attr{style.Width(style.Fill), style.BorderColor(rule), style.Padding(6, 12), style.Radius(6), style.BorderWidth(0, 0, 0, 3)}
		if !t.MinimalPrint {
			quoteAttrs = append(quoteAttrs, style.Background(surface))
		}
		ui.Box().Style(quoteAttrs...).Children(func() {
			ui.Text("引用块与链接样式示例").Style(style.Font(t.BodyFont), style.FontSize(scaledNum(12)), style.TextColor(muted))
		})
		codeFill := codeBg
		if t.MinimalPrint {
			codeFill = surface
		}
		ui.Box().Style(style.Width(style.Fill), style.Padding(7, 10), style.Radius(6), style.Background(codeFill)).Children(func() {
			ui.Text(`func export() { /* 代码块样式 */ }`).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(11)), style.TextColor(ink))
		})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("查看导出链接样式 ↗").Style(style.Font(t.BodyFont), style.FontSize(scaledNum(11)), style.TextColor(accent), style.Grow(1), style.MinWidth(0))
			if cfg.ShowFooter {
				ui.Text("1 / 3").Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(10)), style.TextColor(muted))
			}
		})
	})
}

func viewExportFontStepper(p settingsPalette, current float32, set func(float32)) {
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
				set(current + delta)
			})
		}
		step("减小导出字号", "−", -1, current <= exporttheme.MinFontSize)
		ui.Text(strconv.Itoa(int(current))).Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink), style.Width(scaledPx(25)), style.TextAlign(style.End)).Label("导出字号")
		ui.Text("px").Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink), style.Margin(0, 7, 0, 0))
		step("增大导出字号", "+", 1, current >= exporttheme.MaxFontSize)
	})
}

// viewSettingsExport 是设置页的「导出」分类，保存默认导出主题、自定义主题与页面设置。
func (a *nativeApp) viewSettingsExport(p settingsPalette) {
	cfg := a.settings.Export.Normalized()
	themeIDs, themeLabels := a.exportThemeOptions()
	settingsGroup(p, "导出主题", func() {
		settingsRow(p, "排版主题", "除“跟随应用”外，其他主题均独立于编辑器深浅色。", func() {
			at := indexOf(themeIDs, cfg.Theme)
			settingsSelect(p, "导出主题", themeLabels[at], scaled(168), themeLabels, func(i int) {
				a.changeSettings(func(s *nativeSettings) { s.Export.Theme = themeIDs[i] })
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Padding(4, 0, 10, 0)).Children(func() {
			viewExportThemePreview(cfg, a.exportDark(), a.customExportThemes)
		})
		ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 14, 0), style.Gap(8), style.Align(style.Center)).Children(func() {
			settingsFilled(p, "新建主题…").OnClick(func() {
				a.openCustomThemeEditor(nil)
			})
			settingsFilled(p, "导入主题…").OnClick(func() {
				a.importCustomThemeDialog()
			})
			ui.Spacer()
			settingsFilled(p, "在浏览器中预览").OnClick(func() {
				a.previewExport(cfg)
			})
		})
	})
	settingsGroup(p, "页面与字号", func() {
		settingsRow(p, "纸张尺寸", "用于 PDF 分页和图表排版宽度。", func() {
			settingsSegmented(p, exportPageLabels, indexOf(exportPageSizeIDs, cfg.PageSize), false, func(i int) {
				a.changeSettings(func(s *nativeSettings) { s.Export.PageSize = exportPageSizeIDs[i] })
			})
		})
		settingsRow(p, "页面方向", "", func() {
			selected := 0
			if cfg.Landscape {
				selected = 1
			}
			settingsSegmented(p, exportOrientLabels, selected, false, func(i int) {
				a.changeSettings(func(s *nativeSettings) { s.Export.Landscape = i == 1 })
			})
		})
		settingsRow(p, "页边距", "紧凑 10mm · 标准 15mm · 宽裕 23mm。", func() {
			settingsSegmented(p, exportMarginLabels, indexOf(exportMarginIDs, cfg.Margin), false, func(i int) {
				a.changeSettings(func(s *nativeSettings) { s.Export.Margin = exportMarginIDs[i] })
			})
		})
		settingsRow(p, "导出字号", "正文与行内公式按此字号统一排版。", func() {
			viewExportFontStepper(p, cfg.FontSize, func(next float32) {
				a.changeSettings(func(s *nativeSettings) { s.Export.FontSize = next })
			})
		})
	})
	if len(a.customExportThemes) > 0 {
		settingsGroup(p, "已保存的自定义主题", func() {
			for _, item := range a.customExportThemes {
				theme := item
				ui.Row().Key("custom-theme:"+theme.ID).Style(style.Width(style.Fill), style.Padding(8, 0), style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(16), style.Height(16), style.Radius(5), style.Background(style.Hex(theme.Paper)), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(style.Hex(theme.Accent)))
					})
					ui.Text(theme.Name).Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					settingsLink(p, "编辑").Label("编辑" + theme.Name).OnClick(func() {
						copyTheme := theme
						a.openCustomThemeEditor(&copyTheme)
					})
					settingsLink(p, "导出").Label("导出" + theme.Name).OnClick(func() {
						a.exportCustomThemeDialog(theme)
					})
					settingsLink(p, "删除").Label("删除" + theme.Name).OnClick(func() {
						a.deleteCustomTheme(theme.ID)
					})
				})
			}
		})
	}
	settingsGroup(p, "目录、封面与页眉页脚", func() {
		settingsRow(p, "自动生成目录", "在正文前按 H1–H3 标题生成可跳转目录。", func() {
			settingsToggle(p, "自动生成目录", cfg.ShowTOC, func(on bool) {
				a.changeSettings(func(s *nativeSettings) { s.Export.ShowTOC = on })
			})
		})
		settingsRow(p, "首页封面排版", "将首个一级标题排成独立封面页并自动分页进入正文。", func() {
			settingsToggle(p, "首页封面排版", cfg.CoverPage, func(on bool) {
				a.changeSettings(func(s *nativeSettings) { s.Export.CoverPage = on })
			})
		})
		settingsRow(p, "显示页眉", "在打印页顶部展示当前文档标题（依赖系统打印引擎支持）。", func() {
			settingsToggle(p, "显示页眉", cfg.ShowHeader, func(on bool) {
				a.changeSettings(func(s *nativeSettings) { s.Export.ShowHeader = on })
			})
		})
		settingsRow(p, "显示页脚页码", "在打印页底部展示页码与总页数（依赖系统打印引擎支持）。", func() {
			settingsToggle(p, "显示页脚页码", cfg.ShowFooter, func(on bool) {
				a.changeSettings(func(s *nativeSettings) { s.Export.ShowFooter = on })
			})
		})
		settingsRow(p, "首页隐藏页眉页脚", "保留文档首页或封面清爽排版。", func() {
			settingsToggle(p, "首页隐藏页眉页脚", cfg.HideFirstHeaderFooter, func(on bool) {
				a.changeSettings(func(s *nativeSettings) { s.Export.HideFirstHeaderFooter = on })
			})
		})
	})
}

// viewCustomThemeDialog 新建或编辑自定义导出主题弹窗。
func (a *nativeApp) viewCustomThemeDialog() {
	c := ui.Current()
	ui.Dialog(a.customThemeOpenSig, func(panel ui.Element) {
		p := settingsColors(c.Theme().Dark)
		title := "新建自定义导出主题"
		if a.customThemeEditID != "" {
			title = "编辑自定义导出主题"
		}
		ui.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(scaledNum(20)))
		ui.Text("颜色请填写十六进制色值（如 #faf9f5），保存后即可用于 HTML 与 PDF 导出。").Style(style.FontSize(scaledNum(12)), style.TextColor(p.muted))
		ui.Column().Style(style.Width(460), style.Gap(10), style.Margin(6, 0)).Children(func() {
			fieldRow := func(label, placeholder string, sig *ui.Signal[string], field *string) {
				ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
					ui.Text(label).Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink), style.Width(92), style.NoShrink(true))
					ui.TextInput(sig).Placeholder(placeholder).OnChange(func() {
						*field = sig.Peek()
					}).Label(label).Style(style.Height(scaledPx(30)), style.Grow(1), style.MinWidth(0))
				})
			}
			fieldRow("主题名称", "例如：技术笔记", a.customThemeNameSig, &a.customThemeName)
			fieldRow("页面背景色", "#faf9f5", a.customThemePaperSig, &a.customThemePaper)
			fieldRow("正文颜色", "#47423c", a.customThemeInkSig, &a.customThemeInk)
			fieldRow("强调与链接色", "#bd7858", a.customThemeAccentSig, &a.customThemeAccent)
			fieldRow("代码块背景", "#f1eee6", a.customThemeCodeBGSig, &a.customThemeCodeBG)
			ui.Dynamic(func() {
				_ = a.uiRev.Get()
				curP := settingsColors(c.Theme().Dark)
				settingsRow(curP, "正文字体", "", func() {
					sel := 0
					if a.customThemeSans {
						sel = 1
					}
					settingsSegmented(curP, customFontLabels, sel, false, func(i int) {
						a.customThemeSans = i == 1
						a.notify()
					})
				})
				settingsRow(curP, "单色图表", "Mermaid 图表按灰度高对比输出。", func() {
					settingsToggle(curP, "自定义主题单色图表", a.customThemeMono, func(on bool) {
						a.customThemeMono = on
						a.notify()
					})
				})
				if a.customThemeStatus != "" {
					ui.Text(a.customThemeStatus).Style(style.FontSize(scaledNum(12)), style.TextColor(curP.accent))
				}
			})
		})
		ui.Row().Style(style.Width(460), style.Gap(8), style.Justify(style.End), style.Padding(8, 0, 0, 0)).Children(func() {
			ui.Button("取消").Style(style.BorderWidth(0), style.BorderColor(style.Transparent), style.Cursor(style.CursorPointer)).OnClick(func() {
				a.customThemeOpen = false
				a.notify()
			})
			ui.PrimaryButton("保存主题").Style(style.Cursor(style.CursorPointer)).OnClick(func() {
				a.customThemeName = a.customThemeNameSig.Peek()
				a.customThemePaper = a.customThemePaperSig.Peek()
				a.customThemeInk = a.customThemeInkSig.Peek()
				a.customThemeAccent = a.customThemeAccentSig.Peek()
				a.customThemeCodeBG = a.customThemeCodeBGSig.Peek()
				a.saveCustomThemeDraft()
			})
		})
	})
}

// viewExportDialog 在导出 HTML / PDF 前弹出，允许快速确认或调整导出主题与页面设置。
func (a *nativeApp) viewExportDialog() {
	c := ui.Current()
	ui.Dialog(a.exportOpenSig, func(panel ui.Element) {
		ui.Dynamic(func() {
			_ = a.uiRev.Get()
			p := settingsColors(c.Theme().Dark)
			themeIDs, themeLabels := a.exportThemeOptions()
			title := "导出 HTML"
			actionLabel := "导出 HTML…"
			if a.exportFormat == "pdf" {
				title = "导出 PDF"
				actionLabel = "导出 PDF…"
			}
			a.exportDraft = a.exportDraft.Normalized()
			ui.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(scaledNum(20)))
			ui.Text("导出主题独立于编辑器外观，确认后会记住当前设置。").Style(style.FontSize(scaledNum(12)), style.TextColor(p.muted))
			ui.Column().Style(style.Width(460), style.Gap(8), style.Margin(6, 0)).Children(func() {
				settingsRow(p, "导出主题", "", func() {
					at := indexOf(themeIDs, a.exportDraft.Theme)
					settingsSelect(p, "弹窗导出主题", themeLabels[at], scaled(176), themeLabels, func(i int) {
						a.exportDraft.Theme = themeIDs[i]
						a.notify()
					})
				})
				viewExportThemePreview(a.exportDraft, a.exportDark(), a.customExportThemes)
				settingsRow(p, "纸张尺寸", "", func() {
					settingsSegmented(p, exportPageLabels, indexOf(exportPageSizeIDs, a.exportDraft.PageSize), false, func(i int) {
						a.exportDraft.PageSize = exportPageSizeIDs[i]
						a.notify()
					})
				})
				settingsRow(p, "页面方向", "", func() {
					selected := 0
					if a.exportDraft.Landscape {
						selected = 1
					}
					settingsSegmented(p, exportOrientLabels, selected, false, func(i int) {
						a.exportDraft.Landscape = i == 1
						a.notify()
					})
				})
				settingsRow(p, "页边距", "", func() {
					settingsSegmented(p, exportMarginLabels, indexOf(exportMarginIDs, a.exportDraft.Margin), false, func(i int) {
						a.exportDraft.Margin = exportMarginIDs[i]
						a.notify()
					})
				})
				settingsRow(p, "导出字号", "", func() {
					viewExportFontStepper(p, a.exportDraft.FontSize, func(next float32) {
						a.exportDraft.FontSize = next
						a.notify()
					})
				})
				ui.Row().Style(style.Width(style.Fill), style.Padding(2, 0), style.Gap(16), style.Align(style.Center)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						settingsToggle(p, "弹窗自动目录", a.exportDraft.ShowTOC, func(on bool) {
							a.exportDraft.ShowTOC = on
							a.notify()
						})
						ui.Text("目录").Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink))
					})
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						settingsToggle(p, "弹窗封面页", a.exportDraft.CoverPage, func(on bool) {
							a.exportDraft.CoverPage = on
							a.notify()
						})
						ui.Text("封面页").Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink))
					})
				})
				ui.Row().Style(style.Width(style.Fill), style.Padding(2, 0), style.Gap(16), style.Align(style.Center)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						settingsToggle(p, "弹窗显示页眉", a.exportDraft.ShowHeader, func(on bool) {
							a.exportDraft.ShowHeader = on
							a.notify()
						})
						ui.Text("页眉").Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink))
					})
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						settingsToggle(p, "弹窗显示页脚", a.exportDraft.ShowFooter, func(on bool) {
							a.exportDraft.ShowFooter = on
							a.notify()
						})
						ui.Text("页脚页码").Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink))
					})
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						settingsToggle(p, "弹窗首页隐藏", a.exportDraft.HideFirstHeaderFooter, func(on bool) {
							a.exportDraft.HideFirstHeaderFooter = on
							a.notify()
						})
						ui.Text("首页隐藏").Style(style.FontSize(scaledNum(12)), style.TextColor(p.ink))
					})
				})
			})
			ui.Row().Style(style.Width(460), style.Gap(8), style.Align(style.Center), style.Padding(8, 0, 0, 0)).Children(func() {
				settingsFilled(p, "浏览器预览").OnClick(func() {
					a.previewExport(a.exportDraft)
				})
				ui.Spacer()
				ui.Button("取消").Style(style.BorderWidth(0), style.BorderColor(style.Transparent), style.Cursor(style.CursorPointer)).OnClick(func() {
					a.exportOpen = false
					a.notify()
				})
				ui.PrimaryButton(actionLabel).Style(style.Cursor(style.CursorPointer)).OnClick(func() {
					chosen := a.exportDraft.Normalized()
					format := a.exportFormat
					a.exportOpen = false
					a.changeSettings(func(s *nativeSettings) { s.Export = chosen })
					if format == "pdf" {
						a.runExportPDF(chosen)
					} else {
						a.runExportHTML(chosen)
					}
				})
			})
		})
	})
}
