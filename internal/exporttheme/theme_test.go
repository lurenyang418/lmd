package exporttheme

import (
	"fmt"
	"strings"
	"testing"
)

func TestConfigNormalizationFallsBackPerField(t *testing.T) {
	bad := Config{Theme: "unknown", PageSize: "b5", Landscape: true, Margin: "huge", FontSize: 42}
	got := bad.Normalized()
	want := DefaultConfig()
	want.Landscape = true
	if got != want {
		t.Fatalf("非法配置未逐项回落：got %+v, want %+v", got, want)
	}

	valid := Config{Theme: ThemeAcademic, PageSize: PageA5, Landscape: true, Margin: MarginWide, FontSize: 14.4}
	got = valid.Normalized()
	if got.Theme != ThemeAcademic || got.PageSize != PageA5 || !got.Landscape || got.Margin != MarginWide || got.FontSize != 14 {
		t.Fatalf("合法配置被误改：%+v", got)
	}
}

func TestResolveDecouplesFromEditorTheme(t *testing.T) {
	// 非跟随模式下，编辑器切换深浅色不应改变导出主题。
	for _, id := range []string{ThemeDefault, ThemeTechnical, ThemeAcademic, ThemeBusiness, ThemeEditorial, ThemeMinimal} {
		cfg := DefaultConfig()
		cfg.Theme = id
		light := Resolve(cfg, false)
		dark := Resolve(cfg, true)
		if light != dark {
			t.Fatalf("主题 %s 不应受编辑器深浅色影响", id)
		}
		if light.Dark {
			t.Fatalf("主题 %s 应保持浅色纸面", id)
		}
	}

	// 跟随模式应随编辑器深浅色切换。
	follow := DefaultConfig()
	follow.Theme = ThemeFollow
	if Resolve(follow, false).Dark {
		t.Fatal("跟随模式浅色下应返回浅色主题")
	}
	if !Resolve(follow, true).Dark {
		t.Fatal("跟随模式深色下应返回深色主题")
	}
}

func TestPageDimensionsAndContentWidth(t *testing.T) {
	a4p := DefaultConfig()
	wP, hP := a4p.WindowSizePX()
	if wP != 794 || hP != 1122 {
		t.Fatalf("A4 纵向窗口尺寸异常：%dx%d", wP, hP)
	}

	a4l := a4p
	a4l.Landscape = true
	wL, hL := a4l.WindowSizePX()
	if wL != hP || hL != wP {
		t.Fatalf("横向尺寸应与纵向互换：%dx%d vs %dx%d", wL, hL, wP, hP)
	}

	a5 := DefaultConfig()
	a5.PageSize = PageA5
	if a5.ContentWidthPX() >= a4p.ContentWidthPX() {
		t.Fatalf("A5 可用宽度应小于 A4：%v >= %v", a5.ContentWidthPX(), a4p.ContentWidthPX())
	}

	wide := a4p
	wide.Margin = MarginWide
	compact := a4p
	compact.Margin = MarginCompact
	if wide.ContentWidthPX() >= compact.ContentWidthPX() {
		t.Fatalf("宽边距可用宽度应小于紧凑边距：%v >= %v", wide.ContentWidthPX(), compact.ContentWidthPX())
	}
}

