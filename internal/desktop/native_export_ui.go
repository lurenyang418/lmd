package desktop

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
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
func viewExportThemePreview(c *ui.Context, cfg exporttheme.Config, appDark bool, custom []exporttheme.Theme) {
	t := exporttheme.ResolveWithCustom(cfg, appDark, custom)
	paper := ui.Hex(t.Paper)
	ink := ui.Hex(t.Ink)
	heading := ui.Hex(t.Heading)
	muted := ui.Hex(t.Muted)
	accent := ui.Hex(t.Accent)
	surface := ui.Hex(t.Surface)
	codeBg := ui.Hex(t.CodeSurface)
	rule := ui.Hex(t.Rule)

	card := ui.Column(c).FillWidth().Padding(18, 20).Gap(10).Radius(10).Background(paper).Label("导出主题预览")
	card.Children(func() {
		if cfg.ShowHeader {
			ui.Text(c, "页眉 · 当前文档标题").Font(t.BodyFont).FontSize(scaled(c, 10)).TextColor(muted)
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, t.Name).Font(sourceFontFamily).FontSize(scaled(c, 11)).TextColor(muted).Grow(1).MinWidth(0)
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
			ui.Text(c, meta).Font(sourceFontFamily).FontSize(scaled(c, 10)).TextColor(muted)
		})
		ui.Text(c, "文档排版示例").Font(t.HeadingFont).FontSize(scaled(c, 20)).FontWeight(t.HeadingWeight).TextColor(heading)
		ui.Text(c, "独立于编辑器主题，HTML 与 PDF 使用同一套纸面与字体层次。").Font(t.BodyFont).FontSize(scaled(c, 13)).LineHeight(t.LineHeight).TextColor(ink)
		quote := ui.Box(c).FillWidth().BorderWidth(0, 0, 0, 3).BorderColor(rule).Padding(6, 12).Radius(6)
		if !t.MinimalPrint {
			quote.Background(surface)
		}
		quote.Children(func() {
			ui.Text(c, "引用块与链接样式示例").Font(t.BodyFont).FontSize(scaled(c, 12)).TextColor(muted)
		})
		code := ui.Box(c).FillWidth().Padding(7, 10).Radius(6).Background(codeBg)
		if t.MinimalPrint {
			code.Background(surface)
		}
		code.Children(func() {
			ui.Text(c, `func export() { /* 代码块样式 */ }`).Font(sourceFontFamily).FontSize(scaled(c, 11)).TextColor(ink)
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "查看导出链接样式 ↗").Font(t.BodyFont).FontSize(scaled(c, 11)).TextColor(accent).Grow(1).MinWidth(0)
			if cfg.ShowFooter {
				ui.Text(c, "1 / 3").Font(sourceFontFamily).FontSize(scaled(c, 10)).TextColor(muted)
			}
		})
	})
}

func viewExportFontStepper(c *ui.Context, p settingsPalette, current float32, set func(float32)) {
	ui.Row(c).Shrink(0).Height(scaled(c, 30)).Padding(0, 6).Gap(3).AlignItems(ui.Center).Radius(10).Background(p.fillStrong).Children(func() {
		step := func(label, sign string, delta float32, disabled bool) {
			b := ui.ButtonBase(c).Size(scaled(c, 23), scaled(c, 26)).Radius(10).Label(label).Disabled(disabled)
			if disabled {
				b.Opacity(.45)
			} else {
				b.Cursor(ui.CursorPointer)
			}
			b.Children(func() { ui.Text(c, sign).FontSize(scaled(c, 16)).TextColor(p.ink) })
			if b.Clicked() {
				set(current + delta)
			}
		}
		step("减小导出字号", "−", -1, current <= exporttheme.MinFontSize)
		ui.Text(c, strconv.Itoa(int(current))).FontSize(scaled(c, 12)).TextColor(p.ink).Width(scaled(c, 25)).TextAlign(ui.End).Label("导出字号")
		ui.Text(c, "px").FontSize(scaled(c, 12)).TextColor(p.ink).Margin(0, 7, 0, 0)
		step("增大导出字号", "+", 1, current >= exporttheme.MaxFontSize)
	})
}

