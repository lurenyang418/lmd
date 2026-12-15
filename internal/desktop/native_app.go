package desktop

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/ai"
	"leafmark/internal/assets"
	"leafmark/internal/documents"
	"leafmark/internal/exporttheme"
	"leafmark/internal/nativeeditor"
	"leafmark/internal/workspace"
)

// documentEditor 是原生编辑器对桌面装配暴露的能力。真实类型由其他包实现。
type documentEditor interface {
	View()
	Markdown() string
	Changed() bool
	Undo()
	Redo()
	Format(name string)
	InsertLink(label, url string)
	InsertImage(alt, path string)
	Find(query string) bool
	FontSize(size float32)
	// SetReadPicture 的参数是 Markdown 里的图片路径，不是调用方已经准备好的 data URI。
	// 桌面闭包用当前文档授权读取；返回 nil 时编辑器保留替代文字。
	SetReadPicture(fn func(markdownPath string) *nativeeditor.Picture)
	Text() string
	Selection() (start, end int)
	SetSelection(start, end int)
	HandleInput(ev ui.InputEvent) bool
}

// newDocumentEditor 创建始终排版的原生编辑器。正式文件接 nativeeditor，测试文件换成桩。

// nativeTab 一个标签持有自己的编辑器，切换时保留撤销栈。
type nativeTab struct {
	id     string
	editor documentEditor
}

// nativeSettings 是原生窗口的偏好设置，保存在本机配置目录。
type nativeSettings struct {
	Font         string             `json:"font"` // 预设（newsreader、serif、sans、mono）或本机系统字体名
	FontSize     float32            `json:"fontSize"`
	LineHeight   float32            `json:"lineHeight"`
	ReadingWidth string             `json:"readingWidth"` // narrow、comfort、wide
	Theme        string             `json:"theme"`
	AutoSave     bool               `json:"autoSave"`
	FocusMode    bool               `json:"focusMode"`
	Typewriter   bool               `json:"typewriter"`
	SidebarWidth float32            `json:"sidebarWidth"` // 侧栏宽度，含四周外边距
	Export       exporttheme.Config `json:"export"`
	Shortcuts    nativeShortcuts    `json:"shortcuts"`
	ImageHost    assets.S3Config    `json:"imageHost"`
	AI           ai.Config          `json:"ai"`
}

func defaultNativeSettings() nativeSettings {
	return nativeSettings{
		Font: "newsreader", FontSize: 16, LineHeight: 1.4, ReadingWidth: "comfort", Theme: "system", AutoSave: true, SidebarWidth: sidebarDefaultWidth,
		Export: exporttheme.DefaultConfig(), Shortcuts: defaultNativeShortcuts(),
	}
}

// editorFonts 是四种内置正文字体预设的回退列表；空串表示编辑器内置的默认列表。
var editorFonts = map[string]string{
	"newsreader": "",
	"serif":      `"Songti SC", "STSong", "Noto Serif CJK SC", "SimSun", Georgia, serif`,
	"sans":       `system-ui, -apple-system, "Segoe UI", "PingFang SC", "Noto Sans CJK SC", "Microsoft YaHei", sans-serif`,
	"mono":       `"Geist Mono", "SFMono-Regular", "Consolas", monospace`,
}

// customFontFallback 为用户选择的自定义系统字体补齐中文与系统回退链，避免纯英文字体缺字。
const customFontFallback = `"Songti SC", "STSong", "PingFang SC", "Noto Sans CJK SC", "Microsoft YaHei", sans-serif`

// listSystemFonts 是枚举本机字体的入口，默认走 MyGo，测试可替换为固定列表。
var listSystemFonts = ui.FontFamilies

