//go:build desktoptest

package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"leafmark/internal/ai"
	"leafmark/internal/assets"
	"leafmark/internal/documents"
	"leafmark/internal/exporttheme"
	"leafmark/internal/nativeeditor"
	"leafmark/internal/workspace"
)

func TestDroppableImagePath(t *testing.T) {
	yes := []string{"a.png", "photo.JPG", "pic.jpeg", "anim.gif", "hero.webp", "icon.svg"}
	for _, p := range yes {
		if !isDroppableImagePath(p) {
			t.Fatalf("%q 应被识别为可拖入图片", p)
		}
	}
	no := []string{"note.md", "readme.txt", "doc.pdf", "noext"}
	for _, p := range no {
		if isDroppableImagePath(p) {
			t.Fatalf("%q 不应被识别为图片", p)
		}
	}
}

func TestMoveTabOrder(t *testing.T) {
	a := &nativeApp{
		tabs: []*nativeTab{
			{id: "t1"},
			{id: "t2"},
			{id: "t3"},
		},
		current: 0,
	}
	if !a.moveTab(0, 2) {
		t.Fatal("moveTab(0, 2) 应返回 true")
	}
	if a.tabs[0].id != "t2" || a.tabs[1].id != "t3" || a.tabs[2].id != "t1" {
		t.Fatalf("重排顺序错误: %s, %s, %s", a.tabs[0].id, a.tabs[1].id, a.tabs[2].id)
	}
	if a.current != 2 {
		t.Fatalf("拖动当前标签后 current 应为 2，实际 = %d", a.current)
	}
	if a.moveTab(1, 1) || a.moveTab(-1, 1) || a.moveTab(0, 9) {
		t.Fatal("无效移动应返回 false")
	}
}

func TestSlashCommandFilter(t *testing.T) {
	all := filterSlashCommands("")
	if len(all) != len(slashCommands) {
		t.Fatalf("空查询应返回全部 %d 项，实际 %d", len(slashCommands), len(all))
	}
	mer := filterSlashCommands("mer")
	if len(mer) == 0 || mer[0].id != "mermaid" {
		t.Fatalf("查询 mer 应命中 mermaid，实际 = %v", mer)
	}
	zh := filterSlashCommands("代码块")
	if len(zh) == 0 || zh[0].id != "codeblock" {
		t.Fatalf("查询 代码块 应命中 codeblock，实际 = %v", zh)
	}
}

func TestWorkspaceSearchCommand(t *testing.T) {
	dataDir := t.TempDir()
	wsDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(wsDir, "hello.md"), []byte("# 标题\n这是一段 Leafmark 全文检索测试\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	wsStore, err := workspace.NewAt(dataDir)
	if err != nil {
		t.Fatalf("workspace.NewAt: %v", err)
	}
	if _, err := wsStore.SelectFolder(wsDir); err != nil {
		t.Fatalf("SelectFolder: %v", err)
	}
	docStore := documents.NewStore("未命名.md", "")
	app := newNativeApp(&Files{store: docStore}, &Workspace{store: wsStore}, nil, nil)
	app.folderName = filepath.Base(wsDir)

	app.command("workspace-search")
	if !app.wsSearchOpen {
		t.Fatal("执行 workspace-search 命令后应打开工作区搜索弹窗")
	}
	matches, err := app.workspace.Search("全文检索", 20)
	if err != nil {
		t.Fatalf("workspace.Search: %v", err)
	}
	if len(matches) != 1 || matches[0].Path != "hello.md" || matches[0].Line != 2 {
		t.Fatalf("搜索结果异常: %+v", matches)
	}
	app.toggleWorkspaceSearch()
	if app.wsSearchOpen {
		t.Fatal("再次切换应关闭工作区搜索弹窗")
	}
}

func TestS3SecretPersistenceIsolation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LMD_NATIVE_DATA_DIR", dir)

	s := defaultNativeSettings()
	s.ImageHost = assets.S3Config{
		Enabled:         true,
		Endpoint:        "https://r2.example.com",
		Bucket:          "docs",
		Region:          "auto",
		AccessKeyID:     "AKIA123",
		SecretAccessKey: "very-secret-key",
		PublicURL:       "https://img.example.com",
		PathPrefix:      "notes/{year}",
		ForcePathStyle: true,
	}
	if err := saveNativeSettingsIn(dir, s.normalized()); err != nil {
		t.Fatalf("saveNativeSettingsIn: %v", err)
	}

	// 普通设置文件中绝不能出现 Secret。
	rawSettings, err := os.ReadFile(filepath.Join(dir, nativeSettingsName))
	if err != nil {
		t.Fatalf("ReadFile settings: %v", err)
	}
	if strings.Contains(string(rawSettings), "very-secret-key") {
		t.Fatal("native-settings.json 不应包含 SecretAccessKey")
	}

	// 独立密钥文件存在；类 Unix 平台上权限应为 0600（Windows 无 POSIX 权限位）。
	secretPath := filepath.Join(dir, nativeS3SecretName)
	info, err := os.Stat(secretPath)
	if err != nil {
		t.Fatalf("Stat secret file: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("密钥文件权限应为 0600，实际 %o", info.Mode().Perm())
	}

	// 重载后应完整恢复非密钥配置与密钥。
	reloaded := loadNativeSettings()
	if !reloaded.ImageHost.Enabled || reloaded.ImageHost.Bucket != "docs" || reloaded.ImageHost.SecretAccessKey != "very-secret-key" {
		t.Fatalf("重载 S3 设置异常: %+v", reloaded.ImageHost)
	}

	// 清空密钥后应删除独立密钥文件。
	s.ImageHost.SecretAccessKey = ""
	if err := saveNativeSettingsIn(dir, s.normalized()); err != nil {
		t.Fatalf("saveNativeSettingsIn(clear): %v", err)
	}
	if _, err := os.Stat(secretPath); !os.IsNotExist(err) {
		t.Fatalf("清空密钥后应删除密钥文件，实际 err=%v", err)
	}
}

func TestAIKeyPersistenceIsolation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LMD_NATIVE_DATA_DIR", dir)

	s := defaultNativeSettings()
	s.AI = ai.Config{
		Enabled: true,
		BaseURL: "https://api.deepseek.com/v1",
		Model:   "deepseek-chat",
		APIKey:  "sk-ai-secret-999",
	}
	if err := saveNativeSettingsIn(dir, s.normalized()); err != nil {
		t.Fatalf("saveNativeSettingsIn: %v", err)
	}
	rawSettings, err := os.ReadFile(filepath.Join(dir, nativeSettingsName))
	if err != nil {
		t.Fatalf("ReadFile settings: %v", err)
	}
	if strings.Contains(string(rawSettings), "sk-ai-secret-999") {
		t.Fatal("native-settings.json 不应包含 AI APIKey")
	}
	keyPath := filepath.Join(dir, nativeAIKeyName)
	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("Stat ai key file: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("AI 密钥文件权限应为 0600，实际 %o", info.Mode().Perm())
	}
	reloaded := loadNativeSettings()
	if !reloaded.AI.Enabled || reloaded.AI.Model != "deepseek-chat" || reloaded.AI.APIKey != "sk-ai-secret-999" {
		t.Fatalf("重载 AI 设置异常: %+v", reloaded.AI)
	}
	s.AI.APIKey = ""
	if err := saveNativeSettingsIn(dir, s.normalized()); err != nil {
		t.Fatalf("saveNativeSettingsIn(clear): %v", err)
	}
	if _, err := os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatalf("清空 AI 密钥后应删除密钥文件，实际 err=%v", err)
	}
}