func TestCSSPrintRulesAvoidTruncationAndOrphanImages(t *testing.T) {
	portrait := DefaultConfig()
	landscape := DefaultConfig()
	landscape.Landscape = true
	pCSS := CSS(Resolve(portrait, false), portrait)
	lCSS := CSS(Resolve(landscape, false), landscape)
	for _, want := range []string{
		"pre { overflow: visible; white-space: pre-wrap; overflow-wrap: anywhere;",
		"thead { display: table-header-group; }",
		"object-fit: contain",
		"table { break-inside: auto;",
		"td, th { overflow-wrap: break-word;",
		"box-decoration-break: clone;",
		"orphans: 3; widows: 3;",
		"@page { background: ",
		".tok-str { color: var(--accent); }",
		".tok-cmt { color: var(--muted); }",
	} {
		if !strings.Contains(pCSS, want) {
			t.Fatalf("打印样式缺少 %q", want)
		}
	}
	if strings.Contains(pCSS, "82vh") {
		t.Fatal("封面不应再用 vh 高度")
	}
	if strings.Contains(pCSS, "pre, table, blockquote") {
		t.Fatal("代码块与表格不应再强制不分页")
	}
	_, ph := portrait.PrintContentInches()
	_, lh := landscape.PrintContentInches()
	if lh >= ph {
		t.Fatalf("横向单页可用高度应小于纵向：%v >= %v", lh, ph)
	}
	if !strings.Contains(pCSS, fmt.Sprintf("max-height: %.2fin", ph*0.88)) || !strings.Contains(lCSS, fmt.Sprintf("max-height: %.2fin", lh*0.88)) {
		t.Fatal("图片最大高度应随纸张方向变化")
	}
	for _, want := range []string{"table.table-wide", "table.table-dense"} {
		if !strings.Contains(pCSS, want) {
			t.Fatalf("打印样式缺少宽表规则 %q", want)
		}
	}
}

func TestPrepareBodyAnnotatesWideTables(t *testing.T) {
	narrow := "<table><thead><tr><th>A</th><th>B</th><th>C</th></tr></thead></table>"
	wide := "<table><thead><tr><th>1</th><th>2</th><th>3</th><th>4</th><th>5</th></tr></thead></table>"
	dense := "<table><thead><tr><th>1</th><th>2</th><th>3</th><th>4</th><th>5</th><th>6</th><th>7</th></tr></thead></table>"
	cfg := DefaultConfig()
	if got := PrepareBody(narrow, "", cfg); got != narrow {
		t.Fatalf("3 列表格不应添加宽表类: %s", got)
	}
	if got := PrepareBody(wide, "", cfg); !strings.Contains(got, `<table class="table-wide">`) {
		t.Fatalf("5 列表格应标记 table-wide: %s", got)
	}
	if got := PrepareBody(dense, "", cfg); !strings.Contains(got, `<table class="table-dense">`) {
		t.Fatalf("7 列表格应标记 table-dense: %s", got)
	}
}

func TestCSSIncludesThemeVarsPageAndPrintRules(t *testing.T) {
	for _, p := range Presets() {
		cfg := DefaultConfig()
		cfg.Theme = p.ID
		cfg.PageSize = PageLetter
		cfg.Landscape = true
		cfg.FontSize = 18
		theme := Resolve(cfg, p.ID == ThemeFollow)
		css := CSS(theme, cfg)
		for _, want := range []string{
			"@page { size: letter landscape; }",
			"--paper: " + theme.Paper + ";",
			"--ink: " + theme.Ink + ";",
			"font: 18px/",
			"print-color-adjust: exact",
			"break-inside: avoid",
		} {
			if !strings.Contains(css, want) {
				t.Fatalf("主题 %s CSS 缺少 %q", p.ID, want)
			}
		}
	}

	minCfg := DefaultConfig()
	minCfg.Theme = ThemeMinimal
	minTheme := Resolve(minCfg, true)
	if !minTheme.Monochrome || !minTheme.MinimalPrint {
		t.Fatal("极简打印主题应启用单色与省墨标记")
	}
}

func TestHeaderFooterPageRulesAndMarginFloor(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Theme = ThemeBusiness
	cfg.Margin = MarginCompact
	cfg.ShowHeader = true
	cfg.ShowFooter = true
	cfg.HideFirstHeaderFooter = true

	if cfg.MarginInches() != 0.4 || cfg.VerticalMarginInches() != 0.6 {
		t.Fatalf("开启页眉页脚时上下边距应保底 0.6in，得到 horiz=%v vert=%v", cfg.MarginInches(), cfg.VerticalMarginInches())
	}

	css := CSSForDocument(Resolve(cfg, true), cfg, `季度"汇报"\总览`)
	for _, want := range []string{
		`@top-left { content: "季度\"汇报\"\\总览";`,
		`@bottom-center { content: counter(page) " / " counter(pages);`,
		`@page :first { @top-left { content: none; } @bottom-center { content: none; } }`,
		`border-bottom: 2px solid var(--accent);`,
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("页眉页脚或商务主题 CSS 缺少 %q：\n%s", want, css)
		}
	}
}

