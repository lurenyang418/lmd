//go:build desktoptest

package desktop

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"leafmark/internal/exporttheme"
)

func TestP2CustomThemeEditorPersistenceAndTOCCover(t *testing.T) {
	app, _ := newTestApp(t)
	useStubEditors(t)
	t.Setenv("LMD_NATIVE_DATA_DIR", t.TempDir())
	source := "# 年度计划\n\n## 第一阶段\n\n正文\n\n### 任务拆解\n\n内容\n"
	app.adopt(app.files.Current(), source)

	// 通过自定义主题编辑器创建并保存自定义主题。
	app.openCustomThemeEditor(nil)
	app.customThemeName = "墨青笔记"
	app.customThemePaper = "#f8faf9"
	app.customThemeInk = "#1f2937"
	app.customThemeAccent = "#0f766e"
	app.customThemeCodeBG = "#eef2f1"
	app.customThemeSans = true
	if !app.saveCustomThemeDraft() {
		t.Fatalf("保存自定义主题失败：%s", app.customThemeStatus)
	}
	app.writes.Wait()

	if len(app.customExportThemes) != 1 {
		t.Fatalf("自定义主题数量错误：%d", len(app.customExportThemes))
	}
	customID := app.customExportThemes[0].ID
	if app.settings.Export.Theme != customID {
		t.Fatalf("保存后应自动选中自定义主题：got %q, want %q", app.settings.Export.Theme, customID)
	}

	// 重新从磁盘加载，验证独立文件持久化正常。
	reloaded := loadCustomExportThemes()
	if len(reloaded) != 1 || reloaded[0].ID != customID || reloaded[0].Accent != "#0f766e" {
		t.Fatalf("磁盘重载自定义主题异常：%+v", reloaded)
	}

	// 使用自定义主题 + 目录 + 封面导出 HTML。
	cfg := app.settings.Export
	cfg.ShowTOC = true
	cfg.CoverPage = true
	theme := exporttheme.ResolveWithCustom(cfg, true, reloaded)
	body := renderExportBodyWith(app.assets, app.active().id, source, theme, cfg)
	doc := exportDocumentWith("计划.md", body, theme, cfg)
	for _, want := range []string{
		"--paper: #f8faf9;",
		"--accent: #0f766e;",
		`<section class="export-cover">`,
		`<nav class="export-toc"`,
		`<li class="toc-l3"><a href="#toc-3">任务拆解</a></li>`,
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("自定义主题或目录封面输出缺少 %q", want)
		}
	}

	// 删除当前选中的自定义主题后，应安全回落到默认主题。
	app.deleteCustomTheme(customID)
	app.writes.Wait()
	if app.settings.Export.Theme != exporttheme.ThemeDefault || len(app.customExportThemes) != 0 {
		t.Fatalf("删除自定义主题后未回落默认：theme=%q count=%d", app.settings.Export.Theme, len(app.customExportThemes))
	}
}