func validCustomFont(name string) bool {
	if name == "" || len(name) > 128 || strings.TrimSpace(name) != name {
		return false
	}
	if name[0] == '.' || name[0] == '@' {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`"',;{}\`, r) {
			return false
		}
	}
	return true
}

func resolveEditorFont(font string) string {
	if family, ok := editorFonts[font]; ok {
		return family
	}
	if validCustomFont(font) {
		return `"` + font + `", ` + customFontFallback
	}
	return ""
}

func fontDisplayLabel(font string) string {
	for i, id := range settingsFontIDs {
		if id == font {
			return settingsFontLabels[i]
		}
	}
	if validCustomFont(font) {
		return font
	}
	return settingsFontLabels[0]
}

func fontIDForLabel(label string) string {
	name := strings.TrimSpace(label)
	for i, preset := range settingsFontLabels {
		if strings.EqualFold(name, preset) {
			return settingsFontIDs[i]
		}
	}
	if _, ok := editorFonts[name]; ok {
		return name
	}
	if validCustomFont(name) {
		return name
	}
	return ""
}

func collectSystemFontNames(families []ui.FontFamily) []string {
	seen := map[string]bool{}
	for _, preset := range settingsFontLabels {
		seen[strings.ToLower(preset)] = true
	}
	for id := range editorFonts {
		seen[strings.ToLower(id)] = true
	}
	var out []string
	for _, f := range families {
		name := strings.TrimSpace(f.Name)
		if !validCustomFont(name) {
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, name)
	}
	return out
}

func buildFontOptions(current string, systemFonts []string) []string {
	out := make([]string, 0, len(settingsFontLabels)+len(systemFonts)+1)
	out = append(out, settingsFontLabels...)
	label := fontDisplayLabel(current)
	hasCurrent := false
	for _, preset := range settingsFontLabels {
		if preset == label {
			hasCurrent = true
			break
		}
	}
	if !hasCurrent {
		for _, name := range systemFonts {
			if name == label {
				hasCurrent = true
				break
			}
		}
		if !hasCurrent && validCustomFont(label) {
			out = append(out, label)
		}
	}
	out = append(out, systemFonts...)
	return out
}

var readingWidths = map[string]float32{"narrow": 600, "comfort": 856, "wide": 1040}

// normalized 逐字段校验设置，不合法的值回落默认。
func (s nativeSettings) normalized() nativeSettings {
	out := defaultNativeSettings()
	if _, ok := editorFonts[s.Font]; ok || validCustomFont(s.Font) {
		out.Font = s.Font
	}
	if s.FontSize >= 12 && s.FontSize <= 28 {
		out.FontSize = float32(int(s.FontSize + .5))
	}
	if s.LineHeight >= 1.3 && s.LineHeight <= 2.2 {
		out.LineHeight = s.LineHeight
	}
	if _, ok := readingWidths[s.ReadingWidth]; ok {
		out.ReadingWidth = s.ReadingWidth
	}
	switch s.Theme {
	case "light", "dark", "system":
		out.Theme = s.Theme
	}
	out.AutoSave, out.FocusMode, out.Typewriter = s.AutoSave, s.FocusMode, s.Typewriter
	if s.SidebarWidth >= sidebarMinWidth && s.SidebarWidth <= sidebarMaxWidth {
		out.SidebarWidth = float32(int(s.SidebarWidth + .5))
	}
	out.Export = s.Export.Normalized()
	out.Shortcuts = checkedShortcuts(s.Shortcuts)
	out.ImageHost = assets.S3Config{
		Enabled:         s.ImageHost.Enabled,
		Endpoint:        strings.TrimSpace(s.ImageHost.Endpoint),
		Bucket:          strings.TrimSpace(s.ImageHost.Bucket),
		Region:          strings.TrimSpace(s.ImageHost.Region),
		AccessKeyID:     strings.TrimSpace(s.ImageHost.AccessKeyID),
		SecretAccessKey: strings.TrimSpace(s.ImageHost.SecretAccessKey),
		PublicURL:       strings.TrimSpace(s.ImageHost.PublicURL),
		PathPrefix:      strings.TrimSpace(s.ImageHost.PathPrefix),
		ForcePathStyle:       s.ImageHost.ForcePathStyle,
		DisableFallbackLocal: s.ImageHost.DisableFallbackLocal,
	}
	out.AI = ai.Config{
		Enabled: s.AI.Enabled,
		BaseURL: strings.TrimSpace(s.AI.BaseURL),
		Model:   strings.TrimSpace(s.AI.Model),
		APIKey:  strings.TrimSpace(s.AI.APIKey),
	}
	return out
}

// 侧栏宽度的默认值与拖动范围。
const (
	sidebarDefaultWidth = 240
	sidebarMinWidth     = 200
	sidebarMaxWidth     = 520
)

type nativeEditorKey struct {
	id string
	ed documentEditor
}

type nativeThemeKey struct {
	theme    string
	fontSize float32
}

// nativeApp 是主窗口的全部界面状态。View 只在主线程读取；后台 IO 经 Window.Update 写回。
type nativeApp struct {
	files     *Files
	workspace *Workspace
	assets    *Assets
	updates   *Updates

	mu     sync.Mutex
	writes sync.WaitGroup // 后台写设置与草稿的协程，测试清理前等它们结束
	win    *mygo.Window
	uiCtx  *ui.Context

	// MyGo 1.0 保留模式响应式信号。
	uiRev                *ui.Signal[uint64]
	editorKeySig         *ui.Signal[nativeEditorKey]
	themeKeySig          *ui.Signal[nativeThemeKey]
	shortcutsSig         *ui.Signal[nativeShortcuts]
	settingsOnSig        *ui.Signal[bool]
	settingsSecSig       *ui.Signal[string]
	sidebarSig           *ui.Signal[float32]
	sidebarWidthSig      *ui.Signal[float32]
	sidebarModeSig       *ui.Signal[string]
	findOnSig            *ui.Signal[bool]
	findQuerySig         *ui.Signal[string]
	replaceTextSig       *ui.Signal[string]
	navQuerySig          *ui.Signal[string]
	promptOpenSig        *ui.Signal[bool]
	promptTextSig        *ui.Signal[string]
	rawOpenSig           *ui.Signal[bool]
	rawTextSig           *ui.Signal[string]
	exportOpenSig        *ui.Signal[bool]
	customThemeOpenSig   *ui.Signal[bool]
	customThemeNameSig   *ui.Signal[string]
	customThemePaperSig  *ui.Signal[string]
	customThemeInkSig    *ui.Signal[string]
	customThemeAccentSig *ui.Signal[string]
	customThemeCodeBGSig *ui.Signal[string]
	shortcutOpenSig      *ui.Signal[bool]
	shortcutQuerySig     *ui.Signal[string]
	shortcutHelpOpenSig  *ui.Signal[bool]
	shortcutHelpQuerySig *ui.Signal[string]
	paletteOpenSig       *ui.Signal[bool]
	paletteQuerySig      *ui.Signal[string]
	quickOpenSig         *ui.Signal[bool]
	quickQuerySig        *ui.Signal[string]
	wsSearchOpenSig      *ui.Signal[bool]
	wsSearchQuerySig     *ui.Signal[string]
	s3EnabledSig         *ui.Signal[bool]
	s3EndpointSig        *ui.Signal[string]
	s3BucketSig          *ui.Signal[string]
	s3RegionSig          *ui.Signal[string]
	s3AccessKeySig       *ui.Signal[string]
	s3SecretKeySig       *ui.Signal[string]
	s3PublicURLSig       *ui.Signal[string]
	s3PathPrefixSig      *ui.Signal[string]
	aiEnabledSig         *ui.Signal[bool]
	aiBaseURLSig         *ui.Signal[string]
	aiModelSig           *ui.Signal[string]
	aiModelsSig          *ui.Signal[[]string]
	aiAPIKeySig          *ui.Signal[string]
	aiOpenSig            *ui.Signal[bool]
	aiPromptSig          *ui.Signal[string]
	aiResultSig          *ui.Signal[string]
	lightboxOpenSig      *ui.Signal[bool]
	checkOpenSig         *ui.Signal[bool]
	updateOpenSig        *ui.Signal[bool]
	fontLabelSig         *ui.Signal[string]
	fontOptionsSig       *ui.Signal[[]string]

	tabs          []*nativeTab
	closedTabs    []string // 最近关闭的磁盘文档路径栈，供 Mod+Shift+T 恢复
	current       int
	tabDragID     string  // 正在拖动排序的标签 ID
	tabDragStartX float32 // 最近一次交换或按下时的窗口横坐标
	tabDragMoved  bool    // 本次拖动是否实际改变了标签顺序
	visibleTabID  string // 仅在切换标签时滚动定位，允许用户自由横向浏览。
	tabScroll     *ui.ScrollState
	sidebar       float32
	sidebarDrag   bool    // 正在拖动侧栏边缘，松手时才保存宽度
	sidebarFrom   float32 // 按下时指针在窗口中的横坐标
	sidebarStart  float32 // 按下时的侧栏宽度
	effectiveDark bool    // 当前原生界面的实际主题，包含跟随系统的结果。
	// 实例级主题缓存，避免 View 每帧重建 *ui.Theme。
	cachedTheme         *ui.Theme
	cachedThemeDark     bool
	cachedThemeFontSize float32

	// 空值与 outline 都显示原版默认的大纲页。
	sidebarMode     string
	navQuery        string
	navTreeGen      uint64
	navTreePtr      *workspace.Node
	navTreeLen      int
	navFilterKey    string
	navFilterMap    map[string]bool
	settingsSection string
	outlineMarkdown string
	outlineSource   bool
	statsMarkdown   string // 状态栏字数对应的原文
	statsWords      int
	outlineHeadings []nativeHeading

	settings         nativeSettings
	settingsOn       bool
	findOn           bool
	findQuery        string
	findNote         string
	findCase         bool
	replaceText      string
	findFocusReplace bool
	reading          bool

	promptOpen bool
	promptText string
	promptKind string
	// promptTitle 与 promptHint 供链接以外的输入框使用。
	promptTitle string
	promptHint  string
	promptOK    func(string)

	notice string

	tree       []workspace.Node
	folderName string
	folderPath string
	projects   []workspace.Folder
	openDirs   map[string]bool

	// 每次开始一次保存都递增，返回时序号不符说明用户已继续输入，不能用旧正文覆盖。
	saveGen map[string]uint64
	saving  map[string]bool
	// 外部内容冲突后暂停该标签的自动保存，直到重新加载或另存为。
	conflicts map[string]bool
	// 编辑器未提供改动时间时，由桌面侧记下正文变化的时刻，供 2 秒自动保存使用。
	editedAt    map[string]time.Time
	seenText    map[string]string
	scrollCache map[string]float32 // 按文档路径缓存的上次纵向滚动位置

	closed          atomic.Bool
	booted          atomic.Bool
	fontsLoaded     atomic.Bool
	treeGen         atomic.Uint64
	systemFonts     []string
	pendingFolderMu sync.Mutex
	pendingFolder   string
	pendingActionMu sync.Mutex
	pendingAction   string
	explorerMenuOn  bool

	// verifyStep 由原生验证在挂载或帧同步时驱动界面，正式运行保持 nil。
	verifyStep        func()
	sidebarEl         ui.Element
	settingsSidebarEl ui.Element
	closePrompt           bool
	unrestored            []nativeDraft
	recoveryBlocked       bool
	sessionBlocked        bool
	sessionReady          bool
	updateBusy            bool
	recoveryAt            time.Time
	recoveryPending       bool // 有尚未经 persistRecovery 核对的草稿变化
	recoveryCacheMu       sync.Mutex
	lastRecoveryValid     bool
	lastRecoveryDir       string
	lastRecoveryJSON      string
	lastRecoveryTicket    uint64
	// externalAt 与 externalBusy 控制对当前文档磁盘变化的轮询。
	externalAt         time.Time
	externalBusy       bool
	exporting          bool
	exportOpen         bool
	exportFormat       string
	exportDraft        exporttheme.Config
	customExportThemes []exporttheme.Theme
	customThemeOpen    bool
	customThemeEditID  string
	customThemeName    string
	customThemePaper   string
	customThemeInk     string
	customThemeAccent  string
	customThemeCodeBG  string
	customThemeSans    bool
	customThemeMono    bool
	customThemeStatus  string

	paletteOpen  bool
	paletteQuery string
	paletteIndex int
	quickOpen       bool
	quickQuery      string
	quickIndex      int
	wsSearchOpen    bool
	wsSearchQuery   string
	wsSearchIndex   int
	wsSearchGen     uint64
	wsSearchBusy    bool
	wsSearchResults []workspace.SearchMatch

	// 设置页的临时状态。
	updateNote          string
	updateOpen          bool
	updateDownloading   bool // 正在下载或安装，弹窗显示进度条
	updateCancel        context.CancelFunc
	updateProgressReset func()
	updateDownloaded    int64
	updateTotal         int64
	updateError         string
	updateNotesScroll   *ui.ScrollState
	confirmClear        string
	settingsStatus      string
	s3TestBusy          bool
	s3TestStatus        string
	aiTestBusy          bool
	aiTestStatus        string
	aiModels            []string
	aiModelsBusy        bool

	// AI 写作助手弹窗状态。
	aiOpen    bool
	aiMode    string // "rewrite" 或 "generate"
	aiAction  string
	aiTabID   string
	aiSource  string
	aiContext string
	aiPrompt  string
	aiResult  string
	aiError   string
	aiBusy    bool
	aiGen     uint64
	aiCancel  context.CancelFunc

	// 图片灯箱预览状态。
	lightboxOpen bool
	lightboxPic  *nativeeditor.Picture
	lightboxAlt  string
	lightboxZoom float32

	// 文档体检弹窗状态。
	checkOpen    bool
	checkIssues  []docIssue
	checkAnchors []headingAnchor
	shortcutOpen        bool
	shortcutAction      string
	shortcutCandidate   string
	shortcutStatus      string
	shortcutRecording   bool
	shortcutQuery       string
	shortcutHelpOpen    bool
	shortcutHelpQuery   string

	// 公式、图表等原文块的源码编辑框。
	rawOpen bool
	rawText string
	rawOK   func(string)
}

func newNativeApp(files *Files, workspace *Workspace, assetStore *Assets, updates *Updates) *nativeApp {
	app := &nativeApp{
		files: files, workspace: workspace, assets: assetStore, updates: updates,
		sidebar: 248, settings: defaultNativeSettings(),
		tabScroll: ui.NewScrollState(), updateNotesScroll: ui.NewScrollState(),
		openDirs: map[string]bool{}, saveGen: map[string]uint64{}, saving: map[string]bool{}, conflicts: map[string]bool{},
		editedAt: map[string]time.Time{}, seenText: map[string]string{}, scrollCache: map[string]float32{},
	}
	if assetStore != nil {
		assetStore.SetS3Config(app.settings.ImageHost)
	}
	return app
}

func (a *nativeApp) ensureSignals() {
	if a.uiRev != nil {
		return
	}
	a.uiRev = ui.NewSignal[uint64](0)
	a.editorKeySig = ui.NewSignal(a.currentEditorKey())
	a.themeKeySig = ui.NewSignal(nativeThemeKey{theme: a.settings.Theme, fontSize: a.settings.FontSize})
	a.shortcutsSig = ui.NewSignal(a.settings.Shortcuts)
	a.settingsOnSig = ui.NewSignal(a.settingsOn)
	a.settingsSecSig = ui.NewSignal(a.settingsSection)
	a.sidebarSig = ui.NewSignal(a.sidebar)
	a.sidebarWidthSig = ui.NewSignal(a.settings.SidebarWidth)
	a.sidebarModeSig = ui.NewSignal(a.sidebarMode)
	a.findOnSig = ui.NewSignal(a.findOn)
	a.findQuerySig = ui.NewSignal(a.findQuery)
	a.replaceTextSig = ui.NewSignal(a.replaceText)
	a.navQuerySig = ui.NewSignal(a.navQuery)
	a.promptOpenSig = ui.NewSignal(a.promptOpen)
	a.promptTextSig = ui.NewSignal(a.promptText)
	a.rawOpenSig = ui.NewSignal(a.rawOpen)
	a.rawTextSig = ui.NewSignal(a.rawText)
	a.exportOpenSig = ui.NewSignal(a.exportOpen)
	a.customThemeOpenSig = ui.NewSignal(a.customThemeOpen)
	a.customThemeNameSig = ui.NewSignal(a.customThemeName)
	a.customThemePaperSig = ui.NewSignal(a.customThemePaper)
	a.customThemeInkSig = ui.NewSignal(a.customThemeInk)
	a.customThemeAccentSig = ui.NewSignal(a.customThemeAccent)
	a.customThemeCodeBGSig = ui.NewSignal(a.customThemeCodeBG)
	a.shortcutOpenSig = ui.NewSignal(a.shortcutOpen)
	a.shortcutQuerySig = ui.NewSignal(a.shortcutQuery)
	a.shortcutHelpOpenSig = ui.NewSignal(a.shortcutHelpOpen)
	a.shortcutHelpQuerySig = ui.NewSignal(a.shortcutHelpQuery)
	a.paletteOpenSig = ui.NewSignal(a.paletteOpen)
	a.paletteQuerySig = ui.NewSignal(a.paletteQuery)
	a.quickOpenSig = ui.NewSignal(a.quickOpen)
	a.quickQuerySig = ui.NewSignal(a.quickQuery)
	a.wsSearchOpenSig = ui.NewSignal(a.wsSearchOpen)
	a.wsSearchQuerySig = ui.NewSignal(a.wsSearchQuery)
	a.s3EnabledSig = ui.NewSignal(a.settings.ImageHost.Enabled)
	a.s3EndpointSig = ui.NewSignal(a.settings.ImageHost.Endpoint)
	a.s3BucketSig = ui.NewSignal(a.settings.ImageHost.Bucket)
	a.s3RegionSig = ui.NewSignal(a.settings.ImageHost.Region)
	a.s3AccessKeySig = ui.NewSignal(a.settings.ImageHost.AccessKeyID)
	a.s3SecretKeySig = ui.NewSignal(a.settings.ImageHost.SecretAccessKey)
	a.s3PublicURLSig = ui.NewSignal(a.settings.ImageHost.PublicURL)
	a.s3PathPrefixSig = ui.NewSignal(a.settings.ImageHost.PathPrefix)
	a.aiEnabledSig = ui.NewSignal(a.settings.AI.Enabled)
	a.aiBaseURLSig = ui.NewSignal(a.settings.AI.BaseURL)
	a.aiModelSig = ui.NewSignal(a.settings.AI.Model)
	a.aiModelsSig = ui.NewSignalFunc(buildAIModelOptions(a.settings.AI.Model, a.aiModels), slices.Equal)
	a.aiAPIKeySig = ui.NewSignal(a.settings.AI.APIKey)
	a.aiOpenSig = ui.NewSignal(a.aiOpen)
	a.aiPromptSig = ui.NewSignal(a.aiPrompt)
	a.aiResultSig = ui.NewSignal(a.aiResult)
	a.lightboxOpenSig = ui.NewSignal(a.lightboxOpen)
	a.checkOpenSig = ui.NewSignal(a.checkOpen)
	a.updateOpenSig = ui.NewSignal(a.updateOpen)
	a.fontLabelSig = ui.NewSignal(fontDisplayLabel(a.settings.Font))
	a.fontOptionsSig = ui.NewSignalFunc(buildFontOptions(a.settings.Font, a.systemFonts), slices.Equal)
	if a.tabScroll == nil {
		a.tabScroll = ui.NewScrollState()
	}
	if a.updateNotesScroll == nil {
		a.updateNotesScroll = ui.NewScrollState()
	}
}

func setIfChanged[T comparable](sig *ui.Signal[T], v T) {
	if sig != nil && sig.Peek() != v {
		sig.Set(v)
	}
}

func (a *nativeApp) currentEditorKey() nativeEditorKey {
	if tab := a.active(); tab != nil {
		return nativeEditorKey{id: tab.id, ed: tab.editor}
	}
	return nativeEditorKey{}
}

// syncSignals 把 nativeApp 上的字段状态同步到保留模式信号，供视图局部刷新。
func (a *nativeApp) syncSignals() {
	a.ensureSignals()
	setIfChanged(a.editorKeySig, a.currentEditorKey())
	setIfChanged(a.themeKeySig, nativeThemeKey{theme: a.settings.Theme, fontSize: a.settings.FontSize})
	setIfChanged(a.shortcutsSig, a.settings.Shortcuts)
	setIfChanged(a.settingsOnSig, a.settingsOn)
	setIfChanged(a.settingsSecSig, a.settingsSection)
	setIfChanged(a.sidebarSig, a.sidebar)
	setIfChanged(a.sidebarWidthSig, a.settings.SidebarWidth)
	setIfChanged(a.sidebarModeSig, a.sidebarMode)
	setIfChanged(a.findOnSig, a.findOn)
	setIfChanged(a.findQuerySig, a.findQuery)
	setIfChanged(a.replaceTextSig, a.replaceText)
	setIfChanged(a.navQuerySig, a.navQuery)
	setIfChanged(a.promptOpenSig, a.promptOpen)
	setIfChanged(a.promptTextSig, a.promptText)
	setIfChanged(a.rawOpenSig, a.rawOpen)
	setIfChanged(a.rawTextSig, a.rawText)
	setIfChanged(a.exportOpenSig, a.exportOpen)
	setIfChanged(a.customThemeOpenSig, a.customThemeOpen)
	setIfChanged(a.customThemeNameSig, a.customThemeName)
	setIfChanged(a.customThemePaperSig, a.customThemePaper)
	setIfChanged(a.customThemeInkSig, a.customThemeInk)
	setIfChanged(a.customThemeAccentSig, a.customThemeAccent)
	setIfChanged(a.customThemeCodeBGSig, a.customThemeCodeBG)
	setIfChanged(a.shortcutOpenSig, a.shortcutOpen)
	setIfChanged(a.shortcutQuerySig, a.shortcutQuery)
	setIfChanged(a.shortcutHelpOpenSig, a.shortcutHelpOpen)
	setIfChanged(a.shortcutHelpQuerySig, a.shortcutHelpQuery)
	setIfChanged(a.paletteOpenSig, a.paletteOpen)
	setIfChanged(a.paletteQuerySig, a.paletteQuery)
	setIfChanged(a.quickOpenSig, a.quickOpen)
	setIfChanged(a.quickQuerySig, a.quickQuery)
	setIfChanged(a.wsSearchOpenSig, a.wsSearchOpen)
	setIfChanged(a.wsSearchQuerySig, a.wsSearchQuery)
	setIfChanged(a.s3EnabledSig, a.settings.ImageHost.Enabled)
	setIfChanged(a.s3EndpointSig, a.settings.ImageHost.Endpoint)
	setIfChanged(a.s3BucketSig, a.settings.ImageHost.Bucket)
	setIfChanged(a.s3RegionSig, a.settings.ImageHost.Region)
	setIfChanged(a.s3AccessKeySig, a.settings.ImageHost.AccessKeyID)
	setIfChanged(a.s3SecretKeySig, a.settings.ImageHost.SecretAccessKey)
	setIfChanged(a.s3PublicURLSig, a.settings.ImageHost.PublicURL)
	setIfChanged(a.s3PathPrefixSig, a.settings.ImageHost.PathPrefix)
	setIfChanged(a.aiEnabledSig, a.settings.AI.Enabled)
	setIfChanged(a.aiBaseURLSig, a.settings.AI.BaseURL)
	setIfChanged(a.aiModelSig, a.settings.AI.Model)
	if a.aiModelsSig != nil {
		next := buildAIModelOptions(a.settings.AI.Model, a.aiModels)
		if !slices.Equal(a.aiModelsSig.Peek(), next) {
			a.aiModelsSig.Set(next)
		}
	}
	setIfChanged(a.aiAPIKeySig, a.settings.AI.APIKey)
	setIfChanged(a.aiOpenSig, a.aiOpen)
	setIfChanged(a.aiPromptSig, a.aiPrompt)
	setIfChanged(a.aiResultSig, a.aiResult)
	setIfChanged(a.lightboxOpenSig, a.lightboxOpen)
	setIfChanged(a.checkOpenSig, a.checkOpen)
	setIfChanged(a.updateOpenSig, a.updateOpen)
	setIfChanged(a.fontLabelSig, fontDisplayLabel(a.settings.Font))
	if a.fontOptionsSig != nil {
		next := buildFontOptions(a.settings.Font, a.systemFonts)
		if !slices.Equal(a.fontOptionsSig.Peek(), next) {
			a.fontOptionsSig.Set(next)
		}
	}
}

// notify 在主线程同步全部信号并递增界面版本，驱动保留模式视图更新。
func (a *nativeApp) notify() {
	if a.uiRev == nil {
		return
	}
	a.syncSignals()
	a.uiRev.Set(a.uiRev.Peek() + 1)
}

func (a *nativeApp) attach(win *mygo.Window) {
	a.mu.Lock()
	a.win = win
	a.mu.Unlock()
	a.syncWindowTheme(nativeThemeSource(a.settings.Theme))
}

func (a *nativeApp) window() *mygo.Window {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.win
}

// update 把后台结果送回主线程。窗口已关闭时丢弃，避免关闭后改界面。
func (a *nativeApp) update(fn func()) {
	if a.closed.Load() {
		return
	}
	win := a.window()
	if win == nil || win.IsDestroyed() {
		return
	}
	win.Update(func() {
		if a.closed.Load() {
			return
		}
		fn()
		a.notify()
	})
}

func (a *nativeApp) active() *nativeTab {
	if a.current < 0 || a.current >= len(a.tabs) {
		return nil
	}
	return a.tabs[a.current]
}

func (a *nativeApp) tabByID(id string) *nativeTab {
	for _, tab := range a.tabs {
		if tab.id == id {
			return tab
		}
	}
	return nil
}

func (a *nativeApp) document(id string) (documents.Document, bool) {
	if a == nil || a.files == nil || a.files.store == nil || id == "" {
		return documents.Document{}, false
	}
	return a.files.store.Get(id)
}

func (a *nativeApp) syncEditor(tab *nativeTab) {
	if tab == nil || tab.editor == nil {
		return
	}
	_ = tab.editor.Changed()
	if err := a.files.store.Draft(tab.id, tab.editor.Markdown()); err != nil && !errors.Is(err, documents.ErrStale) {
		log.Printf("同步草稿失败：%v", err)
	}
}

func (a *nativeApp) syncAll() {
	for _, tab := range a.tabs {
		a.syncEditor(tab)
	}
}

func (a *nativeApp) adopt(doc documents.Document, markdown string) {
	if markdown == "" {
		markdown = doc.Content
	}
	// 同一标签再次打开时保留编辑器和撤销历史，只切过去。
	for i, old := range a.tabs {
		if old.id == doc.ID {
			a.syncEditor(a.active())
			changed := a.current != i
			a.current = i
			_, _ = a.files.store.Select(doc.ID)
			a.refreshTitle()
			if changed {
				a.persistSession()
			}
			a.notify()
			return
		}
	}
	editor := newDocumentEditor(markdown)
	a.configureEditor(editor)
	a.connectEditor(editor)
	if a.assets != nil {
		id := doc.ID
		assets := a.assets
		editor.SetReadPicture(imageReader(assets, id))
		a.attachPasteImage(editor, id)
	}
	if doc.Path != "" {
		if y := a.scrollCache[filepath.Clean(doc.Path)]; y > 0 {
			if scroller, ok := editor.(interface{ SetScrollY(float32) }); ok {
				scroller.SetScrollY(y)
			}
		}
	}
	a.syncEditor(a.active())
	a.seenText[doc.ID] = markdown
	a.tabs = append(a.tabs, &nativeTab{id: doc.ID, editor: editor})
	a.current = len(a.tabs) - 1
	_, _ = a.files.store.Select(doc.ID)
	a.refreshTitle()
	if doc.Path != "" {
		a.persistSession()
	}
	a.notify()
}

// replaceEditor 只用于外部重新加载，刻意丢掉旧撤销历史。
func (a *nativeApp) replaceEditor(id, markdown string) {
	tab := a.tabByID(id)
	if tab == nil {
		return
	}
	fresh := newDocumentEditor(markdown)
	a.configureEditor(fresh)
	a.connectEditor(fresh)
	if a.assets != nil {
		fresh.SetReadPicture(imageReader(a.assets, id))
		a.attachPasteImage(fresh, id)
	}
	tab.editor = fresh
	delete(a.seenText, id)
	delete(a.editedAt, id)
	a.refreshTitle()
	a.notify()
}

func (a *nativeApp) attachPasteImage(editor documentEditor, id string) {
	if a.assets == nil {
		return
	}
	setter, ok := editor.(interface{ SetPasteImage(func([]byte) (string, bool)) })
	if !ok {
		return
	}
	store := a.assets
	setter.SetPasteImage(func(raw []byte) (string, bool) {
		if a.settings.ImageHost.Enabled {
			// 启用 S3 图床时转后台异步上传，避免网络请求阻塞 UI 主线程。
			payload := append([]byte(nil), raw...)
			var done atomic.Bool
			time.AfterFunc(600*time.Millisecond, func() {
				if done.Load() {
					return
				}
				a.update(func() {
					if !done.Load() {
						a.notice = "正在上传图片…"
						a.notify()
					}
				})
			})
			go func() {
				res, err := store.SaveClipboardImage(id, payload)
				done.Store(true)
				a.update(func() {
					if err != nil || res == nil {
						if err != nil {
							a.notice = err.Error()
						}
						return
					}
					target := res.Path
					if target == "" {
						target = res.DataURI
					}
					if target == "" {
						return
					}
					cur := a.tabByID(id)
					if cur == nil || cur.editor == nil || a.reading {
						return
					}
					cur.editor.InsertImage("", target)
					a.syncEditor(cur)
					if res.Warning != "" {
						a.notice = res.Warning
					} else {
						a.notice = "图片已上传并插入"
					}
				})
			}()
			return "", false
		}
		res, err := store.SaveClipboardImage(id, raw)
		if err != nil || res == nil {
			if err != nil {
				a.notice = err.Error()
				a.notify()
			}
			return "", false
		}
		if res.Warning != "" {
			a.notice = res.Warning
			a.notify()
		}
		target := res.Path
		if target == "" {
			target = res.DataURI
		}
		if target == "" {
			return "", false
		}
		return "![](" + target + ")", true
	})
}

func (a *nativeApp) connectEditor(editor documentEditor) {
	if links, ok := editor.(interface{ SetOpenLink(func(string)) }); ok {
		links.SetOpenLink(func(rawURL string) {
			if err := validateExternalURL(rawURL); err != nil {
				a.notice = err.Error()
				a.notify()
				return
			}
			go func() {
				if err := mygo.Shell.OpenExternal(rawURL); err != nil {
					a.update(func() { a.notice = err.Error() })
				}
			}()
		})
	}
	if docs, ok := editor.(interface{ SetOpenDocument(func(string)) }); ok {
		docs.SetOpenDocument(func(relPath string) {
			a.openRelativeMarkdownLink(relPath)
		})
	}
	if imgs, ok := editor.(interface {
		SetOpenImage(func(*nativeeditor.Picture, string))
	}); ok {
		imgs.SetOpenImage(func(pic *nativeeditor.Picture, alt string) {
			a.openLightbox(pic, alt)
		})
	}
	if raw, ok := editor.(rawEditor); ok {
		raw.SetEditRaw(func(index int, source string) { a.editRaw(raw, index, source) })
	}
	if live, ok := editor.(interface{ SetInvalidate(func()) }); ok {
		live.SetInvalidate(func() {
			a.update(func() {})
		})
	}
}

func (a *nativeApp) refreshTitle() {
	win := a.window()
	if win == nil {
		return
	}
	title := "lmd"
	if tab := a.active(); tab != nil {
		if doc, ok := a.document(tab.id); ok {
			mark := ""
			// 不用 Changed：它会清掉尚未同步的改动标记。
			if doc.Dirty || a.pendingEdit(tab) {
				mark = " •"
			}
			title = doc.Name + mark + " — lmd"
		}
	}
	win.SetTitle(title)
}

// pendingEdit 用已见正文判断编辑器里还有没有未同步的修改。
func (a *nativeApp) pendingEdit(tab *nativeTab) bool {
	if tab == nil || tab.editor == nil {
		return false
	}
	seen, ok := a.seenText[tab.id]
	return ok && seen != tab.editor.Markdown()
}

func (a *nativeApp) loadSystemFontsAsync() {
	if !a.fontsLoaded.CompareAndSwap(false, true) {
		return
	}
	go func() {
		names := collectSystemFontNames(listSystemFonts())
		a.update(func() {
			a.systemFonts = names
			a.notify()
		})
	}()
}

func (a *nativeApp) pickEditorFont(label string) {
	id := fontIDForLabel(label)
	if id == "" || id == a.settings.Font {
		return
	}
	a.changeSettings(func(s *nativeSettings) { s.Font = id })
}

func (a *nativeApp) boot() {
	if !a.booted.CompareAndSwap(false, true) {
		return
	}
	a.loadSystemFontsAsync()
	go func() {
		settings := loadNativeSettings()
		customThemes := loadCustomExportThemes()
		explorerMenu := explorerContextMenuEnabled()
		drafts, recoveryOK := readNativeRecoveryState()
		session, sessionOK := readNativeSessionState()
		sessionFiles := loadSessionFiles(session)
		a.update(func() {
			a.recoveryBlocked = !recoveryOK
			a.sessionBlocked = !sessionOK
			a.settings = settings
			a.customExportThemes = customThemes
			a.explorerMenuOn = explorerMenu
			a.applySettings()
			// 启动时已打开的文档全部做成标签，不只保留当前一份。
			for _, doc := range a.files.store.List() {
				if a.tabByID(doc.ID) == nil {
					a.adopt(doc, doc.Content)
				}
			}
			for p, y := range session.Scroll {
				if y > 0 {
					a.scrollCache[p] = y
				}
			}
			a.restoreSession(sessionFiles, session.Active)
			a.restoreDrafts(drafts)
			a.sessionReady = true
			if len(a.tabs) == 0 {
				a.adopt(a.files.Current(), "")
			}
			a.openQueued()
			a.persistSession()
			if !a.drainPendingFolder() {
				a.reloadNavigation()
			}
			a.drainPendingAction()
		})
	}()
}

func (a *nativeApp) applySettings() {
	if a.assets != nil {
		a.assets.SetS3Config(a.settings.ImageHost)
	}
	for _, tab := range a.tabs {
		if tab.editor != nil {
			a.configureEditor(tab.editor)
		}
	}
	a.notify()
}

func (a *nativeApp) setExplorerContextMenuEnabled(on bool) {
	if !supportsExplorerContextMenu() {
		return
	}
	prev := a.explorerMenuOn
	a.explorerMenuOn = on
	a.notify()
	go func() {
		err := setExplorerContextMenu(on)
		a.update(func() {
			if err != nil {
				a.explorerMenuOn = prev
				a.settingsStatus = err.Error()
				return
			}
			a.explorerMenuOn = explorerContextMenuEnabled()
			a.settingsStatus = "调整即时生效"
		})
	}()
}

func (a *nativeApp) testS3Connection() {
	if a.s3TestBusy {
		return
	}
	cfg := a.settings.ImageHost
	a.s3TestBusy = true
	a.s3TestStatus = "正在测试连接…"
	a.notify()
	go func() {
		err := assets.TestS3Connection(context.Background(), cfg)
		a.update(func() {
			a.s3TestBusy = false
			if err != nil {
				a.s3TestStatus = err.Error()
			} else {
				a.s3TestStatus = "连接成功，配置可用。"
			}
			a.notify()
		})
	}()
}

func buildAIModelOptions(current string, remote []string) []string {
	out := make([]string, 0, len(remote)+1)
	cur := strings.TrimSpace(current)
	hasCur := cur == ""
	for _, m := range remote {
		if m == cur {
			hasCur = true
		}
		out = append(out, m)
	}
	if !hasCur {
		out = append([]string{cur}, out...)
	}
	return out
}

func (a *nativeApp) fetchAIModels() {
	if a.aiModelsBusy {
		return
	}
	cfg := a.settings.AI
	a.aiModelsBusy = true
	a.aiTestStatus = "正在拉取模型列表…"
	a.notify()
	go func() {
		models, err := ai.ListModels(context.Background(), cfg)
		a.update(func() {
			a.aiModelsBusy = false
			if err != nil {
				a.aiTestStatus = err.Error()
			} else {
				a.aiModels = models
				if strings.TrimSpace(a.settings.AI.Model) == "" && len(models) > 0 {
					a.changeSettings(func(s *nativeSettings) { s.AI.Model = models[0] })
				}
				a.aiTestStatus = fmt.Sprintf("已获取 %d 个可用模型。", len(models))
			}
			a.notify()
		})
	}()
}

func (a *nativeApp) testAIConnection() {
	if a.aiTestBusy {
		return
	}
	cfg := a.settings.AI
	a.aiTestBusy = true
	a.aiTestStatus = "正在测试连接…"
	a.notify()
	go func() {
		err := ai.TestConnection(context.Background(), cfg)
		a.update(func() {
			a.aiTestBusy = false
			if err != nil {
				a.aiTestStatus = err.Error()
			} else {
				a.aiTestStatus = "连接成功，模型响应正常。"
			}
			a.notify()
		})
	}()
}

// configureEditor 把当前设置应用到一个编辑器。排版相关的方法只有真实编辑器实现。
func (a *nativeApp) configureEditor(editor documentEditor) {
	editor.FontSize(a.settings.FontSize)
	if e, ok := editor.(interface{ SetReadOnly(bool) }); ok {
		e.SetReadOnly(a.reading)
	}
	if e, ok := editor.(interface{ SetFontFamily(string) }); ok {
		e.SetFontFamily(resolveEditorFont(a.settings.Font))
	}
	if e, ok := editor.(interface{ SetLineHeight(float32) }); ok {
		e.SetLineHeight(a.settings.LineHeight)
	}
	if e, ok := editor.(interface{ SetReadingWidth(float32) }); ok {
		e.SetReadingWidth(readingWidths[a.settings.ReadingWidth])
	}
	if e, ok := editor.(interface{ SetFocusMode(bool) }); ok {
		e.SetFocusMode(a.settings.FocusMode)
	}
	if e, ok := editor.(interface{ SetTypewriter(bool) }); ok {
		e.SetTypewriter(a.settings.Typewriter)
	}
}

// changeSettings 修改设置后立即生效并保存。
func (a *nativeApp) changeSettings(change func(s *nativeSettings)) {
	focus := a.settings.FocusMode
	change(&a.settings)
	a.settings = a.settings.normalized()
	if a.settings.FocusMode != focus {
		// 专注模式收起侧栏，关闭后恢复。
		a.sidebar = 248
		if a.settings.FocusMode {
			a.sidebar = 0
		}
	}
	a.applySettings()
	a.persistSettings()
}

func (a *nativeApp) recordScrollPos(tab *nativeTab) {
	if tab == nil || tab.editor == nil {
		return
	}
	doc, ok := a.document(tab.id)
	if !ok || doc.Path == "" {
		return
	}
	scroller, ok := tab.editor.(interface{ ScrollY() float32 })
	if !ok {
		return
	}
	if a.scrollCache == nil {
		a.scrollCache = map[string]float32{}
	}
	clean := filepath.Clean(doc.Path)
	if y := scroller.ScrollY(); y > 0 {
		a.scrollCache[clean] = y
	} else {
		delete(a.scrollCache, clean)
	}
}

func (a *nativeApp) dropTab(id string) {
	if tab := a.tabByID(id); tab != nil {
		a.recordScrollPos(tab)
	}
	if doc, ok := a.document(id); ok && doc.Path != "" {
		a.recordClosedTab(doc.Path)
	}
	for i, tab := range a.tabs {
		if tab.id != id {
			continue
		}
		a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
		if a.current >= len(a.tabs) {
			a.current = len(a.tabs) - 1
		}
		if a.current < 0 {
			a.current = 0
		}
		return
	}
}

func (a *nativeApp) recordClosedTab(path string) {
	if path == "" {
		return
	}
	out := make([]string, 0, len(a.closedTabs)+1)
	for _, item := range a.closedTabs {
		if item != path {
			out = append(out, item)
		}
	}
	out = append(out, path)
	if len(out) > 20 {
		out = out[len(out)-20:]
	}
	a.closedTabs = out
}

func (a *nativeApp) reopenClosedTab() {
	for len(a.closedTabs) > 0 {
		path := a.closedTabs[len(a.closedTabs)-1]
		a.closedTabs = a.closedTabs[:len(a.closedTabs)-1]
		alreadyOpen := false
		for _, tab := range a.tabs {
			if doc, ok := a.document(tab.id); ok && doc.Path == path {
				alreadyOpen = true
				break
			}
		}
		if alreadyOpen {
			continue
		}
		a.enqueueOpen([]string{path})
		return
	}
	a.notice = "没有可恢复的已关闭标签"
	a.notify()
}

func (a *nativeApp) moveTab(from, to int) bool {
	if from < 0 || from >= len(a.tabs) || to < 0 || to >= len(a.tabs) || from == to {
		return false
	}
	tab := a.tabs[from]
	if from < to {
		copy(a.tabs[from:to], a.tabs[from+1:to+1])
	} else {
		copy(a.tabs[to+1:from+1], a.tabs[to:from])
	}
	a.tabs[to] = tab
	switch {
	case a.current == from:
		a.current = to
	case from < a.current && a.current <= to:
		a.current--
	case to <= a.current && a.current < from:
		a.current++
	}
	a.notify()
	return true
}

func (a *nativeApp) selectTabShortcut(slot int) {
	if len(a.tabs) == 0 {
		return
	}
	if slot >= 8 {
		a.selectTab(len(a.tabs) - 1)
		return
	}
	if slot < len(a.tabs) {
		a.selectTab(slot)
	}
}

func (a *nativeApp) closeOtherTabs(keepID string) {
	var others []string
	for _, tab := range a.tabs {
		if tab.id != keepID {
			others = append(others, tab.id)
		}
	}
	for _, id := range others {
		for i, tab := range a.tabs {
			if tab.id == id {
				a.selectTab(i)
				a.command("close-tab")
				break
			}
		}
	}
	for i, tab := range a.tabs {
		if tab.id == keepID {
			a.selectTab(i)
			break
		}
	}
}

func (a *nativeApp) selectTab(index int) {
	if index < 0 || index >= len(a.tabs) || index == a.current {
		return
	}
	a.recordScrollPos(a.active())
	a.syncEditor(a.active())
	a.current = index
	if tab := a.active(); tab != nil {
		_, _ = a.files.store.Select(tab.id)
	}
	a.refreshTitle()
	a.persistSession()
	a.notify()
}

func isDroppableImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
		return true
	}
	return false
}

func (a *nativeApp) focusMainWindow() {
	if win := a.window(); win != nil && !win.IsDestroyed() {
		win.Show()
		win.Focus()
	}
	mygo.App.Focus()
}

// enqueueAction 排队执行由任务栏 JumpList 或外部启动传入的动作命令。
func (a *nativeApp) enqueueAction(cmd string) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return
	}
	a.pendingActionMu.Lock()
	a.pendingAction = cmd
	a.pendingActionMu.Unlock()
	if a.booted.Load() {
		a.update(func() {
			a.drainPendingAction()
		})
	}
}

func (a *nativeApp) drainPendingAction() {
	if !a.sessionReady {
		return
	}
	a.pendingActionMu.Lock()
	cmd := a.pendingAction
	a.pendingAction = ""
	a.pendingActionMu.Unlock()
	if cmd != "" {
		a.command(cmd)
	}
}

// enqueueOpenFolder 排队打开一个目录作为工作区；启动尚未完成时延后到 boot 结束后执行，避免与初始配置加载竞态。
func (a *nativeApp) enqueueOpenFolder(dir string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return
	}
	a.pendingFolderMu.Lock()
	a.pendingFolder = dir
	a.pendingFolderMu.Unlock()
	if a.booted.Load() {
		a.update(func() {
			a.drainPendingFolder()
		})
	}
}

func (a *nativeApp) drainPendingFolder() bool {
	if !a.sessionReady {
		return false
	}
	a.pendingFolderMu.Lock()
	dir := a.pendingFolder
	a.pendingFolder = ""
	a.pendingFolderMu.Unlock()
	if dir == "" {
		return false
	}
	a.openFolderPath(dir)
	return true
}

// openFolderPath 将指定目录切换为当前工作区，并展开侧栏“文档”视图。
func (a *nativeApp) openFolderPath(dir string) {
	if a.workspace == nil || strings.TrimSpace(dir) == "" {
		return
	}
	go func() {
		_, err := a.workspace.SwitchProject(dir)
		a.update(func() {
			if err != nil {
				a.notice = "无法打开文件夹：" + err.Error()
				return
			}
			a.openDirs = map[string]bool{}
			a.sidebarMode = "documents"
			if a.sidebar <= 0 {
				w := a.settings.SidebarWidth
				if w < sidebarMinWidth {
					w = sidebarDefaultWidth
				}
				a.sidebar = w
			}
			a.reloadNavigation()
		})
	}()
}

// handleFileDrop 区分拖入路径类型：目录切换为工作区，图片直接导入当前文档，其余按文档打开。
func (a *nativeApp) handleFileDrop(paths []string) {
	var docs, images []string
	var folder string
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			folder = p
			continue
		}
		if isDroppableImagePath(p) {
			images = append(images, p)
		} else {
			docs = append(docs, p)
		}
	}
	if folder != "" {
		a.openFolderPath(folder)
	}
	if len(docs) > 0 {
		a.enqueueOpen(docs)
	}
	if len(images) > 0 {
		a.importDroppedImages(images)
	}
}

func (a *nativeApp) importDroppedImages(paths []string) {
	a.update(func() {
		if a.reading {
			a.notice = "阅读模式下不能插入图片"
			a.notify()
			return
		}
		tab := a.active()
		if tab == nil || tab.editor == nil || a.assets == nil {
			return
		}
		id := tab.id
		store := a.assets
		usingS3 := a.settings.ImageHost.Enabled
		var done atomic.Bool
		if usingS3 {
			// 上传超过 600ms 才提示“正在上传”，避免快速上传时与完成提示叠成两条 Toast。
			time.AfterFunc(600*time.Millisecond, func() {
				if done.Load() {
					return
				}
				a.update(func() {
					if !done.Load() {
						a.notice = "正在上传图片…"
						a.notify()
					}
				})
			})
		}
		go func() {
			var inserted []string
			var lastErr error
			var lastWarn string
			for _, src := range paths {
				res, err := store.ImportImagePath(id, src)
				if err != nil {
					lastErr = err
					continue
				}
				if res == nil {
					continue
				}
				if res.Warning != "" {
					lastWarn = res.Warning
				}
				target := res.Path
				if target == "" {
					target = res.DataURI
				}
				if target != "" {
					inserted = append(inserted, target)
				}
			}
			done.Store(true)
			a.update(func() {
				if len(inserted) == 0 {
					if lastErr != nil {
						a.notice = lastErr.Error()
					} else if usingS3 {
						a.notice = ""
					}
					a.notify()
					return
				}
				cur := a.tabByID(id)
				if cur == nil || cur.editor == nil || a.reading {
					return
				}
				for _, target := range inserted {
					cur.editor.InsertImage("", target)
				}
				a.syncEditor(cur)
				if lastWarn != "" {
					a.notice = lastWarn
				} else if usingS3 {
					a.notice = "图片已上传并插入"
				}
				a.notify()
			})
		}()
	})
}

func (a *nativeApp) enqueueOpen(paths []string) {
	n := a.files.requestOpen(paths)
	if n == 0 {
		return
	}
	if a.booted.Load() {
		a.update(a.openQueued)
	}
}

func (a *nativeApp) openQueued() {
	a.syncEditor(a.active())
	path := a.files.takePending()
	if path == "" {
		a.refreshTitle()
		a.reloadNavigation()
		return
	}
	go func() {
		raw, err := os.ReadFile(path)
		a.update(func() {
			if err != nil {
				a.notice = err.Error()
			} else if doc, loadErr := a.files.store.LoadSnapshot(path, raw); loadErr != nil {
				a.notice = loadErr.Error()
			} else {
				if ws := a.files.workspace; ws != nil && doc.Path != "" {
					docPath := doc.Path
					// 近期文件落盘涉及 fsync，移入后台协程避免阻塞主线程。
					a.writes.Go(func() {
						if rememberErr := ws.rememberAuthorized(docPath); rememberErr != nil {
							log.Printf("记录近期文件失败：%v", rememberErr)
						}
					})
				}
				a.adopt(doc, doc.Content)
			}
			a.openQueued()
		})
	}()
}

func (a *nativeApp) reloadNavigation() {
	gen := a.treeGen.Add(1)
	go func() {
		var nodes []workspace.Node
		var projects []workspace.Folder
		folder := ""
		folderPath := ""
		if a.workspace != nil {
			if state, err := a.workspace.Current(); err == nil {
				projects = state.Projects
				if state.Workspace != nil {
					folder = state.Workspace.Name
					folderPath = state.Workspace.Path
				}
			}
			if tree, err := a.workspace.Tree(); err == nil {
				nodes = tree
			}
		}
		a.update(func() {
			if gen != a.treeGen.Load() {
				return
			}
			a.tree = nodes
			a.folderName = folder
			a.folderPath = folderPath
			a.projects = projects
		})
	}()
}

func (a *nativeApp) switchProject(path string) {
	if a.workspace == nil || strings.TrimSpace(path) == "" {
		return
	}
	go func() {
		_, err := a.workspace.SwitchProject(path)
		a.update(func() {
			if err != nil {
				a.notice = "无法切换项目：" + err.Error()
				return
			}
			a.openDirs = map[string]bool{}
			a.reloadNavigation()
		})
	}()
}

func (a *nativeApp) removeProject(path string) {
	if a.workspace == nil || strings.TrimSpace(path) == "" {
		return
	}
	go func() {
		err := a.workspace.RemoveProject(path)
		a.update(func() {
			if err != nil {
				a.notice = err.Error()
				return
			}
			a.reloadNavigation()
		})
	}()
}

// command 只在主线程执行界面动作。
func (a *nativeApp) command(name string) {
	// 阅读模式仍允许保存和导航，所有内容修改入口统一拦截。
	if a.reading && editingCommand(name) {
		a.notice = "阅读模式下不能修改内容"
		a.notify()
		return
	}
	switch name {
	case "new":
		a.adopt(a.files.New(), "")
	case "open":
		a.openDialog()
	case "save":
		a.saveActive(false)
	case "save-as":
		a.saveActive(true)
	case "close-tab":
		a.closeActive()
	case "find":
		a.findOn = !a.findOn
		a.findFocusReplace = false
	case "find-replace":
		a.findOn = true
		a.findFocusReplace = true
	case "focus-mode":
		a.changeSettings(func(s *nativeSettings) { s.FocusMode = !s.FocusMode })
	case "font-inc":
		a.setFont(a.settings.FontSize + 1)
	case "font-dec":
		a.setFont(a.settings.FontSize - 1)
	case "font-reset":
		a.setFont(uiBaseFontSize)
	case "settings":
		a.settingsOn = !a.settingsOn
		if a.settingsOn {
			a.shortcutHelpOpen = false
			a.paletteOpen = false
		}
	case "command-palette":
		a.paletteOpen = !a.paletteOpen
		if a.paletteOpen {
			a.paletteQuery, a.paletteIndex = "", 0
			a.shortcutHelpOpen = false
			a.quickOpen = false
		}
	case "quick-open":
		a.toggleQuickOpen()
		return
	case "workspace-search":
		a.toggleWorkspaceSearch()
	case "ai-assistant":
		if !a.settings.AI.Enabled {
			a.notice = "请先在设置 → 集成 → AI 助手中启用"
			a.notify()
			return
		}
		if tab := a.active(); tab != nil && tab.editor != nil {
			a.openAIRewrite(tab.editor)
		}
	case "ai-summary":
		if !a.settings.AI.Enabled {
			a.notice = "请先在设置 → 集成 → AI 助手中启用"
			a.notify()
			return
		}
		a.openAIDocAction("summary")
	case "ai-titles":
		if !a.settings.AI.Enabled {
			a.notice = "请先在设置 → 集成 → AI 助手中启用"
			a.notify()
			return
		}
		a.openAIDocAction("titles")
		return
	case "reopen-tab":
		a.reopenClosedTab()
		return
	case "shortcut-help":
		a.shortcutHelpOpen = !a.shortcutHelpOpen
		if a.shortcutHelpOpen {
			a.shortcutHelpQuery = ""
			a.paletteOpen = false
		}
	case "sidebar":
		if a.sidebar < 80 {
			a.sidebar = 248
		} else {
			a.sidebar = 0
		}
	case "undo":
		if tab := a.active(); tab != nil && tab.editor != nil {
			tab.editor.Undo()
		}
	case "redo":
		if tab := a.active(); tab != nil && tab.editor != nil {
			tab.editor.Redo()
		}
	case "bold", "italic", "strike", "code", "heading", "heading1", "heading2", "heading3", "paragraph", "quote", "list", "bullet", "ordered", "task", "table", "codeblock", "hr":
		if tab := a.active(); tab != nil && tab.editor != nil {
			if _, source := tab.editor.(*sourceEditor); source {
				a.notice = "源码模式下请直接输入 Markdown"
			} else {
				tab.editor.Format(name)
			}
		}
	case "reading":
		a.reading = !a.reading
		a.applySettings()
	case "source":
		a.toggleSource()
	case "copy-rich-html":
		a.copyRichHTML()
	case "doc-check":
		a.openDocCheck()
	case "export-html":
		a.exportHTML()
	case "export-markdown":
		a.exportMarkdown()
	case "export-pdf":
		a.exportPDF()
	case "new-file":
		a.askWorkspacePath("file", "")
	case "new-folder":
		a.askWorkspacePath("folder", "")
	case "link":
		a.askLink()
	case "image":
		a.insertImage()
	case "folder":
		a.chooseFolder()
	case "reload":
		a.reloadActive(false)
	}
	a.syncEditor(a.active())
	a.refreshTitle()
	a.notify()
}

func (a *nativeApp) openDialog() {
	win := a.window()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win, Title: "打开 Markdown 文档",
			Filters: []mygo.FileFilter{{Name: "Markdown 文档", Extensions: []string{"md", "markdown"}}},
		})
		if err != nil || len(paths) == 0 {
			if err != nil {
				a.update(func() { a.notice = err.Error() })
			}
			return
		}
		a.enqueueOpen(paths)
	}()
}

func (a *nativeApp) chooseFolder() {
	win := a.window()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win, Title: "选择工作区文件夹", Directory: true, CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		backend, err := a.workspace.backend()
		if err != nil {
			a.update(func() { a.notice = err.Error() })
			return
		}
		if _, err := backend.SelectFolder(paths[0]); err != nil {
			a.update(func() { a.notice = err.Error() })
			return
		}
		a.update(a.reloadNavigation)
	}()
}

func (a *nativeApp) openWorkspace(relative string) {
	a.syncEditor(a.active())
	go func() {
		doc, err := a.workspace.OpenDocument(relative)
		a.update(func() {
			if err != nil {
				a.notice = err.Error()
				return
			}
			loaded, loadErr := a.files.store.LoadSnapshot(doc.Path, doc.Raw)
			if loadErr != nil {
				a.notice = loadErr.Error()
				return
			}
			a.adopt(loaded, loaded.Content)
		})
	}()
}

func (a *nativeApp) askLink() {
	if a.reading {
		return
	}
	tab := a.active()
	if tab == nil || tab.editor == nil {
		return
	}
	a.promptKind, a.promptTitle, a.promptHint = "link", "", ""
	a.promptText = ""
	a.promptOpen = true
	editor := tab.editor
	a.promptOK = func(raw string) {
		if a.reading {
			return
		}
		label, url, ok := splitLink(raw)
		if !ok {
			a.notice = "请输入链接文字和地址，用空格分开"
			return
		}
		editor.InsertLink(label, url)
		a.notify()
	}
	a.notify()
}

func splitLink(raw string) (label, url string, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", false
	}
	parts := strings.SplitN(raw, " ", 2)
	if len(parts) == 1 {
		return parts[0], parts[0], true
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), parts[1] != ""
}

func (a *nativeApp) insertImage() {
	if a.reading {
		return
	}
	tab := a.active()
	if tab == nil || tab.editor == nil || a.assets == nil {
		return
	}
	doc, ok := a.document(tab.id)
	if !ok {
		return
	}
	id := doc.ID
	editor := tab.editor
	win := a.window()
	go func() {
		imported, err := a.assets.ImportImageIn(win, id)
		a.update(func() {
			if err != nil || imported == nil {
				if err != nil {
					a.notice = err.Error()
				}
				return
			}
			// 对话框返回时模式可能已经改变，不能把图片插进只读正文。
			if a.reading {
				return
			}
			target := imported.Path
			if target == "" {
				target = imported.DataURI
			}
			if target == "" {
				return
			}
			alt := strings.TrimSuffix(filepath.Base(target), filepath.Ext(target))
			if alt == "" || strings.HasPrefix(target, "data:") {
				alt = "图片"
			}
			editor.InsertImage(alt, target)
			if imported.Warning != "" {
				a.notice = imported.Warning
			}
		})
	}()
}

func findMatchRanges(text, query string, caseSensitive bool) [][2]int {
	if query == "" {
		return nil
	}
	hay, needle := text, query
	if !caseSensitive {
		hay, needle = strings.ToLower(text), strings.ToLower(query)
	}
	qRunes := utf8.RuneCountInString(needle)
	if qRunes == 0 {
		return nil
	}
	var out [][2]int
	offsetBytes := 0
	offsetRunes := 0
	for offsetBytes < len(hay) {
		i := strings.Index(hay[offsetBytes:], needle)
		if i < 0 {
			break
		}
		startRune := offsetRunes + utf8.RuneCountInString(hay[offsetBytes:offsetBytes+i])
		out = append(out, [2]int{startRune, startRune + qRunes})
		advance := i + len(needle)
		offsetRunes = startRune + qRunes
		offsetBytes += advance
	}
	return out
}

func (a *nativeApp) runFind() {
	a.runFindDir(1)
}

func (a *nativeApp) runFindDir(dir int) {
	tab := a.active()
	if tab == nil || tab.editor == nil {
		return
	}
	if strings.TrimSpace(a.findQuery) == "" {
		a.findNote = ""
		a.notify()
		return
	}
	matches := findMatchRanges(tab.editor.Text(), a.findQuery, a.findCase)
	if dir >= 0 && !a.findCase {
		if !tab.editor.Find(a.findQuery) {
			a.findNote = "未找到"
			a.notify()
			return
		}
		if len(matches) == 0 {
			a.findNote = "已定位"
			a.notify()
			return
		}
		selStart, _ := tab.editor.Selection()
		idx := 0
		for i, m := range matches {
			if m[0] == selStart {
				idx = i
				break
			}
		}
		a.findNote = fmt.Sprintf("%d / %d", idx+1, len(matches))
		a.notify()
		return
	}
	if len(matches) == 0 {
		a.findNote = "未找到"
		a.notify()
		return
	}
	selStart, selEnd := tab.editor.Selection()
	chosen := 0
	if dir < 0 {
		chosen = len(matches) - 1
		for i := len(matches) - 1; i >= 0; i-- {
			if matches[i][0] < selStart {
				chosen = i
				break
			}
		}
	} else {
		for i, m := range matches {
			if m[0] >= selEnd {
				chosen = i
				break
			}
		}
	}
	tab.editor.SetSelection(matches[chosen][0], matches[chosen][1])
	a.findNote = fmt.Sprintf("%d / %d", chosen+1, len(matches))
	a.notify()
}

func (a *nativeApp) setTheme(theme string) {
	a.changeSettings(func(s *nativeSettings) { s.Theme = theme })
}

func (a *nativeApp) setFont(size float32) {
	a.changeSettings(func(s *nativeSettings) { s.FontSize = max(12, min(28, size)) })
}

// imageReader 把 Markdown 图片路径限制在当前文档已授权的资源内。
// 本地相对路径经 Assets.ReadImageRaw 直接读取原始字节并解码，免去 Base64 往返；
// 已经是 data URI 的只解码，不读磁盘。
func imageReader(store *Assets, id string) func(string) *nativeeditor.Picture {
	return func(markdownPath string) *nativeeditor.Picture {
		if store == nil || markdownPath == "" {
			return nil
		}
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(markdownPath)), "data:") {
			return decodeImageData(markdownPath)
		}
		raw, format, err := store.ReadImageRaw(id, markdownPath)
		if err != nil || len(raw) == 0 {
			return nil
		}
		return decodeImageRaw(raw, format == "svg")
	}
}

func decodeImageData(dataURI string) *nativeeditor.Picture {
	const marker = "base64,"
	i := strings.Index(strings.ToLower(dataURI), marker)
	if i < 0 {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(dataURI[i+len(marker):]))
	if err != nil {
		return nil
	}
	return decodeImageRaw(raw, strings.HasPrefix(strings.ToLower(strings.TrimSpace(dataURI)), "data:image/svg+xml"))
}

func decodeImageRaw(raw []byte, svg bool) *nativeeditor.Picture {
	if len(raw) == 0 || len(raw) > 8<<20 {
		return nil
	}
	if svg {
		return nativeeditor.DecodeSVG(raw)
	}
	bm, err := ui.DecodeBitmap(raw)
	if err != nil {
		return nil
	}
	return nativeeditor.BitmapPicture(bm)
}