func TestCustomThemePersistenceImportExportAndValidation(t *testing.T) {
	dir := t.TempDir()
	custom := Theme{
		ID:          MakeCustomThemeID("My Warm Doc", nil),
		Name:        "暖调自定义",
		Description: "自定义测试主题",
		Paper:       "#fcfaf4",
		Ink:         "#2b2723",
		Accent:      "#b45309",
		BodyFont:    BodyFontPreset("serif"),
	}
	if !IsValidCustomThemeID(custom.ID) {
		t.Fatalf("生成的自定义 ID 非法：%q", custom.ID)
	}
	if err := SaveCustomThemes(dir, []Theme{custom}); err != nil {
		t.Fatalf("保存自定义主题失败：%v", err)
	}
	loaded, err := LoadCustomThemes(dir)
	if err != nil || len(loaded) != 1 || loaded[0].ID != custom.ID || loaded[0].Accent != "#b45309" {
		t.Fatalf("读取自定义主题失败：%v %+v", err, loaded)
	}

	// Config.Normalized 应保留合法 custom: ID，并在 ResolveWithCustom 中解析到对应主题。
	cfg := DefaultConfig()
	cfg.Theme = custom.ID
	if cfg.Normalized().Theme != custom.ID {
		t.Fatalf("Normalized 不应丢弃合法自定义 ID：%q", cfg.Normalized().Theme)
	}
	resolved := ResolveWithCustom(cfg, true, loaded)
	if resolved.ID != custom.ID || resolved.Paper != "#fcfaf4" {
		t.Fatalf("未能解析自定义主题：%+v", resolved)
	}

	// 单份主题 JSON 导出与再导入（重名时自动生成不冲突 ID）。
	raw, err := MarshalThemeFile(loaded[0])
	if err != nil {
		t.Fatalf("导出主题 JSON 失败：%v", err)
	}
	imported, err := ParseThemeFile(raw, loaded)
	if err != nil || imported.ID == loaded[0].ID || !IsValidCustomThemeID(imported.ID) {
		t.Fatalf("导入重名主题未分配新 ID：%+v %v", imported, err)
	}

	// 拒绝 CSS 注入风险字段。
	if _, err := ValidateCustomTheme(Theme{ID: "custom:bad", Name: "恶意", Paper: "#fff;background:red", Ink: "#111"}); err == nil {
		t.Fatal("应拒绝非法色值")
	}
	if _, err := ValidateCustomTheme(Theme{ID: "custom:bad2", Name: "恶意字体", Paper: "#ffffff", Ink: "#111111", BodyFont: "serif; } body { color: red"}); err == nil {
		t.Fatal("应拒绝含分号或花括号的字体定义")
	}
}

func TestPrepareBodyTOCAndCoverAndStyleTokens(t *testing.T) {
	body := "<h1>总纲</h1>\n<p>导语</p>\n<h2>第一章</h2>\n<h3>小节</h3>\n"
	cfg := DefaultConfig()
	cfg.ShowTOC = true
	cfg.CoverPage = true
	out := PrepareBody(body, "方案.md", cfg)
	for _, want := range []string{
		`<section class="export-cover">`,
		`<div class="export-cover-title">总纲</div>`,
		`<nav class="export-toc"`,
		`<li class="toc-l1"><a href="#toc-1">总纲</a></li>`,
		`<li class="toc-l2"><a href="#toc-2">第一章</a></li>`,
		`<li class="toc-l3"><a href="#toc-3">小节</a></li>`,
		`<h2 id="toc-2">第一章</h2>`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("TOC/封面生成缺少 %q：\n%s", want, out)
		}
	}

	tokens := Tokens(Resolve(cfg, false), cfg)
	if tokens.BodySizePt != 12 || tokens.PageWidthIn != 8.27 || tokens.ThemeID != ThemeDefault {
		t.Fatalf("格式无关样式令牌异常：%+v", tokens)
	}
}
