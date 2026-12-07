//go:build desktoptest

package desktop

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"leafmark/internal/exporttheme"
)

func TestExportThemeDecoupledFromEditorDarkMode(t *testing.T) {
	app, _ := newTestApp(t)
	useStubEditors(t)
	app.settings.Theme = "dark"
	app.effectiveDark = true
	source := "# 标题\n\n行内 $s = vt$ 公式。\n\n```mermaid\npie title 分布\n\"甲\" : 40\n\"乙\" : 60\n```\n"
	app.adopt(app.files.Current(), source)

	for _, id := range []string{exporttheme.ThemeDefault, exporttheme.ThemeTechnical, exporttheme.ThemeAcademic, exporttheme.ThemeMinimal} {
		cfg := exporttheme.DefaultConfig()
		cfg.Theme = id
		cfg.FontSize = 18
		cfg.PageSize = exporttheme.PageA5
		cfg.Landscape = true
		theme := exporttheme.Resolve(cfg, app.exportDark())
		body := renderExportBodyWith(app.assets, app.active().id, source, theme, cfg)
		doc := exportDocumentWith("笔记.md", body, theme, cfg)
		if strings.Contains(doc, `class="dark"`) {
			t.Fatalf("主题 %s 在深色编辑器下不应导出深色文档", id)
		}
		if !strings.Contains(doc, "@page { size: A5 landscape; }") {
			t.Fatalf("主题 %s 缺少 A5 横向分页规则", id)
		}
		if !strings.Contains(doc, "font: 18px/") {
			t.Fatalf("主题 %s 未应用导出字号 18px", id)
		}
		if id == exporttheme.ThemeMinimal && strings.Contains(strings.ToLower(body), "#2a78d6") {
			t.Fatalf("极简打印主题的饼图不应包含彩色色板")
		}
	}

	// 显式选择“跟随应用”时，深色编辑器应导出深色文档。
	follow := exporttheme.DefaultConfig()
	follow.Theme = exporttheme.ThemeFollow
	followTheme := exporttheme.Resolve(follow, app.exportDark())
	body := renderExportBodyWith(app.assets, app.active().id, source, followTheme, follow)
	doc := exportDocumentWith("笔记.md", body, followTheme, follow)
	if !strings.Contains(doc, `<html lang="zh-CN" class="dark">`) {
		t.Fatal("跟随应用主题在深色编辑器下应导出深色文档")
	}
}