func TestBuildRichCopyHTML(t *testing.T) {
	cfg := exporttheme.DefaultConfig()
	theme := exporttheme.Resolve(cfg, false)
	rawBody := `<h1>标题</h1><p>正文与<a href="https://example.com">链接</a></p><pre><code>fmt.Println()</code></pre>`
	rich := buildRichCopyHTML(rawBody, theme, cfg)
	for _, want := range []string{
		"<section style=",
		"<h1 style=",
		"<p style=",
		"<pre style=",
		"<code style=",
		"<a style=",
		theme.Ink,
		theme.Accent,
	} {
		if !strings.Contains(rich, want) {
			t.Fatalf("富文本 HTML 缺少内联样式 %q:\n%s", want, rich)
		}
	}
}

func TestRelativeMarkdownLinkBoundaryAndLightbox(t *testing.T) {
	dir := t.TempDir()
	docA := filepath.Join(dir, "a.md")
	docB := filepath.Join(dir, "sub", "b.md")
	if err := os.MkdirAll(filepath.Dir(docB), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docA, []byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docB, []byte("# B\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !pathWithinBase(dir, docB) {
		t.Fatal("子目录文档应在基准目录内")
	}
	if pathWithinBase(dir, filepath.Join(filepath.Dir(dir), "escape.md")) {
		t.Fatal("越界路径不应被允许")
	}

	// 灯箱打开、缩放钳制与关闭。
	app, _ := newTestApp(t)
	pic := nativeeditor.DecodeSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80"><rect width="120" height="80"/></svg>`))
	if pic == nil {
		t.Fatal("DecodeSVG 失败")
	}
	app.openLightbox(pic, "示意图")
	if !app.lightboxOpen || app.lightboxZoom != 1 || app.lightboxAlt != "示意图" {
		t.Fatalf("灯箱打开状态异常: open=%v zoom=%v alt=%q", app.lightboxOpen, app.lightboxZoom, app.lightboxAlt)
	}
	app.stepLightboxZoom(5)
	if app.lightboxZoom != 3.0 {
		t.Fatalf("缩放上限应为 3.0，实际 %v", app.lightboxZoom)
	}
	app.stepLightboxZoom(-5)
	if app.lightboxZoom != 0.5 {
		t.Fatalf("缩放下限应为 0.5，实际 %v", app.lightboxZoom)
	}
	app.closeLightbox()
	if app.lightboxOpen || app.lightboxPic != nil {
		t.Fatal("关闭灯箱后应清理状态")
	}
}

func TestDocStatsAndMarkdownTOC(t *testing.T) {
	md := "# 总标题\n\n第一段包含 Hello World 和中文。\n\n## 第二节\n\n### 小节\n"
	st := computeNativeDocStats(md)
	if st.words <= 0 || st.han <= 0 || st.paragraphs != 4 || st.lines < 7 {
		t.Fatalf("文档统计异常: %+v", st)
	}
	toc := buildMarkdownTOC(md)
	want := "- 总标题\n  - 第二节\n    - 小节"
	if toc != want {
		t.Fatalf("目录生成异常:\ngot:\n%s\nwant:\n%s", toc, want)
	}
}

func TestSessionScrollPersistence(t *testing.T) {
	dir := t.TempDir()
	docPath := filepath.Join(dir, "long.md")
	s := nativeSession{
		Paths:  []string{docPath},
		Active: docPath,
		Scroll: map[string]float32{docPath: 320, "relative.md": 100, filepath.Join(dir, "zero.md"): 0},
	}
	norm, ok := normalizeNativeSession(s)
	if !ok {
		t.Fatal("normalizeNativeSession 应返回 ok=true")
	}
	if len(norm.Scroll) != 1 || norm.Scroll[docPath] != 320 {
		t.Fatalf("滚动位置归一化异常: %+v", norm.Scroll)
	}
}

func TestDocumentCheckAndAnchorRepair(t *testing.T) {
	dir := t.TempDir()
	docA := filepath.Join(dir, "a.md")
	docB := filepath.Join(dir, "b.md")
	if err := os.WriteFile(docB, []byte("# B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	md := strings.Join([]string{
		"# 第一章 介绍",
		"",
		"有效文档链接：[B](./b.md)，失效文档链接：[C](./missing.md)。",
		"有效锚点：[回到介绍](#第一章-介绍)，失效锚点：[坏锚点](#不存在)。",
		"缺失图片：![图](./assets/nope.png)，远程图片不误报：![远](https://example.com/a.png)。",
	}, "\n")
	if err := os.WriteFile(docA, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	issues, anchors := checkDocumentIssues(md, docA, dir)
	if len(anchors) != 1 || anchors[0].slug != "第一章-介绍" {
		t.Fatalf("标题锚点解析异常: %+v", anchors)
	}
	if len(issues) != 3 {
		t.Fatalf("预期检出 3 个问题（缺图/断链/失效锚点），实际 %d 个: %+v", len(issues), issues)
	}
	kinds := map[string]bool{}
	for _, it := range issues {
		kinds[it.kind] = true
	}
	if !kinds["image"] || !kinds["link"] || !kinds["anchor"] {
		t.Fatalf("问题分类不完整: %+v", issues)
	}

	fixed, ok := fixAnchorInMarkdown(md, "#不存在", "#"+anchors[0].slug)
	if !ok || !strings.Contains(fixed, "[坏锚点](#第一章-介绍)") {
		t.Fatalf("修复锚点失败: ok=%v fixed=%q", ok, fixed)
	}
}

func TestOpenFolderShortcutDefault(t *testing.T) {
	s := defaultNativeShortcuts()
	if s.OpenFolder != "Mod-Shift-o" {
		t.Fatalf("OpenFolder 默认快捷键应为 Mod-Shift-o，实际 = %q", s.OpenFolder)
	}
	if ptr := s.binding("openFolder"); ptr == nil || *ptr != "Mod-Shift-o" {
		t.Fatalf("binding(openFolder) 异常: %v", ptr)
	}
	if other := shortcutConflict(s, "find", "Mod-Shift-o"); other != "openFolder" {
		t.Fatalf("应检测到与 openFolder 冲突，实际 = %q", other)
	}
}

func TestHandleLaunchArgsAndWorkspaceNodeBoundary(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "notes")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	docPath := filepath.Join(dir, "hello.md")
	if err := os.WriteFile(docPath, []byte("# hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _ := newTestApp(t)
	handleLaunchArgs(app, []string{"-psn_0_12345", "notes", "hello.md", "--action=new"}, dir)
	if app.pendingFolder != subDir {
		t.Fatalf("pendingFolder = %q，期望 %q", app.pendingFolder, subDir)
	}
	if app.pendingAction != "new" {
		t.Fatalf("pendingAction = %q，期望 %q", app.pendingAction, "new")
	}
	if got := app.files.takePending(); got != docPath {
		t.Fatalf("queued file = %q，期望 %q", got, docPath)
	}

	if _, err := app.workspace.SwitchProject(dir); err != nil {
		t.Fatalf("切换工作区失败: %v", err)
	}
	wantDoc := docPath
	if resolved, err := filepath.EvalSymlinks(docPath); err == nil {
		wantDoc = resolved
	}
	if full, ok := app.workspaceNodePath(workspace.Node{Path: "hello.md"}); !ok || full != wantDoc {
		t.Fatalf("合法工作区路径校验失败: full=%q ok=%v want=%q", full, ok, wantDoc)
	}
	for _, bad := range []string{"", ".", "..", "../escape.md"} {
		if full, ok := app.workspaceNodePath(workspace.Node{Path: bad}); ok {
			t.Fatalf("越界工作区路径 %q 不应被放行，得到 %q", bad, full)
		}
	}
}
