package nativeeditor

import (
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/richtext"
)

// ReadImage 通过桌面的授权服务读取 Markdown 图片路径。控件不读取任意本地文件。
// 返回 nil 表示无法显示，图片块仍保留替代文字。
type ReadImage = func(markdownPath string) *ui.Bitmap

// ReadPicture 与 ReadImage 相同，但也能返回矢量图。
type ReadPicture = func(markdownPath string) *Picture

// Editor 是所见即所得编辑控件。画面只显示排版结果，不显示 Markdown 标记。
type Editor struct {
	doc            *richtext.Document
	anchor         int
	focus          int
	fontSize       float32
	read           ReadPicture
	pending        richtext.Mark // 折叠光标上待输入的格式
	compose        string
	comCaret       int
	dragging       bool
	scroll         *ui.ScrollState
	scrollX        float32 // 供 Draw 无追踪读取的最近滚动偏移
	scrollY        float32
	rev            *ui.Signal[uint64]
	cursor         *ui.Signal[style.CursorShape]
	scrollBox      ui.Element
	canvasBox      ui.Element
	ctx            *ui.Context
	lastTheme      *ui.Theme
	reveal         bool
	cache          *shapeCache
	images         map[string]*Picture
	fetched        map[string]struct{}
	remoteBytes    map[string]int       // 每张已缓存远程图占用的字节数，淘汰时精确扣减
	failedAt       map[string]time.Time // 远程拉取或解码失败的退避时刻
	imageRev       uint64               // 图片缓存变化版本号，供排版缓存失效
	imagesDocRev   uint64               // 上次扫描文档图片时的文档版本号
	imagesRetryAt  time.Time            // 最早需要检查失败重试的时刻
	remoteN        int
	remoteB        int
	imgCh          chan imageResult
	client         *http.Client
	lay            layout
	width          float32
	viewH          float32
	wakeMu         sync.RWMutex
	wake           func()
	composeGlyphs  []ui.Glyph
	composeMetrics ui.FontMetrics
	composeAdvance float32
	composeAscent  float32
	goalX          float32 // 连续上下移动时记住的屏幕内容横坐标
	hasGoalX       bool
	dirty          bool // Changed 尚未被读取
	wordMod        ui.Modifiers
	wantFocus      bool // 下一帧把键盘焦点交还给正文
	focusMode      bool // 淡化光标所在块之外的内容
	editRaw        func(index int, source string)
	typewriter     bool    // 光标所在行保持在视口中部
	revealed       bool    // 滚动位置来自上一次光标定位
	revealY        float32 // 上一次定位得到的纵向滚动
	readOnly       bool    // 阅读模式：只能选择、复制、查找和点击链接
	openLink       func(url string)
	openDoc        func(relPath string)
	openImage      func(pic *Picture, alt string)
	hand           bool // 指针下是可点击内容，显示小手
	pressHot       hot  // 按下时指针下的可点击内容，松开时仍在其上且没有拖选才触发
	// 指针最近一次在视口内的位置与修饰键：滚动、重排或切换模式后内容在指针下变了，按它重算指针形状。
	hoverX, hoverY float32
	hoverMods      ui.Modifiers
	hovered        bool
	sourceMode     bool // 整篇是一块等宽纯文本，Markdown 原样返回
	sourceSyntax   func(string) []SourceSpan
	sourcePalette  [6]style.Color
	sourceKey      sourceLayoutKey // 上一次源码排版的输入，未变时复用 sourceLay
	sourceLay      layout
	sourceLaid     bool
	wysiwygKey     wysiwygLayoutKey // 上一次原位排版的输入，未变时复用 wysiwygLay
	wysiwygLay     layout
	wysiwygLaid    bool
	flowCount      int          // 实际调用 flow 的次数，供测试核对排版缓存命中
	bounds         ui.Rect      // 最近一帧 Scroll 元素在父容器中的矩形
	collapsed      map[int]bool // details 容器的视图折叠，不写入文档
	collapseRev    uint64       // 折叠状态版本号，供排版缓存失效
	hoverCodeIdx     int          // 当前指针悬停的代码块文档块下标，-1 表示无
	pendingScrollY   float32      // 首帧排版完成后待恢复的纵向滚动偏移
	hasPendingScroll bool
	pasteImage       func([]byte) (string, bool)
}

// New 用 Markdown 创建一个编辑器。
func New(markdown string) *Editor {
	return &Editor{
		doc:          richtext.Parse(markdown),
		collapsed:    map[int]bool{},
		hoverCodeIdx: -1,
		fontSize:     15,
		scroll:      ui.NewScrollState(),
		rev:         ui.NewSignal[uint64](0),
		cursor:      ui.NewSignal(style.CursorText),
		cache:       newShapeCache(),
		images:      map[string]*Picture{},
		fetched:     map[string]struct{}{},
		remoteBytes: map[string]int{},
		failedAt:    map[string]time.Time{},
		imgCh:       make(chan imageResult, 8),
		client:      &http.Client{Timeout: 8 * time.Second},
		wordMod:     wordModifier(),
	}
}