func TestExportSettingsTabAndDialog(t *testing.T) {
	app, _ := newTestApp(t)
	useStubEditors(t)
	app.adopt(app.files.Current(), "# 测试")

	// 设置页导出分类可切换主题、纸张、方向、边距与字号。
	app.settingsOn = true
	app.settingsSection = "export"
	view := ui.NewTester(app.View, 1100, 820)
	view.Frame()
	if !view.HasText("导出主题预览") {
		t.Fatal("设置导出页缺少主题预览")
	}
	if err := view.Click("选择导出主题"); err != nil {
		t.Fatal(err)
	}
	if err := view.ChooseMenuItem("技术文档"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if err := view.Click("A5"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if err := view.Click("横向"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if err := view.Click("宽裕"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if err := view.Click("增大导出字号"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	got := app.settings.Export
	if got.Theme != exporttheme.ThemeTechnical || got.PageSize != exporttheme.PageA5 || !got.Landscape || got.Margin != exporttheme.MarginWide || got.FontSize != 17 {
		t.Fatalf("导出设置未生效：%+v", got)
	}

	// 关闭设置后触发导出命令应弹出原生导出选项弹窗。
	app.settingsOn = false
	app.command("export-pdf")
	view.Frame()
	if !app.exportOpen || app.exportFormat != "pdf" || app.exportDraft != got {
		t.Fatalf("导出弹窗未带入已保存导出配置：open=%v format=%q draft=%+v", app.exportOpen, app.exportFormat, app.exportDraft)
	}
}

func TestP0ShortcutsValidationScopeAndCommands(t *testing.T) {
	// 新增保留键与安全组合校验。
	for _, okCombo := range []string{"Mod-Shift-x", "Mod-Shift-e", "Mod-Shift-.", "Mod-Alt-c", "Mod-Alt-i", "Mod-Shift-h", "Mod-Shift-f", "Mod-=", "Mod-minus", "Mod--", "Mod-0"} {
		norm, problem := validateShortcut(okCombo)
		if problem != "" || norm == "" {
			t.Fatalf("%q 应合法，得到 %q (%s)", okCombo, norm, problem)
		}
		if okCombo == "Mod--" && norm != "Mod-minus" {
			t.Fatalf("Mod-- 应规范化为 Mod-minus，得到 %q", norm)
		}
	}
	for _, badCombo := range []string{"Mod-Shift-q", "Mod-Alt-h", "Mod-q", "Mod-h", "Mod-c", "Mod-Shift-c", "Mod-Shift-i"} {
		if _, problem := validateShortcut(badCombo); problem == "" {
			t.Fatalf("系统保留键 %q 应被拒绝", badCombo)
		}
	}

	// 新命令：专注模式、字号增减/重置、查找替换。
	app, _ := newTestApp(t)
	useStyledEditors(t)
	app.adopt(app.files.Current(), "正文")
	view := ui.NewTester(app.View, 1100, 760)
	view.Frame()

	view.Key(ui.Cmd, ui.KeyEqual)
	view.Frame()
	if app.settings.FontSize != 17 {
		t.Fatalf("Mod-= 应增大字号至 17，得到 %v", app.settings.FontSize)
	}
	view.Key(ui.Cmd, ui.KeyMinus)
	view.Frame()
	if app.settings.FontSize != 16 {
		t.Fatalf("Mod-minus 应减小字号至 16，得到 %v", app.settings.FontSize)
	}
	app.setFont(22)
	view.Key(ui.Cmd, ui.Key0)
	view.Frame()
	if app.settings.FontSize != 16 {
		t.Fatalf("Mod-0 应恢复默认字号 16，得到 %v", app.settings.FontSize)
	}
	view.Key(ui.Cmd|ui.Shift, ui.KeyF)
	view.Frame()
	if !app.settings.FocusMode {
		t.Fatal("Mod-Shift-f 应开启专注模式")
	}
	view.Key(ui.Cmd|ui.Shift, ui.KeyH)
	view.Frame()
	if !app.findOn {
		t.Fatal("Mod-Shift-h 应打开查找替换栏")
	}
	// 关闭查找栏，焦点回到正文后再测试富文本格式快捷键。
	app.findOn = false
	view.Frame()

	// 富文本格式快捷键在原位编辑下生效，在源码模式和模态弹窗下被屏蔽。
	view.Key(ui.Cmd|ui.Alt, ui.Key1)
	view.Key(ui.Cmd|ui.Shift, ui.KeyX)
	view.Key(ui.Cmd|ui.Shift, ui.KeyE)
	view.Key(ui.Cmd|ui.Shift, ui.KeyPeriod)
	view.Key(ui.Cmd|ui.Alt, ui.KeyC)
	view.Frame()
	gotFormats := strings.Join(app.active().editor.(*styledEditor).formats, ",")
	if gotFormats != "heading1,strike,code,quote,codeblock" {
		t.Fatalf("富文本格式快捷键未全部触发：%q", gotFormats)
	}

	// 弹窗打开时屏蔽全部文档快捷键。
	app.promptOpen = true
	tabsBefore := len(app.tabs)
	view.Key(ui.Cmd, ui.KeyN)
	view.Frame()
	if len(app.tabs) != tabsBefore {
		t.Fatal("模态弹窗打开时不应触发新建文档快捷键")
	}
	app.promptOpen = false

	// 源码模式下屏蔽富文本格式快捷键，但全局字号快捷键仍有效。
	app.toggleSource()
	view.Frame()
	app.notice = ""
	view.Key(ui.Cmd|ui.Alt, ui.Key2)
	view.Frame()
	if app.notice != "" {
		t.Fatalf("源码模式下应跳过富文本快捷键而非触发报错：%q", app.notice)
	}
	view.Key(ui.Cmd, ui.KeyEqual)
	view.Frame()
	if app.settings.FontSize != 17 {
		t.Fatalf("源码模式下全局字号快捷键应生效，得到 %v", app.settings.FontSize)
	}
}

func TestP1BusinessEditorialThemesHeaderFooterAndPreviewFile(t *testing.T) {
	app, _ := newTestApp(t)
	useStubEditors(t)
	app.settings.Theme = "dark"
	app.effectiveDark = true
	source := "# 项目季度汇报\n\n| 指标 | 数值 |\n| --- | --- |\n| 增速 | 24% |\n"
	app.adopt(app.files.Current(), source)

	for _, id := range []string{exporttheme.ThemeBusiness, exporttheme.ThemeEditorial} {
		cfg := exporttheme.DefaultConfig()
		cfg.Theme = id
		cfg.ShowHeader = true
		cfg.ShowFooter = true
		cfg.HideFirstHeaderFooter = true
		theme := exporttheme.Resolve(cfg, app.exportDark())
		body := renderExportBodyWith(app.assets, app.active().id, source, theme, cfg)
		doc := exportDocumentWith("季度汇报.md", body, theme, cfg)
		if strings.Contains(doc, `class="dark"`) {
			t.Fatalf("主题 %s 不应受深色编辑器影响", id)
		}
		if !strings.Contains(doc, `@top-left { content: "季度汇报";`) || !strings.Contains(doc, `counter(page)`) || !strings.Contains(doc, `@page :first`) {
			t.Fatalf("主题 %s 缺少页眉页脚或首页隐藏规则", id)
		}
		previewPath, err := writeExportPreviewHTML(doc)
		if err != nil || !strings.HasSuffix(previewPath, "preview.html") {
			t.Fatalf("写入预览文件失败：%q %v", previewPath, err)
		}
	}
}

func TestP1ShortcutHelpModalSearchAndExportKeys(t *testing.T) {
	app, _ := newTestApp(t)
	useStubEditors(t)
	app.adopt(app.files.Current(), "正文")
	view := ui.NewTester(app.View, 1100, 820)
	view.Frame()

	// Mod-/ 打开快捷键速查弹窗并可再次 Mod-/ 关闭。
	view.Key(ui.Cmd, ui.KeySlash)
	view.Frame()
	if !app.shortcutHelpOpen || !view.HasText("快捷键速查") || !view.HasText("导出 PDF") {
		t.Fatalf("Mod-/ 未打开快捷键速查弹窗：open=%v", app.shortcutHelpOpen)
	}
	// 速查弹窗内搜索过滤。
	app.shortcutHelpQuery = "PDF"
	app.notify()
	view.Frame()
	if !view.HasText("导出 PDF") || view.HasText("一级标题") {
		t.Fatalf("速查弹窗搜索未过滤：%v", view.Texts())
	}
	// 从速查弹窗跳转至快捷键设置页。
	if err := view.Click("前往快捷键设置"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if app.shortcutHelpOpen || !app.settingsOn || app.settingsSection != "shortcuts" {
		t.Fatalf("未跳转到快捷键设置页：help=%v settings=%v section=%q", app.shortcutHelpOpen, app.settingsOn, app.settingsSection)
	}
	// 设置页快捷键搜索过滤。
	app.shortcutQuery = "代码块"
	app.notify()
	view.Frame()
	if !view.HasText("插入代码块") || view.HasText("新建文档") {
		t.Fatalf("设置页快捷键搜索未生效：%v", view.Texts())
	}

	// 返回编辑区测试导出快捷键 Mod-Alt-e 与 Mod-Alt-p。
	app.settingsOn = false
	view.Frame()
	view.Key(ui.Cmd|ui.Alt, ui.KeyE)
	view.Frame()
	if !app.exportOpen || app.exportFormat != "html" {
		t.Fatalf("Mod-Alt-e 未打开导出 HTML 弹窗：open=%v format=%q", app.exportOpen, app.exportFormat)
	}
	app.exportOpen = false
	app.notify()
	view.Frame()
	view.Key(ui.Cmd|ui.Alt, ui.KeyP)
	view.Frame()
	if !app.exportOpen || app.exportFormat != "pdf" {
		t.Fatalf("Mod-Alt-p 未打开导出 PDF 弹窗：open=%v format=%q", app.exportOpen, app.exportFormat)
	}
}

func TestTopRightExportButtonMenu(t *testing.T) {
	app, _ := newTestApp(t)
	useStubEditors(t)
	app.adopt(app.files.Current(), "# 标题")
	view := ui.NewTester(app.View, 1100, 760)
	view.Frame()

	if err := view.Click("导出文档"); err != nil {
		t.Fatal(err)
	}
	if err := view.ChooseMenuItem("导出 Markdown 副本…"); err == nil {
		t.Fatal("导出菜单不应再包含“导出 Markdown 副本…”")
	}
	if err := view.ChooseMenuItem("导出 HTML…"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !app.exportOpen || app.exportFormat != "html" {
		t.Fatalf("右上角导出按钮未打开导出 HTML 弹窗：open=%v format=%q", app.exportOpen, app.exportFormat)
	}
	app.exportOpen = false
	app.notify()
	view.Frame()

	if err := view.Click("导出文档"); err != nil {
		t.Fatal(err)
	}
	if err := view.ChooseMenuItem("导出设置…"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !app.settingsOn || app.settingsSection != "export" {
		t.Fatalf("右上角导出菜单未跳转到导出设置：settings=%v section=%q", app.settingsOn, app.settingsSection)
	}
}