// viewSettingsExport 是设置页的「导出」分类，保存默认导出主题、自定义主题与页面设置。
func (a *nativeApp) viewSettingsExport(c *ui.Context, p settingsPalette) {
	cfg := a.settings.Export.Normalized()
	themeIDs, themeLabels := a.exportThemeOptions()
	settingsGroup(c, p, "导出主题", func() {
		settingsRow(c, p, "排版主题", "除“跟随应用”外，其他主题均独立于编辑器深浅色。", func() {
			at := indexOf(themeIDs, cfg.Theme)
			settingsSelect(c, p, "导出主题", themeLabels[at], scaled(c, 168), themeLabels, func(i int) {
				a.changeSettings(func(s *nativeSettings) { s.Export.Theme = themeIDs[i] })
			})
		})
		ui.Box(c).FillWidth().Padding(4, 0, 10, 0).Children(func() {
			viewExportThemePreview(c, cfg, a.exportDark(), a.customExportThemes)
		})
		ui.Row(c).FillWidth().Padding(0, 0, 14, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			if settingsFilled(c, p, "新建主题…").Clicked() {
				a.openCustomThemeEditor(nil)
			}
			if settingsFilled(c, p, "导入主题…").Clicked() {
				a.importCustomThemeDialog()
			}
			ui.Spacer(c)
			if settingsFilled(c, p, "在浏览器中预览").Clicked() {
				a.previewExport(cfg)
			}
		})
	})
	settingsGroup(c, p, "页面与字号", func() {
		settingsRow(c, p, "纸张尺寸", "用于 PDF 分页和图表排版宽度。", func() {
			settingsSegmented(c, p, exportPageLabels, indexOf(exportPageSizeIDs, cfg.PageSize), false, func(i int) {
				a.changeSettings(func(s *nativeSettings) { s.Export.PageSize = exportPageSizeIDs[i] })
			})
		})
		settingsRow(c, p, "页面方向", "", func() {
			selected := 0
			if cfg.Landscape {
				selected = 1
			}
			settingsSegmented(c, p, exportOrientLabels, selected, false, func(i int) {
				a.changeSettings(func(s *nativeSettings) { s.Export.Landscape = i == 1 })
			})
		})
		settingsRow(c, p, "页边距", "紧凑 10mm · 标准 15mm · 宽裕 23mm。", func() {
			settingsSegmented(c, p, exportMarginLabels, indexOf(exportMarginIDs, cfg.Margin), false, func(i int) {
				a.changeSettings(func(s *nativeSettings) { s.Export.Margin = exportMarginIDs[i] })
			})
		})
		settingsRow(c, p, "导出字号", "正文与行内公式按此字号统一排版。", func() {
			viewExportFontStepper(c, p, cfg.FontSize, func(next float32) {
				a.changeSettings(func(s *nativeSettings) { s.Export.FontSize = next })
			})
		})
	})
	if len(a.customExportThemes) > 0 {
		settingsGroup(c, p, "已保存的自定义主题", func() {
			for _, item := range a.customExportThemes {
				theme := item
				ui.Row(c.Key("custom-theme:"+theme.ID)).FillWidth().Padding(8, 0).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(16, 16).Radius(5).Background(ui.Hex(theme.Paper)).Shrink(0).Center().Children(func() {
						ui.Box(c).Size(6, 6).Radius(3).Background(ui.Hex(theme.Accent))
					})
					ui.Text(c, theme.Name).FontSize(scaled(c, 12)).TextColor(p.ink).Grow(1).MinWidth(0).SingleLine()
					if settingsLink(c, p, "编辑").Label("编辑" + theme.Name).Clicked() {
						copyTheme := theme
						a.openCustomThemeEditor(&copyTheme)
					}
					if settingsLink(c, p, "导出").Label("导出" + theme.Name).Clicked() {
						a.exportCustomThemeDialog(theme)
					}
					if settingsLink(c, p, "删除").Label("删除" + theme.Name).Clicked() {
						a.deleteCustomTheme(theme.ID)
					}
				})
			}
		})
	}
	settingsGroup(c, p, "目录、封面与页眉页脚", func() {
		settingsRow(c, p, "自动生成目录", "在正文前按 H1–H3 标题生成可跳转目录。", func() {
			on := cfg.ShowTOC
			if settingsToggle(c, p, "自动生成目录", &on) {
				a.changeSettings(func(s *nativeSettings) { s.Export.ShowTOC = on })
			}
		})
		settingsRow(c, p, "首页封面排版", "将首个一级标题排成独立封面页并自动分页进入正文。", func() {
			on := cfg.CoverPage
			if settingsToggle(c, p, "首页封面排版", &on) {
				a.changeSettings(func(s *nativeSettings) { s.Export.CoverPage = on })
			}
		})
		settingsRow(c, p, "显示页眉", "在打印页顶部展示当前文档标题（依赖系统打印引擎支持）。", func() {
			on := cfg.ShowHeader
			if settingsToggle(c, p, "显示页眉", &on) {
				a.changeSettings(func(s *nativeSettings) { s.Export.ShowHeader = on })
			}
		})
		settingsRow(c, p, "显示页脚页码", "在打印页底部展示页码与总页数（依赖系统打印引擎支持）。", func() {
			on := cfg.ShowFooter
			if settingsToggle(c, p, "显示页脚页码", &on) {
				a.changeSettings(func(s *nativeSettings) { s.Export.ShowFooter = on })
			}
		})
		settingsRow(c, p, "首页隐藏页眉页脚", "保留文档首页或封面清爽排版。", func() {
			on := cfg.HideFirstHeaderFooter
			if settingsToggle(c, p, "首页隐藏页眉页脚", &on) {
				a.changeSettings(func(s *nativeSettings) { s.Export.HideFirstHeaderFooter = on })
			}
		})
	})
}