func (e *Editor) touch() {
	if e.rev != nil {
		e.rev.Set(e.rev.Peek() + 1)
	}
}

// Revision 返回编辑器的响应式版本号，供外层状态栏、大纲与浮动格式栏追踪内容和选区变化。
func (e *Editor) Revision() uint64 {
	if e.rev == nil {
		return 0
	}
	return e.rev.Get()
}

func (e *Editor) syncCursor() {
	if e.cursor == nil {
		return
	}
	want := style.CursorText
	if e.hand {
		want = style.CursorPointer
	}
	if e.cursor.Peek() != want {
		e.cursor.Set(want)
	}
}

func (e *Editor) scrollPos() (float32, float32) {
	if e.scroll == nil {
		return 0, 0
	}
	return e.scroll.X(), e.scroll.Y()
}

// SetReadImage 设置 Markdown 图片路径的授权读取回调。
func (e *Editor) SetReadImage(fn func(string) *ui.Bitmap) {
	if fn == nil {
		e.SetReadPicture(nil)
		return
	}
	e.SetReadPicture(func(path string) *Picture { return BitmapPicture(fn(path)) })
}

// ImageReady 报告某个图片地址是否已经取得可绘制的图片。
func (e *Editor) ImageReady(url string) bool { return e.images[url] != nil }

// SetPasteImage 设置剪贴板粘贴图片时的处理回调，返回要插入的 Markdown 图片语法。
func (e *Editor) SetPasteImage(fn func([]byte) (string, bool)) {
	e.pasteImage = fn
}

// SetReadPicture 设置能返回矢量图的授权读取回调，与 SetReadImage 二选一。
func (e *Editor) SetReadPicture(fn func(string) *Picture) {
	e.read = fn
	e.imagesDocRev = 0
	for url := range e.fetched {
		if !safeURL(url, true) && e.images[url] == nil {
			delete(e.fetched, url)
		}
	}
	e.touch()
}

// SetInvalidate 设置后台图片完成时的线程安全窗口刷新回调。
func (e *Editor) SetInvalidate(fn func()) {
	e.wakeMu.Lock()
	e.wake = fn
	e.wakeMu.Unlock()
}

// Markdown 返回当前文档的 Markdown。源码模式就是纯文本，含标记和末尾换行。
func (e *Editor) Markdown() string {
	if e.sourceMode {
		return e.doc.Text()
	}
	return e.doc.Markdown()
}

// Changed 报告自上次调用后是否有编辑，并清掉标记。
func (e *Editor) Changed() bool {
	d := e.dirty
	e.dirty = false
	return d
}

// FontSize 设置正文字号（DIP）。
func (e *Editor) FontSize(size float32) {
	if size < 8 {
		size = 8
	}
	if size > 96 {
		size = 96
	}
	if size == e.fontSize {
		return
	}
	e.fontSize = size
	e.cache.reset()
	clear(e.cache.faces)
	e.touch()
}

// SetFontFamily 设置正文的系统字体回退列表，塑形、命中与组合输入共享此字体。
func (e *Editor) SetFontFamily(family string) {
	if strings.TrimSpace(family) == "" {
		family = defaultFontFamily
	}
	if e.cache.family == family {
		return
	}
	e.cache.family = family
	clear(e.cache.faces)
	e.cache.reset()
	e.touch()
}

// SetLineHeight 设置正文行高倍率。
func (e *Editor) SetLineHeight(ratio float32) {
	if ratio >= 1 && ratio <= 3 && e.cache.lineHeight != ratio {
		e.cache.lineHeight = ratio
		e.touch()
	}
}

// SetReadingWidth 设置正文栏的最大宽度。
func (e *Editor) SetReadingWidth(width float32) {
	if width >= 320 && width <= 2000 && e.cache.readingWidth != width {
		e.cache.readingWidth = width
		e.touch()
	}
}

// SetFocusMode 开关专注模式：光标所在块之外的内容淡化显示。
func (e *Editor) SetFocusMode(on bool) {
	if e.focusMode != on {
		e.focusMode = on
		e.touch()
	}
}

// SetTypewriter 开关打字机模式：移动光标或输入时，所在行保持在视口中部。
func (e *Editor) SetTypewriter(on bool) {
	if e.typewriter != on {
		e.typewriter, e.reveal = on, on
		e.touch()
	}
}

// Undo 撤销。
func (e *Editor) Undo() {
	if e.readOnly {
		return
	}
	if sel, ok := e.doc.Undo(); ok {
		e.anchor, e.focus = sel.Start, sel.End
		e.pending = 0
		e.hasGoalX = false
		e.dirty = true
		e.reveal = true
		e.touch()
	}
}

// Redo 重做。
func (e *Editor) Redo() {
	if e.readOnly {
		return
	}
	if sel, ok := e.doc.Redo(); ok {
		e.anchor, e.focus = sel.Start, sel.End
		e.pending = 0
		e.hasGoalX = false
		e.dirty = true
		e.reveal = true
		e.touch()
	}
}