func TestP2CommandPaletteSearchKeyboardAndModes(t *testing.T) {
	app, _ := newTestApp(t)
	useStyledEditors(t)
	app.adopt(app.files.Current(), "正文")
	view := ui.NewTester(app.View, 1100, 760)
	view.Frame()

	// Mod-Shift-P 打开命令面板。
	view.Key(ui.Cmd|ui.Shift, ui.KeyP)
	view.Frame()
	if !app.paletteOpen || !view.HasText("命令面板") {
		t.Fatalf("Mod-Shift-p 未打开命令面板：open=%v", app.paletteOpen)
	}

	// 再次 Mod-Shift-P 关闭命令面板。
	view.Key(ui.Cmd|ui.Shift, ui.KeyP)
	view.Frame()
	if app.paletteOpen {
		t.Fatal("再次按 Mod-Shift-p 应关闭命令面板")
	}

	// 搜索并回车执行“专注模式”。
	view.Key(ui.Cmd|ui.Shift, ui.KeyP)
	view.Frame()
	app.paletteQuery = "专注模式"
	app.notify()
	view.Frame()
	if !view.HasText("专注模式") {
		t.Fatal("命令面板筛选未命中专注模式")
	}
	view.Key(0, ui.KeyEnter)
	view.Frame()
	if app.paletteOpen || !app.settings.FocusMode {
		t.Fatalf("回车执行专注模式失败：open=%v focus=%v", app.paletteOpen, app.settings.FocusMode)
	}

	// 阅读模式下编辑命令在命令面板里应被禁用。
	app.command("reading")
	app.command("command-palette")
	app.paletteQuery = "加粗"
	items := app.filteredPaletteCommands()
	if len(items) == 0 || !items[0].disabled {
		t.Fatalf("阅读模式下命令面板里的编辑命令应禁用：%+v", items)
	}
	app.runPaletteCommand(items[0])
	if !app.paletteOpen {
		t.Fatal("禁用的命令不应被执行或关闭面板")
	}
	app.paletteOpen = false
	app.command("reading")

	// 源码模式下富文本格式命令应禁用，但全局命令可用。
	app.toggleSource()
	app.command("command-palette")
	app.paletteQuery = "一级标题"
	items = app.filteredPaletteCommands()
	if len(items) == 0 || !items[0].disabled {
		t.Fatalf("源码模式下富文本命令应禁用：%+v", items)
	}
	app.paletteQuery = "打开导出设置"
	app.notify()
	view.Frame()
	view.Key(0, ui.KeyEnter)
	view.Frame()
	if !app.settingsOn || app.settingsSection != "export" {
		t.Fatalf("通过命令面板打开导出设置失败：settings=%v section=%q", app.settingsOn, app.settingsSection)
	}
}

func TestQuickOpenTabShortcutsFindAndConflictBanner(t *testing.T) {
	app, _ := newTestApp(t)
	useStubEditors(t)
	doc1 := app.files.Current()
	app.adopt(doc1, "Alpha alpha ALPHA")
	doc2 := app.files.store.New("第二篇.md", "内容二")
	app.adopt(doc2, doc2.Content)
	doc3 := app.files.store.New("第三篇.md", "内容三")
	app.adopt(doc3, doc3.Content)

	view := ui.NewTester(app.View, 1100, 760)
	view.Frame()

	// Cmd+1 / Cmd+9 切换标签。
	view.Key(ui.Cmd, ui.Key1)
	view.Frame()
	if app.current != 0 {
		t.Fatalf("Cmd+1 应切到第一个标签：got %d", app.current)
	}
	view.Key(ui.Cmd, ui.Key9)
	view.Frame()
	if app.current != 2 {
		t.Fatalf("Cmd+9 应切到最后一个标签：got %d", app.current)
	}

	// Cmd+P 快速打开并回车切回第一个文档。
	view.Key(ui.Cmd, ui.KeyP)
	view.Frame()
	if !app.quickOpen || !view.HasText("快速打开") {
		t.Fatalf("Cmd+P 应打开快速打开面板：open=%v", app.quickOpen)
	}
	app.quickQuery = doc1.Name
	app.notify()
	view.Frame()
	view.Key(0, ui.KeyEnter)
	view.Frame()
	if app.quickOpen || app.current != 0 {
		t.Fatalf("快速打开应切到目标标签：open=%v current=%d", app.quickOpen, app.current)
	}

	// 查找栏：区分大小写 + 上一个/下一个 + 匹配计数。
	app.tabs[0].editor.(*stubEditor).findHit = true
	app.findOn = true
	app.findQuery = "alpha"
	app.notify()
	view.Frame()
	app.runFind()
	if app.findNote != "1 / 3" {
		t.Fatalf("不区分大小写应命中 3 处：got %q", app.findNote)
	}
	app.runFindDir(-1)
	if app.findNote != "3 / 3" {
		t.Fatalf("上一个应回绕到第 3 处：got %q", app.findNote)
	}
	if err := view.Click("区分大小写"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !app.findCase || app.findNote != "1 / 1" {
		t.Fatalf("区分大小写后应只命中 1 处：case=%v note=%q", app.findCase, app.findNote)
	}

	// 外部冲突横幅展示与忽略。
	app.conflicts[doc1.ID] = true
	app.notify()
	view.Frame()
	if !view.HasText("磁盘文件已被外部修改，当前标签有未保存改动。") {
		t.Fatal("存在冲突时应显示顶部冲突提示横幅")
	}
	if err := view.Click("忽略冲突提示"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if app.conflicts[doc1.ID] {
		t.Fatal("点击忽略后应清除冲突提示")
	}
}