// viewCustomThemeDialog 新建或编辑自定义导出主题弹窗。
func (a *nativeApp) viewCustomThemeDialog(c *ui.Context) {
	if !a.customThemeOpen {
		return
	}
	p := settingsColors(c.Theme().Dark)
	ui.Modal(c, &a.customThemeOpen, func() {
		title := "新建自定义导出主题"
		if a.customThemeEditID != "" {
			title = "编辑自定义导出主题"
		}
		ui.Text(c, title).Bold().FontSize(scaled(c, 20))
		ui.Text(c, "颜色请填写十六进制色值（如 #faf9f5），保存后即可用于 HTML 与 PDF 导出。").FontSize(scaled(c, 12)).TextColor(p.muted)
		ui.Column(c).Width(460).Gap(10).Margin(6, 0).Children(func() {
			fieldRow := func(label, placeholder string, val *string) {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).FontSize(scaled(c, 12)).TextColor(p.ink).Width(92).Shrink(0)
					ui.TextInput(c, val).Label(label).Placeholder(placeholder).Height(scaled(c, 30)).Grow(1).MinWidth(0)
				})
			}
			fieldRow("主题名称", "例如：技术笔记", &a.customThemeName)
			fieldRow("页面背景色", "#faf9f5", &a.customThemePaper)
			fieldRow("正文颜色", "#47423c", &a.customThemeInk)
			fieldRow("强调与链接色", "#bd7858", &a.customThemeAccent)
			fieldRow("代码块背景", "#f1eee6", &a.customThemeCodeBG)
			settingsRow(c, p, "正文字体", "", func() {
				sel := 0
				if a.customThemeSans {
					sel = 1
				}
				settingsSegmented(c, p, customFontLabels, sel, false, func(i int) {
					a.customThemeSans = i == 1
				})
			})
			settingsRow(c, p, "单色图表", "Mermaid 图表按灰度高对比输出。", func() {
				settingsToggle(c, p, "自定义主题单色图表", &a.customThemeMono)
			})
			if a.customThemeStatus != "" {
				ui.Text(c, a.customThemeStatus).FontSize(scaled(c, 12)).TextColor(p.accent)
			}
		})
		ui.Row(c).Width(460).Gap(8).Justify(ui.End).Padding(8, 0, 0, 0).Children(func() {
			if ui.Button(c, "取消").Border(0, ui.Transparent).Cursor(ui.CursorPointer).Clicked() {
				a.customThemeOpen = false
			}
			if ui.PrimaryButton(c, "保存主题").Cursor(ui.CursorPointer).Clicked() {
				a.saveCustomThemeDraft()
			}
		})
	})
}