// Format 切换行内样式或块类型。
// 行内：bold、italic、code、strike。
// 块级：paragraph、heading（1–6 用 heading1…heading6）、quote、bullet、ordered、task。
func (e *Editor) Format(name string) {
	if e.readOnly {
		return
	}
	rev := e.doc.Revision()
	if mark, ok := markByName(name); ok {
		e.doc.ToggleMark(e.selection(), mark)
		if e.doc.Revision() != rev {
			e.dirty = true
		}
		if e.anchor == e.focus {
			e.pending = e.doc.MarksAt(e.focus)
		}
		e.touch()
		return
	}
	if !e.insertBlock(name) && !e.formatBlock(name) {
		return
	}
	if e.doc.Revision() != rev {
		e.dirty = true
	}
	e.hasGoalX = false
	e.reveal = true
	e.touch()
}

func (e *Editor) formatBlock(name string) bool {
	blocks := e.doc.Blocks()
	bi := e.doc.BlockIndexAt(e.selection().Start)
	if bi < 0 || bi >= len(blocks) {
		return false
	}
	if blocks[bi].Kind != richtext.Paragraph && blocks[bi].Kind != richtext.Heading && blocks[bi].Kind != richtext.Quote && blocks[bi].Kind != richtext.List && blocks[bi].Kind != richtext.Task {
		return false
	}
	switch name {
	case "paragraph", "heading", "heading1", "heading2", "heading3", "heading4", "heading5", "heading6", "quote", "bullet", "list", "ordered", "task":
	default:
		return false
	}
	kind, level := richtext.Paragraph, 0
	switch name {
	case "heading", "heading1":
		kind, level = richtext.Heading, 1
	case "heading2":
		kind, level = richtext.Heading, 2
	case "heading3":
		kind, level = richtext.Heading, 3
	case "heading4":
		kind, level = richtext.Heading, 4
	case "heading5":
		kind, level = richtext.Heading, 5
	case "heading6":
		kind, level = richtext.Heading, 6
	case "quote":
		kind, level = richtext.Quote, 1
	case "bullet", "list":
		kind, level = richtext.List, 1
	case "ordered":
		kind, level = richtext.List, 1
	case "task":
		kind, level = richtext.Task, 1
	}
	// 再点一次同样的块类型，回到正文段落。
	cur := blocks[bi]
	if cur.Kind == kind && (kind != richtext.Heading || cur.Level == level) && (kind != richtext.List || cur.Ordered == (name == "ordered")) && name != "paragraph" {
		e.doc.SetBlock(e.selection(), richtext.Paragraph, 0)
		return true
	}
	if kind == richtext.List || kind == richtext.Task || kind == richtext.Quote {
		// 已在列表里时保留原有层级，只换类型。
		if isListItem(cur) && kind != richtext.Quote {
			level = max(1, cur.Level)
		}
	}
	e.doc.SetBlock(e.selection(), kind, level)
	if kind == richtext.List {
		e.doc.SetOrdered(bi, name == "ordered")
	}
	return true
}

// InsertLink 插入链接。地址不安全时只插入文字。
func (e *Editor) InsertLink(label, url string) {
	if e.readOnly {
		return
	}
	if !safeURL(url, false) {
		e.replaceSelection(label)
		return
	}
	sel := e.doc.InsertLinkSelection(e.selection(), label, url)
	e.anchor, e.focus = sel.Start, sel.End
	e.hasGoalX = false
	e.dirty = true
	e.reveal = true
	e.touch()
}

// InsertImage 在光标处插入独立图片块。
func (e *Editor) InsertImage(alt, path string) {
	if e.readOnly {
		return
	}
	sel := e.doc.InsertImage(e.focus, alt, path)
	e.anchor, e.focus = sel.Start, sel.End
	e.hasGoalX = false
	e.dirty = true
	e.reveal = true
	e.wantImage(path)
	e.touch()
}

// Find 选中下一处 query，找到返回 true。公式、脚注和原文占位里的匹配会被跳过。
func (e *Editor) Find(query string) bool {
	if query == "" {
		return false
	}
	at := e.nextEditable(query, e.focus, e.anchor != e.focus)
	if at < 0 {
		return false
	}
	e.anchor, e.focus = at, at+len([]rune(query))
	e.hasGoalX = false
	e.reveal = true
	e.touch()
	return true
}