// viewExportDialog 在导出 HTML / PDF 前弹出，允许快速确认或调整导出主题与页面设置。
func (a *nativeApp) viewExportDialog(c *ui.Context) {
	if !a.exportOpen {
		return
	}
	p := settingsColors(c.Theme().Dark)
	themeIDs, themeLabels := a.exportThemeOptions()
	ui.Modal(c, &a.exportOpen, func() {
		title := "导出 HTML"
		actionLabel := "导出 HTML…"
		if a.exportFormat == "pdf" {
			title = "导出 PDF"
			actionLabel = "导出 PDF…"
		}
		a.exportDraft = a.exportDraft.Normalized()
		ui.Text(c, title).Bold().FontSize(scaled(c, 20))
		ui.Text(c, "导出主题独立于编辑器外观，确认后会记住当前设置。").FontSize(scaled(c, 12)).TextColor(p.muted)
		ui.Column(c).Width(460).Gap(8).Margin(6, 0).Children(func() {
			settingsRow(c, p, "导出主题", "", func() {
				at := indexOf(themeIDs, a.exportDraft.Theme)
				settingsSelect(c, p, "弹窗导出主题", themeLabels[at], scaled(c, 176), themeLabels, func(i int) {
					a.exportDraft.Theme = themeIDs[i]
				})
			})
			viewExportThemePreview(c, a.exportDraft, a.exportDark(), a.customExportThemes)
			settingsRow(c, p, "纸张尺寸", "", func() {
				settingsSegmented(c, p, exportPageLabels, indexOf(exportPageSizeIDs, a.exportDraft.PageSize), false, func(i int) {
					a.exportDraft.PageSize = exportPageSizeIDs[i]
				})
			})
			settingsRow(c, p, "页面方向", "", func() {
				selected := 0
				if a.exportDraft.Landscape {
					selected = 1
				}
				settingsSegmented(c, p, exportOrientLabels, selected, false, func(i int) {
					a.exportDraft.Landscape = i == 1
				})
			})
			settingsRow(c, p, "页边距", "", func() {
				settingsSegmented(c, p, exportMarginLabels, indexOf(exportMarginIDs, a.exportDraft.Margin), false, func(i int) {
					a.exportDraft.Margin = exportMarginIDs[i]
				})
			})
			settingsRow(c, p, "导出字号", "", func() {
				viewExportFontStepper(c, p, a.exportDraft.FontSize, func(next float32) {
					a.exportDraft.FontSize = next
				})
			})
			ui.Row(c).FillWidth().Padding(2, 0).Gap(16).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					settingsToggle(c, p, "弹窗自动目录", &a.exportDraft.ShowTOC)
					ui.Text(c, "目录").FontSize(scaled(c, 12)).TextColor(p.ink)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					settingsToggle(c, p, "弹窗封面页", &a.exportDraft.CoverPage)
					ui.Text(c, "封面页").FontSize(scaled(c, 12)).TextColor(p.ink)
				})
			})
			ui.Row(c).FillWidth().Padding(2, 0).Gap(16).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					settingsToggle(c, p, "弹窗显示页眉", &a.exportDraft.ShowHeader)
					ui.Text(c, "页眉").FontSize(scaled(c, 12)).TextColor(p.ink)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					settingsToggle(c, p, "弹窗显示页脚", &a.exportDraft.ShowFooter)
					ui.Text(c, "页脚页码").FontSize(scaled(c, 12)).TextColor(p.ink)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					settingsToggle(c, p, "弹窗首页隐藏", &a.exportDraft.HideFirstHeaderFooter)
					ui.Text(c, "首页隐藏").FontSize(scaled(c, 12)).TextColor(p.ink)
				})
			})
		})
		ui.Row(c).Width(460).Gap(8).AlignItems(ui.Center).Padding(8, 0, 0, 0).Children(func() {
			if settingsFilled(c, p, "浏览器预览").Clicked() {
				a.previewExport(a.exportDraft)
			}
			ui.Spacer(c)
			if ui.Button(c, "取消").Border(0, ui.Transparent).Cursor(ui.CursorPointer).Clicked() {
				a.exportOpen = false
			}
			if ui.PrimaryButton(c, actionLabel).Cursor(ui.CursorPointer).Clicked() {
				chosen := a.exportDraft.Normalized()
				format := a.exportFormat
				a.exportOpen = false
				a.changeSettings(func(s *nativeSettings) { s.Export = chosen })
				if format == "pdf" {
					a.runExportPDF(chosen)
				} else {
					a.runExportHTML(chosen)
				}
			}
		})
	})
}