func indexFrom(text, q []rune, from int) int {
	if from < 0 {
		from = 0
	}
	if len(q) == 0 || from > len(text) {
		return -1
	}
	for i := from; i+len(q) <= len(text); i++ {
		match := true
		for j := range q {
			if text[i+j] != q[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// Selection 返回当前选区（rune，半开区间）。
func (e *Editor) Selection() (start, end int) {
	s := e.selection()
	return s.Start, s.End
}

// SetSelection 设置选区，供验收定位光标。
func (e *Editor) SetSelection(start, end int) {
	n := e.doc.Len()
	if start < 0 {
		start = 0
	}
	if end < 0 {
		end = 0
	}
	if start > n {
		start = n
	}
	if end > n {
		end = n
	}
	e.anchor, e.focus = start, end
	e.hasGoalX = false
	e.reveal = true
	e.touch()
}

func (e *Editor) selection() richtext.Selection {
	if e.anchor <= e.focus {
		return richtext.Selection{Start: e.anchor, End: e.focus}
	}
	return richtext.Selection{Start: e.focus, End: e.anchor}
}

// View 挂载编辑器保留模式子树。编辑器占满父容器并可滚动。
func (e *Editor) View() {
	// 不铺底色：纸面由窗口提供，侧栏投影才能落到正文区。
	c := ui.Current()
	e.wakeMu.Lock()
	e.ctx = c
	e.wakeMu.Unlock()
	ui.OnCleanup(func() {
		e.wakeMu.Lock()
		if e.ctx == c {
			e.ctx = nil
		}
		e.wakeMu.Unlock()
		e.scrollBox = ui.Element{}
		e.canvasBox = ui.Element{}
	})

	var scrollBox, canvasBox ui.Element
	scrollBox = ui.ScrollView().
		Style(
			style.Overflow(style.ScrollBoth),
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.MinHeight(0),
			style.Cursor(e.cursor),
		).
		Focusable().
		TrackScroll(e.scroll).
		TextClient(&editorTextClient{e: e, c: c}).
		OnPointer(func(ev ui.PointerEvent) { e.onPointer(c, ev) }).
		OnPointerMove(func(x, y float32) { e.onPointerMove(c, x, y) }).
		OnKey(func(ev ui.KeyEvent) bool { return e.onKeyEvent(c, ev) }).
		OnKeyUp(func(ev ui.KeyEvent) bool { return e.onKeyUpEvent(c, ev) }).
		OnScroll(func(ev ui.ScrollEvent) bool { return e.onScrollEvent(c, ev) }).
		ContextMenu(func(m *ui.Menu) { e.contextMenu(c, m) }).
		Ref(&scrollBox)
	if e.wantFocus {
		scrollBox.AutoFocus()
		e.wantFocus = false
	}
	e.scrollBox = scrollBox

	boxSize := scrollBox.Size()
	winSize := c.Size()
	layDim := ui.NewMemo(func() ui.Size {
		_ = e.rev.Get()
		t := c.Theme()
		sz := boxSize.Get()
		if sz.Width <= 0 || sz.Height <= 0 {
			sz = winSize.Get()
		}
		e.syncLayout(c, t, sz.Width, sz.Height)
		return ui.Size{Width: max(e.width, e.lay.width), Height: e.lay.height}
	})

	scrollBox.Children(func() {
		canvasBox = ui.Box().
			Style(
				style.Width(func() style.Length { return style.Px(layDim.Get().Width) }),
				style.Height(func() style.Length { return style.Px(layDim.Get().Height) }),
				style.MinHeight(func() style.Length { return style.Px(layDim.Get().Height) }),
			).
			Draw(func(p *ui.Painter, r ui.Rect) {
				theme := e.lastTheme
				if theme == nil {
					theme = ui.LightTheme()
				}
				e.paint(p, r, theme, p.Now())
			}).
			Ref(&canvasBox)
		e.canvasBox = canvasBox
	})

	type layoutTick struct {
		rev         uint64
		w, h        float32
		layW, layH  float32
		dark        bool
		bg, text    style.Color
		accent      style.Color
	}
	ui.Watch(func() layoutTick {
		t := c.Theme()
		sz := boxSize.Get()
		if sz.Width <= 0 || sz.Height <= 0 {
			sz = winSize.Get()
		}
		dim := layDim.Get()
		return layoutTick{
			rev:    e.rev.Get(),
			w:      sz.Width,
			h:      sz.Height,
			layW:   dim.Width,
			layH:   dim.Height,
			dark:   t.Dark,
			bg:     t.Background,
			text:   t.Text,
			accent: t.Accent,
		}
	}, func(v, prev layoutTick) {
		e.bounds = scrollBox.Bounds()
		if e.wantFocus && scrollBox.Valid() {
			scrollBox.Focus()
			e.wantFocus = false
		}
		resized := prev.w > 0 && (abs32(v.w-prev.w) > .5 || abs32(v.h-prev.h) > .5)
		e.applyPostLayout(resized)
		if e.hovered {
			sx, sy := e.scrollPos()
			e.updatePointer(e.hoverX+sx, e.hoverY+sy, e.hoverMods)
			e.syncCursor()
		}
		if canvasBox.Valid() {
			canvasBox.Repaint()
		}
	})

	ui.Effect(func() {
		e.scrollX = e.scroll.X()
		e.scrollY = e.scroll.Y()
		if canvasBox.Valid() {
			canvasBox.Repaint()
		}
	})
}

func (e *Editor) syncLayout(c *ui.Context, theme *ui.Theme, width, height float32) {
	e.width, e.viewH = width, height
	e.lastTheme = theme
	now := c.Now()
	e.drainImages(now)
	e.ensureImages(now)
	e.cache.caret = -1
	if e.anchor == e.focus && e.compose == "" && !e.readOnly {
		e.cache.caret = e.focus
	}
	e.cache.source = e.sourceMode
	e.cache.collapsed = e.collapsed
	e.cache.diagramStyle = DiagramStyle(theme)
	e.lay = e.reflow(width)
	if e.reveal && e.expandToCaret() {
		e.lay = e.reflow(width)
	}
	if e.typewriter {
		// 文末留出余量，最后几行也能停在视口中部。
		e.lay.height += height * .45
	}
	// 组合输入只预排字形，Draw 不写排版缓存或文档；未处于组合输入时跳过空串塑形与测量。
	if e.compose != "" {
		size, code := e.fontSize, e.sourceMode
		family, weight := "", 0
		var lineAscent float32
		if li := e.lay.lineAt(e.focus); li >= 0 {
			ln := e.lay.lines[li]
			if ln.fontSize > 0 {
				size = ln.fontSize
			}
			code = ln.fontCode
			family = ln.fontFamily
			weight = ln.fontWeight
			lineAscent = ln.ascent
		}
		oldFamily, oldWeight := e.cache.family, e.cache.weight
		if family != "" {
			e.cache.family = family
		}
		if weight != 0 {
			e.cache.weight = weight
		}
		e.composeGlyphs = e.cache.shape(e.compose, size, false, false, code)
		e.composeMetrics = e.cache.metrics(size, false, code)
		caret := min(max(e.comCaret, 0), len([]rune(e.compose)))
		e.composeAdvance = measure(e.cache, string([]rune(e.compose)[:caret]), size, false, false, code)
		if lineAscent > 0 {
			e.composeAscent = lineAscent
		} else {
			e.composeAscent = e.composeMetrics.Ascent
		}
		e.cache.family, e.cache.weight = oldFamily, oldWeight
	} else {
		e.composeGlyphs = nil
		e.composeAdvance = 0
		e.composeAscent = 0
	}
}

// ScrollY 返回当前编辑器的纵向滚动位置。
func (e *Editor) ScrollY() float32 {
	if e.hasPendingScroll {
		return e.pendingScrollY
	}
	if e.scroll == nil {
		return 0
	}
	return e.scroll.Y()
}

// SetScrollY 恢复纵向滚动位置；首帧尚未完成排版时记为待恢复，排版后自动定位。
func (e *Editor) SetScrollY(y float32) {
	if y < 0 {
		y = 0
	}
	if e.lay.height > 0 && e.viewH > 0 && e.scroll != nil {
		target := min(y, max(0, e.lay.height-e.viewH))
		e.scroll.ScrollTo(e.scroll.X(), target)
		e.scrollY = target
		e.hasPendingScroll = false
		e.reveal = false
		e.touch()
		return
	}
	if y > 0 {
		e.pendingScrollY = y
		e.hasPendingScroll = true
	} else {
		e.pendingScrollY = 0
		e.hasPendingScroll = false
	}
}

func (e *Editor) applyPostLayout(resized bool) {
	if e.hasPendingScroll && e.lay.height > 0 && e.viewH > 0 && e.scroll != nil {
		target := min(e.pendingScrollY, max(0, e.lay.height-e.viewH))
		e.scroll.ScrollTo(e.scroll.X(), target)
		e.scrollY = target
		e.hasPendingScroll = false
		e.reveal = false
		return
	}
	if e.reveal {
		_, ny := e.keepCaretVisible()
		e.reveal = false
		e.revealed, e.revealY = true, ny
	} else if resized && e.revealed && abs32(e.scrollY-e.revealY) <= 1 {
		// 上次定位用的是旧视口尺寸（新建编辑器的首帧还没有真实边界）。
		// 用户没有自己滚动过时按新尺寸重算，不展开折叠块，也不打断手动滚动。
		_, ny := e.keepCaretVisible()
		e.revealY = ny
	}
}

// sourceLayoutKey 是源码排版的全部输入。源码整篇是一块等宽纯文本，
// 版面只取决于文档版本与这些版面参数，不受光标、主题和图片影响。
type sourceLayoutKey struct {
	docRev                                  uint64
	width, fontSize, lineHeight, readingCol float32
	family                                  string
	weight                                  int
	syntax                                  bool
}

// wysiwygLayoutKey 是原位排版的全部输入。文档、版面参数、图片、折叠状态、图表配色，
// 以及光标是否落在行内公式内部均未变化时，直接复用上一次排版结果。
type wysiwygLayoutKey struct {
	docRev                                  uint64
	width, fontSize, lineHeight, readingCol float32
	family                                  string
	weight                                  int
	diagramText, diagramFill, diagramLine   style.Color
	imageRev                                uint64
	collapseRev                             uint64
	mathCaret                               int
}

// reflow 按当前宽度排版。输入未变化时复用上一次排版结果，
// 滚动、悬停和光标闪烁的帧不必重排整篇文档。返回的排版与缓存共用切片，调用方只读。
func (e *Editor) reflow(width float32) layout {
	if !e.sourceMode {
		e.cache.sourceSpans, e.cache.sourceKinds = nil, nil
		key := wysiwygLayoutKey{
			docRev:      e.doc.Revision(),
			width:       width,
			fontSize:    e.fontSize,
			lineHeight:  e.cache.lineHeight,
			readingCol:  e.cache.readingWidth,
			family:      e.cache.family,
			weight:      e.cache.weight,
			diagramText: e.cache.diagramStyle.Text,
			diagramFill: e.cache.diagramStyle.NodeFill,
			diagramLine: e.cache.diagramStyle.NodeLine,
			imageRev:    e.imageRev,
			collapseRev: e.collapseRev,
			mathCaret:   e.doc.InlineMathOrigin(e.cache.caret),
		}
		if e.wysiwygLaid && key == e.wysiwygKey {
			return e.wysiwygLay
		}
		e.flowCount++
		e.wysiwygLay = flow(e.doc, width, e.fontSize, e.cache, e.images)
		e.wysiwygKey, e.wysiwygLaid = key, true
		return e.wysiwygLay
	}
	key := sourceLayoutKey{docRev: e.doc.Revision(), width: width, fontSize: e.fontSize, lineHeight: e.cache.lineHeight, readingCol: e.cache.readingWidth, family: e.cache.family, weight: e.cache.weight, syntax: e.sourceSyntax != nil}
	if e.sourceLaid && key == e.sourceKey {
		return e.sourceLay
	}
	e.cache.sourceSpans, e.cache.sourceKinds = nil, nil
	if e.sourceSyntax != nil {
		e.cache.sourceSpans = e.sourceSyntax(e.doc.Text())
		e.cache.sourceKinds = sourceKindTable(e.cache.sourceSpans, e.doc.Len())
	}
	e.flowCount++
	e.sourceLay = flow(e.doc, width, e.fontSize, e.cache, e.images)
	e.sourceKey, e.sourceLaid = key, true
	return e.sourceLay
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// HandleInput 处理一次输入事件，供原生验收、源码封装与测试复用。
func (e *Editor) HandleInput(ev ui.InputEvent) bool {
	e.wakeMu.RLock()
	c := e.ctx
	e.wakeMu.RUnlock()
	return e.handleInput(c, ev)
}

// Text 返回当前可见纯文本。
func (e *Editor) Text() string { return e.doc.Text() }

// PointForOffset 返回文档偏移对应的内容坐标（光标左上角与行高）。
func (e *Editor) PointForOffset(offset int) (x, y, h float32) {
	n := e.doc.Len()
	if offset < 0 {
		offset = 0
	}
	if offset > n {
		offset = n
	}
	lay := e.lay
	if e.width < 120 {
		e.cache.source = e.sourceMode
		e.cache.collapsed = e.collapsed
		lay = e.reflow(720)
		e.lay = lay
	}
	li := lay.lineAt(offset)
	if li < 0 {
		return padX, padY, e.fontSize
	}
	ln := lay.lines[li]
	b := blockBoxIn(lay, ln.block)
	return b.x + ln.caretX(offset), ln.y, ln.height
}

// Focus 让正文取回键盘焦点，供工具栏操作后继续输入。
func (e *Editor) Focus() {
	if e.scrollBox.Valid() {
		e.scrollBox.Focus()
		e.wantFocus = false
		return
	}
	e.wantFocus = true
	e.touch()
}

// SlashAnchor 在空段落行输入 "/" 时返回筛选关键词与光标视口位置，供桌面层浮出斜杠插入菜单。
func (e *Editor) SlashAnchor() (query string, x, y, lineH, viewW, viewH float32, ok bool) {
	if e.readOnly || e.sourceMode || e.anchor != e.focus || e.compose != "" || e.width <= 0 {
		return "", 0, 0, 0, 0, 0, false
	}
	bi := e.doc.BlockIndexAt(e.focus)
	blocks := e.doc.Blocks()
	if bi < 0 || bi >= len(blocks) || blocks[bi].Kind != richtext.Paragraph {
		return "", 0, 0, 0, 0, 0, false
	}
	var sb strings.Builder
	for _, run := range blocks[bi].Runs {
		sb.WriteString(run.Text)
	}
	text := sb.String()
	runes := []rune(text)
	if len(runes) == 0 || runes[0] != '/' || len(runes) > 24 {
		return "", 0, 0, 0, 0, 0, false
	}
	// 确认光标恰好停在该段落行末。
	allRunes := []rune(e.doc.Text())
	if e.focus < len(runes) || e.focus > len(allRunes) {
		return "", 0, 0, 0, 0, 0, false
	}
	if e.focus < len(allRunes) && allRunes[e.focus] != '\n' {
		return "", 0, 0, 0, 0, 0, false
	}
	if e.focus > len(runes) && allRunes[e.focus-len(runes)-1] != '\n' {
		return "", 0, 0, 0, 0, 0, false
	}
	if string(allRunes[e.focus-len(runes):e.focus]) != text {
		return "", 0, 0, 0, 0, 0, false
	}
	for _, r := range runes[1:] {
		if r == ' ' || r == '\t' || r == '\n' {
			return "", 0, 0, 0, 0, 0, false
		}
	}
	px, py, lh := e.PointForOffset(e.focus)
	sx, sy := e.scrollPos()
	px -= sx
	py -= sy
	if py+lh < 0 || py > e.viewH {
		return "", 0, 0, 0, 0, 0, false
	}
	return string(runes[1:]), px, py, lh, e.width, e.viewH, true
}

// ConsumeSlash 删除当前段落行的 "/关键词" 并可选插入给定 Markdown 文本。
func (e *Editor) ConsumeSlash(markdown string) bool {
	query, _, _, _, _, _, ok := e.SlashAnchor()
	if !ok {
		return false
	}
	slashLen := 1 + utf8.RuneCountInString(query)
	start := e.focus - slashLen
	if start < 0 {
		start = 0
	}
	sel := richtext.Selection{Start: start, End: e.focus}
	var out richtext.Selection
	if markdown != "" {
		out = e.doc.PasteSelection(sel, markdown)
	} else {
		out = e.doc.Delete(sel.Start, sel.End)
	}
	e.anchor, e.focus = out.Start, out.End
	e.hasGoalX = false
	e.dirty = true
	e.reveal = true
	e.touch()
	return true
}

// SelectedMarkdown 返回当前非空选区对应的 Markdown 文本；没有选区时返回空串。
func (e *Editor) SelectedMarkdown() string {
	sel := e.selection()
	if sel.Start == sel.End {
		return ""
	}
	if e.sourceMode {
		runes := []rune(e.doc.Text())
		if sel.Start < 0 || sel.End > len(runes) || sel.Start >= sel.End {
			return ""
		}
		return string(runes[sel.Start:sel.End])
	}
	return e.doc.SliceMarkdown(sel)
}

// ReplaceSelectionMarkdown 用给定 Markdown 替换当前选区（或光标处插入），完整保留撤销栈。
func (e *Editor) ReplaceSelectionMarkdown(markdown string) bool {
	if e.readOnly || markdown == "" {
		return false
	}
	e.cancelCompose()
	sel := e.selection()
	var out richtext.Selection
	if e.sourceMode {
		out = e.doc.Replace(sel, markdown)
	} else {
		out = e.doc.PasteSelection(sel, markdown)
	}
	e.anchor, e.focus = out.Start, out.End
	e.pending = 0
	e.hasGoalX = false
	e.dirty = true
	e.reveal = true
	e.wantFocus = true
	e.touch()
	return true
}

// InsertAfterSelectionMarkdown 在当前选区/光标所在块之后插入给定 Markdown 内容，完整保留撤销栈。
func (e *Editor) InsertAfterSelectionMarkdown(markdown string) bool {
	if e.readOnly || markdown == "" {
		return false
	}
	e.cancelCompose()
	sel := e.selection()
	var out richtext.Selection
	if e.sourceMode {
		out = e.doc.Insert(sel.End, "\n\n"+markdown)
	} else {
		out = e.doc.InsertBlockAfter(sel.End, markdown)
	}
	e.anchor, e.focus = out.Start, out.End
	e.pending = 0
	e.hasGoalX = false
	e.dirty = true
	e.reveal = true
	e.wantFocus = true
	e.touch()
	return true
}

// ContextBeforeCaret 返回光标之前最多 maxRunes 个字符的上下文文本，供 AI 续写参考。
func (e *Editor) ContextBeforeCaret(maxRunes int) string {
	if maxRunes <= 0 {
		maxRunes = 1500
	}
	runes := []rune(e.doc.Text())
	end := min(max(e.focus, 0), len(runes))
	start := max(0, end-maxRunes)
	return string(runes[start:end])
}

// CodeBlockAction 返回当前鼠标悬停的代码块右上角坐标（相对视口）、语言名与源码，供桌面层浮出复制按钮。
func (e *Editor) CodeBlockAction() (rightX, topY float32, lang, code string, ok bool) {
	if e.sourceMode || e.dragging || e.hoverCodeIdx < 0 || e.width <= 0 {
		return 0, 0, "", "", false
	}
	blocks := e.doc.Blocks()
	if e.hoverCodeIdx >= len(blocks) || blocks[e.hoverCodeIdx].Kind != richtext.Code {
		return 0, 0, "", "", false
	}
	sx, sy := e.scrollPos()
	for i := range e.lay.blocks {
		b := e.lay.blocks[i]
		if b.kind != richtext.Code || b.index != e.hoverCodeIdx {
			continue
		}
		rx := b.x + b.w - sx
		ty := b.y - sy
		if e.viewH > 0 && (ty+b.h < 16 || ty > e.viewH-24) {
			return 0, 0, "", "", false
		}
		blk := blocks[e.hoverCodeIdx]
		return rx, max(6, ty+6), strings.TrimSpace(blk.Lang), strings.TrimRight(blk.Code, "\n"), true
	}
	return 0, 0, "", "", false
}

// SelectionAnchor 返回非空选区起点在编辑区视口内的位置，供浮动格式栏定位。
// 拖选尚未结束、输入法组合中、选区滚出视口或处于阅读模式时 ok 为 false。
func (e *Editor) SelectionAnchor() (x, y, lineH, viewW float32, ok bool) {
	sel := e.selection()
	if sel.Start == sel.End || e.dragging || e.compose != "" || e.width <= 0 || e.readOnly {
		return 0, 0, 0, 0, false
	}
	x, y, lineH = e.PointForOffset(sel.Start)
	sx, sy := e.scrollPos()
	x -= sx
	y -= sy
	if y+lineH < 0 || y > e.viewH {
		return 0, 0, 0, 0, false
	}
	return x, y, lineH, e.width, true
}

// BlockRect 返回块的内容矩形。越界或被折叠隐藏时 ok 为 false。
func (e *Editor) BlockRect(index int) (x, y, w, h float32, ok bool) {
	if e.lay.width == 0 {
		e.cache.source = e.sourceMode
		e.cache.collapsed = e.collapsed
		e.lay = e.reflow(720)
	}
	b, found := findBlockBox(e.lay, index)
	if !found {
		return 0, 0, 0, 0, false
	}
	return b.x, b.y, b.w, b.h, true
}

func markByName(name string) (richtext.Mark, bool) {
	switch name {
	case "bold":
		return richtext.MarkBold, true
	case "italic":
		return richtext.MarkItalic, true
	case "code":
		return richtext.MarkCode, true
	case "strike":
		return richtext.MarkStrike, true
	default:
		return 0, false
	}
}

// safeURL 拒绝 javascript: 等危险协议。image 为真时只允许 http(s)。
func safeURL(url string, image bool) bool {
	u := strings.TrimSpace(url)
	if u == "" || strings.ContainsAny(u, "\n\r\t\\") {
		return false
	}
	for _, r := range u {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	low := strings.ToLower(u)
	if strings.HasPrefix(low, "data:") {
		return !image && strings.HasPrefix(low, "data:image/")
	}
	scheme, rest, ok := strings.Cut(u, ":")
	if !ok || strings.ContainsAny(scheme, "/?#") {
		return !image
	}
	_ = rest
	switch strings.ToLower(scheme) {
	case "http", "https":
		return true
	case "mailto", "tel":
		return !image
	default:
		return false
	}
}

// LayoutSnapshot 返回最近一帧的只读排版数据，坐标是滚动前的内容坐标。
type LayoutSnapshot struct {
	Width, Height, ViewHeight, ScrollX, ScrollY float32
	Lines                                       []LineSnapshot
	Images                                      []ImageSnapshot
}

// ImageSnapshot 记录图片实际显示尺寸与所在正文块的可用宽度。
type ImageSnapshot struct {
	Width, Height, ContentWidth float32
	TextRuns                    int
}
type LineSnapshot struct {
	Text          string
	Origin, Count int
	X, Y, Height  float32
}

func (e *Editor) LayoutSnapshot() LayoutSnapshot {
	sx, sy := e.scrollPos()
	out := LayoutSnapshot{Width: e.lay.width, Height: e.lay.height, ViewHeight: e.viewH, ScrollX: sx, ScrollY: sy}
	for _, ln := range e.lay.lines {
		out.Lines = append(out.Lines, LineSnapshot{Text: ln.text, Origin: ln.origin, Count: ln.count, X: e.blockBox(ln.block).x + ln.prefix, Y: ln.y, Height: ln.height})
		for _, span := range ln.spans {
			pic := e.images[span.image]
			if pic == nil || len(span.glyphs) == 0 {
				continue
			}
			w, h := pic.Size()
			if w <= 0 || h <= 0 {
				continue
			}
			scale := min(span.glyphs[0].Advance/float32(w), (ln.height-2)/float32(h))
			out.Images = append(out.Images, ImageSnapshot{Width: float32(w) * scale, Height: float32(h) * scale, ContentWidth: e.blockBox(ln.block).w, TextRuns: len(pic.texts)})
		}
	}
	for _, b := range e.lay.blocks {
		if b.image == nil {
			continue
		}
		h := b.h - 8
		if b.alt != "" {
			h -= e.fontSize + 6
		}
		w, ih := b.image.Size()
		if w <= 0 || ih <= 0 {
			continue
		}
		scale := min(b.w/float32(w), h/float32(ih))
		out.Images = append(out.Images, ImageSnapshot{Width: float32(w) * scale, Height: float32(ih) * scale, ContentWidth: b.w, TextRuns: len(b.image.texts)})
	}
	return out
}

// toggleTaskAt 只有点击复选框才切换完成状态，文字区域继续用于选区。
func (e *Editor) toggleTaskAt(x, y float32) bool {
	bi, ok := e.taskAt(x, y)
	if !ok || e.readOnly {
		return false
	}
	blocks := e.doc.Blocks()
	if bi < 0 || bi >= len(blocks) {
		return false
	}
	rev := e.doc.Revision()
	e.doc.SetChecked(bi, !blocks[bi].Checked)
	e.cancelCompose()
	e.dragging = false
	e.hasGoalX = false
	if e.doc.Revision() != rev {
		e.dirty = true
	}
	return true
}
