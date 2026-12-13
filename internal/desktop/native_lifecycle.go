package desktop

import (
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/documents"
)

// installNativeCloseHandler 在关闭前于主线程同步编辑器，再询问未保存文档。
// 不调用 Page 或 Eval。返回的函数供更新安装后重启：先走同一套关闭检查。
func installNativeCloseHandler(win *mygo.Window, app *nativeApp) func() {
	var prompting, restarting, approved atomic.Bool
	finish := func() {
		app.persistSessionSync()
		app.markClosed()
		app.clearRecovery()
		if restarting.Swap(false) {
			approved.Store(true)
			mygo.App.Relaunch()
			return
		}
		win.Destroy()
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		if approved.Swap(false) {
			return
		}
		if !prompting.CompareAndSwap(false, true) {
			e.PreventDefault()
			return
		}
		// OnClose 已在主线程。先同步正文，再把对话框放到后台，避免挡住事件循环。
		dirty := app.dirtyDocuments()
		for _, saving := range app.saving {
			if saving {
				e.PreventDefault()
				prompting.Store(false)
				restarting.Store(false)
				app.notice = "正在保存，请稍后关闭"
				return
			}
		}
		if len(dirty) == 0 {
			prompting.Store(false)
			if restarting.Load() {
				e.PreventDefault()
				finish()
				return
			}
			// 没有需要确认的文档时放行本次关闭。退出应用时 MyGo 逐个关闭窗口，
			// 拦下后再自行销毁会被当成取消退出，窗口消失而进程留在 Dock 里。
			app.persistSessionSync()
			app.markClosed()
			app.clearRecovery()
			return
		}
		e.PreventDefault()
		app.confirmCloseNotify(dirty, func() {
			// 原提示未包含的标签可能在对话框或保存期间新增输入，必须再次确认。
			known := map[string]bool{}
			for _, doc := range dirty {
				known[doc.ID] = true
			}
			for _, doc := range app.dirtyDocuments() {
				if !known[doc.ID] {
					prompting.Store(false)
					restarting.Store(false)
					app.notice = "关闭期间新增未保存文档，请再次关闭以确认"
					return
				}
			}
			prompting.Store(false)
			finish()
		}, func() { prompting.Store(false); restarting.Store(false) })
	})
	return func() {
		if prompting.Load() || !restarting.CompareAndSwap(false, true) {
			return
		}
		win.Close()
	}
}

// View 挂载原生主界面。在 MyGo 1.0 保留模式下只执行一次，状态变化通过信号局部刷新。
func (a *nativeApp) View() {
	c := ui.Current()
	a.ensureSignals()
	a.mu.Lock()
	a.uiCtx = c
	a.mu.Unlock()

	var cancelTimer func()
	var scheduleTick func(time.Duration)
	scheduleTick = func(delay time.Duration) {
		if delay <= 0 {
			delay = activeFrameInterval
		}
		cancelTimer = c.After(delay, func() {
			if a.closed.Load() {
				return
			}
			now := c.Now()
			edited := a.scheduleAutoSave(now)
			if a.recoveryAt.IsZero() || now.Sub(a.recoveryAt) >= recoveryWriteInterval {
				a.recoveryAt = now
				a.persistRecovery()
			}
			a.watchExternal(now)
			if edited || a.notice != "" {
				a.notify()
			}
			scheduleTick(a.nextFrameDelay(now, edited))
		})
	}
	scheduleTick(activeFrameInterval)
	ui.OnCleanup(func() {
		if cancelTimer != nil {
			cancelTimer()
		}
		a.mu.Lock()
		if a.uiCtx == c {
			a.uiCtx = nil
		}
		a.mu.Unlock()
	})

	// 同步主题与缩放字号，响应设置与系统深浅色切换。
	ui.Watch(a.themeKeySig.Get, func(nativeThemeKey, nativeThemeKey) {
		a.applyTheme(c)
	})
	ui.Effect(func() {
		a.effectiveDark = c.Theme().Dark
	})

	// 消费提示消息，下一帧弹出原生 Toast，避免在当前同步命令返回前清空 a.notice。
	ui.Watch(func() uint64 { return a.uiRev.Get() }, func(uint64, uint64) {
		if a.notice != "" {
			c.Post(func() {
				if a.notice != "" {
					msg := a.notice
					a.notice = ""
					c.Toast(msg)
				}
			})
		}
		if a.verifyStep != nil {
			a.verifyStep()
		}
	})

	// 弹窗被 Escape 或遮罩关闭时，把信号写回字段并刷新状态。
	watchDialogOpen := func(sig *ui.Signal[bool], field *bool, onClose func()) {
		ui.Watch(sig.Get, func(open, prev bool) {
			if *field != open {
				*field = open
				if !open && onClose != nil {
					onClose()
				}
				a.notify()
			}
		})
	}
	watchDialogOpen(a.promptOpenSig, &a.promptOpen, nil)
	watchDialogOpen(a.rawOpenSig, &a.rawOpen, nil)
	watchDialogOpen(a.exportOpenSig, &a.exportOpen, nil)
	watchDialogOpen(a.customThemeOpenSig, &a.customThemeOpen, nil)
	watchDialogOpen(a.shortcutOpenSig, &a.shortcutOpen, func() { a.shortcutRecording = false })
	watchDialogOpen(a.shortcutHelpOpenSig, &a.shortcutHelpOpen, nil)
	watchDialogOpen(a.paletteOpenSig, &a.paletteOpen, nil)
	watchDialogOpen(a.quickOpenSig, &a.quickOpen, nil)
	watchDialogOpen(a.wsSearchOpenSig, &a.wsSearchOpen, nil)
	watchDialogOpen(a.aiOpenSig, &a.aiOpen, func() { a.stopAIRequest() })
	watchDialogOpen(a.lightboxOpenSig, &a.lightboxOpen, func() { a.closeLightbox() })
	watchDialogOpen(a.checkOpenSig, &a.checkOpen, nil)
	watchDialogOpen(a.updateOpenSig, &a.updateOpen, func() { a.dismissUpdate() })

	a.registerShortcuts()

	ui.Show(a.settingsOnSig, func() {
		a.viewSettings()
	}, func() {
		winSize := c.Size()
		showSidebar := ui.NewMemo(func() bool {
			return a.sidebarSig.Get() >= 80 && winSize.Get().Width >= 600
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
			ui.Show(showSidebar, func() {
				// 侧栏四周各留 8 的外边距，用内边距实现以免高度溢出窗口；右侧外边距由拖动手柄占据。
				ui.Box().Style(
					s.Width(func() s.Length {
						return s.Px(sidebarWidth(a.sidebarWidthSig.Get(), winSize.Get().Width) - sidebarHandleWidth)
					}),
					s.NoShrink(true),
					s.Height(s.Fill),
					s.Padding(8, 8-sidebarHandleWidth, 8, 8),
				).Children(func() { a.viewSidebar() })
				a.viewSidebarHandle()
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				a.viewTitleBar()
				ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() { a.viewEditor() })
			})
		})
	})

	a.viewPrompt()
	a.viewRawEditor()
	a.viewExportDialog()
	a.viewCustomThemeDialog()
	a.viewShortcutHelpDialog()
	a.viewCommandPalette()
	a.viewQuickOpen()
	a.viewWorkspaceSearch()
	a.viewAIDialog()
	a.viewLightbox()
	a.viewCheckDialog()
	a.viewUpdateDialog()
}

const (
	nativeLightPaper      = "#faf9f5"
	nativeDarkPaper       = "#242220"
	activeFrameInterval   = 250 * time.Millisecond
	recoveryWriteInterval = 2 * time.Second
)

var (
	nativeLightTheme = buildNativeTheme(false)
	nativeDarkTheme  = buildNativeTheme(true)
)

func (a *nativeApp) hasPendingEdit() bool {
	for _, tab := range a.tabs {
		if a.pendingEdit(tab) {
			return true
		}
	}
	return false
}

func (a *nativeApp) hasPendingAutoSave() bool {
	if !a.settings.AutoSave || len(a.editedAt) == 0 {
		return false
	}
	for id, since := range a.editedAt {
		if since.IsZero() || a.saving[id] || a.conflicts[id] {
			continue
		}
		if doc, ok := a.document(id); ok && doc.Path != "" {
			return true
		}
	}
	return false
}

// nextFrameDelay 计算下一次定时唤醒的间隔：活跃编辑或待自动保存保持 250ms；
// 完全空闲时按外部文件检查或恢复落盘的剩余时间注册，避免 4Hz 空转。
func (a *nativeApp) nextFrameDelay(now time.Time, edited bool) time.Duration {
	if edited || a.hasPendingEdit() || a.hasPendingAutoSave() {
		return activeFrameInterval
	}
	delay := externalInterval
	if !a.externalAt.IsZero() {
		if rem := externalInterval - now.Sub(a.externalAt); rem > 0 && rem < delay {
			delay = rem
		}
	}
	if a.recoveryPending && !a.recoveryBlocked && !a.recoveryAt.IsZero() {
		if rem := recoveryWriteInterval - now.Sub(a.recoveryAt); rem > 0 && rem < delay {
			delay = rem
		}
	}
	return delay
}

// buildNativeTheme 构建一套只读语义主题，供浅色与深色包级缓存复用。
func buildNativeTheme(dark bool) *ui.Theme {
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}
	// 叶笺的纸色，不沿用控件库的纯白默认。
	if !dark {
		base.Background = s.Hex(nativeLightPaper)
		base.Surface = s.Hex("#f1eee6")
		base.Text = s.Hex("#47423c")
		base.TextMuted = s.Hex("#797168")
		base.Border = s.Hex("#e8e1d7")
		base.Accent = s.Hex("#bd7858")
	} else {
		// 深色与浅色同一暖色相，只降低明度，不混入蓝灰。
		base.Background = s.Hex(nativeDarkPaper)
		base.Surface = s.Hex("#2e2b28")
		base.Text = s.Hex("#d6d1ca")
		base.TextMuted = s.Hex("#a29a90")
		base.Border = s.Hex("#3b3834")
		base.Accent = s.Hex("#d49a7b")
	}
	base.SurfaceHover = base.Surface.Mix(base.Text, .06)
	base.SurfacePressed = base.Surface.Mix(base.Text, .12)
	base.AccentHover = base.Accent.Mix(s.RGB(255, 255, 255), .08)
	base.AccentPressed = base.Accent.Mix(s.RGB(255, 255, 255), .16)
	// 暖色按钮上使用深墨色，避免深色主题中白字与浅强调色对比不足。
	base.AccentText = s.Hex(nativeDarkPaper)
	base.Selection = base.Accent.Alpha(.25)
	base.Focus = base.Accent.Alpha(.55)
	// 滚动条用细而淡的墨色，悬停在滚动区上才出现。
	base.Scrollbar = base.TextMuted.Alpha(0.3)
	base.ScrollbarWidth = 4
	base.Font = "Inter"
	base.FontSize = uiThemeFontSize
	return base
}

// nativeTheme 返回缓存的只读语义主题，供书写、设置、源码和导出共用，调用方不得修改返回值。
func nativeTheme(dark bool) *ui.Theme {
	if dark {
		return nativeDarkTheme
	}
	return nativeLightTheme
}

func nativeThemeSource(theme string) mygo.ThemeSource {
	switch theme {
	case "light":
		return mygo.ThemeLight
	case "dark":
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

// syncWindowTheme 把应用主题同步给原生窗口外观和隐藏标题栏的窗口按钮（Windows）。
func (a *nativeApp) syncWindowTheme(source mygo.ThemeSource) {
	win := a.window()
	if win == nil || win.IsDestroyed() {
		return
	}
	if mygo.Theme.Source() != source {
		mygo.Theme.SetSource(source)
	}
	win.SetWindowButtonsTheme(source)
}

func (a *nativeApp) applyTheme(c *ui.Context) {
	// 界面文字随字号设置等比缩放：默认字号下取基准字号。
	fontSize := uiThemeFontSize * a.settings.FontSize / uiBaseFontSize
	light := *nativeTheme(false)
	light.FontSize = fontSize
	dark := *nativeTheme(true)
	dark.FontSize = fontSize
	a.syncWindowTheme(nativeThemeSource(a.settings.Theme))
	switch a.settings.Theme {
	case "light":
		a.cachedTheme = &light
		a.cachedThemeDark = false
		a.cachedThemeFontSize = fontSize
		c.SetTheme(a.cachedTheme)
		a.effectiveDark = false
	case "dark":
		a.cachedTheme = &dark
		a.cachedThemeDark = true
		a.cachedThemeFontSize = fontSize
		c.SetTheme(a.cachedTheme)
		a.effectiveDark = true
	default:
		c.SetThemes(&light, &dark)
		a.effectiveDark = c.Theme().Dark
		if a.effectiveDark {
			a.cachedTheme = &dark
		} else {
			a.cachedTheme = &light
		}
		a.cachedThemeDark = a.effectiveDark
		a.cachedThemeFontSize = fontSize
	}
}

func (a *nativeApp) registerShortcuts() {
	ui.DynamicOn(a.shortcutsSig.Get, func(sc nativeShortcuts) {
		parsed := parsedShortcuts(sc)
		for i, item := range shortcutActions {
			p := parsed[i]
			if !p.ok {
				continue
			}
			action := item
			ui.Shortcut(p.mods, p.key, func() {
				// 任意模态对话框打开时屏蔽主窗口快捷键，避免输入期间误触发文档或格式操作。
				if a.promptOpen || a.rawOpen || a.updateOpen || a.exportOpen || a.customThemeOpen || a.shortcutOpen || a.quickOpen || a.wsSearchOpen || a.aiOpen || a.lightboxOpen || a.checkOpen {
					return
				}
				if a.paletteOpen {
					if action.id == "commandPalette" {
						a.command("command-palette")
					}
					return
				}
				if a.shortcutHelpOpen {
					if action.id == "shortcutHelp" {
						a.command("shortcut-help")
					}
					return
				}
				// 设置页里只响应打开/关闭设置，避免误触发新建、保存等文档操作。
				if a.settingsOn {
					if action.id == "settings" {
						a.command("settings")
					}
					return
				}
				if sourceMode(a.active()) && action.scope == scopeRichText {
					return
				}
				a.command(action.command)
			})
		}
		ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyS, func() {
			if a.promptOpen || a.rawOpen || a.updateOpen || a.exportOpen || a.customThemeOpen || a.shortcutOpen || a.settingsOn {
				return
			}
			a.toggleWorkspaceSearch()
		})
		ui.Shortcut(ui.Cmd, ui.KeyP, func() {
			if a.promptOpen || a.rawOpen || a.updateOpen || a.exportOpen || a.customThemeOpen || a.shortcutOpen || a.settingsOn {
				return
			}
			a.toggleQuickOpen()
		})
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyT, func() {
			if a.anyModalOpen() || a.settingsOn {
				return
			}
			a.reopenClosedTab()
		})
		digitKeys := [9]ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}
		for slot, dk := range digitKeys {
			idx := slot
			ui.Shortcut(ui.Cmd, dk, func() {
				if a.anyModalOpen() || a.settingsOn {
					return
				}
				a.selectTabShortcut(idx)
			})
		}
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
			if a.anyModalOpen() || a.settingsOn || sourceMode(a.active()) {
				return
			}
			a.command("redo")
		})
		ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
			if a.anyModalOpen() || a.settingsOn || sourceMode(a.active()) {
				return
			}
			a.command("undo")
		})
	})
}

func (a *nativeApp) anyModalOpen() bool {
	return a.promptOpen || a.rawOpen || a.updateOpen || a.exportOpen || a.customThemeOpen || a.shortcutOpen || a.shortcutHelpOpen || a.paletteOpen || a.quickOpen || a.wsSearchOpen || a.aiOpen || a.lightboxOpen || a.checkOpen
}

func (a *nativeApp) viewPrompt() {
	ui.Dialog(a.promptOpenSig, func(panel ui.Element) {
		title, hint := a.promptTitle, a.promptHint
		if a.promptKind == "link" {
			title, hint = "插入链接", "文字与地址用空格分开；只填地址时两者相同。"
		}
		if title == "" {
			title = "插入"
		}
		confirm := func() {
			if !a.promptOpen {
				return
			}
			a.promptText = a.promptTextSig.Peek()
			if a.promptOK != nil {
				a.promptOK(a.promptText)
			}
			a.promptOpen = false
			a.syncEditor(a.active())
			a.notify()
		}
		panel.OverlayShortcut(0, ui.KeyEnter, confirm)
		ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(scaledNum(18)))
		if hint != "" {
			ui.Text(hint).Style(s.FontSize(scaledNum(12)), s.TextColor(s.Palette.TextMuted))
		}
		ui.TextInput(a.promptTextSig).
			OnChange(func() { a.promptText = a.promptTextSig.Peek() }).
			OnSubmit(confirm).
			Style(s.Width(s.Fill), s.MinWidth(320)).
			AutoFocus()
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.PrimaryButton("确定").Style(s.Cursor(s.CursorPointer)).OnClick(confirm)
			ui.Button("取消").Style(s.BorderWidth(0), s.BorderColor(s.Transparent), s.Cursor(s.CursorPointer)).OnClick(func() {
				a.promptOpen = false
				a.notify()
			})
		})
	})
}

func (a *nativeApp) closeActive() {
	tab := a.active()
	if tab == nil || a.closePrompt || a.saving[tab.id] {
		return
	}
	a.syncEditor(tab)
	doc, ok := a.document(tab.id)
	// 同步后再看存储里的未保存状态，不再次调用 Changed。
	if ok && doc.Dirty {
		a.confirmClose([]documents.Document{doc}, func() { a.finishClose([]string{doc.ID}) })
		return
	}
	a.finishClose([]string{tab.id})
}

func (a *nativeApp) finishClose(ids []string) {
	for _, id := range ids {
		_ = a.files.Close(id)
		a.dropTab(id)
		delete(a.saveGen, id)
		delete(a.saving, id)
		delete(a.conflicts, id)
		delete(a.editedAt, id)
		delete(a.seenText, id)
	}
	if len(a.tabs) == 0 {
		a.adopt(a.files.New(), "")
	}
	if tab := a.active(); tab != nil {
		_, _ = a.files.store.Select(tab.id)
	}
	a.persistRecovery()
	a.persistSession()
	a.refreshTitle()
	a.notify()
}

func (a *nativeApp) confirmClose(dirty []documents.Document, discard func()) {
	a.confirmCloseNotify(dirty, discard, nil)
}

// 一个确认流程持有门闩直到保存或取消结束；不保存只授权丢弃提示时的正文。
func (a *nativeApp) confirmCloseNotify(dirty []documents.Document, done, failed func()) {
	if a.closePrompt {
		if failed != nil {
			failed()
		}
		return
	}
	a.closePrompt = true
	release := func() {
		a.closePrompt = false
		if failed != nil {
			failed()
		}
	}
	finish := func() { a.closePrompt = false; done() }
	win := a.window()
	names := make([]string, 0, len(dirty))
	for _, doc := range dirty {
		names = append(names, doc.Name)
	}
	go func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: win, Type: mygo.MessageQuestion, Message: "要保存文档后再关闭吗？", Detail: "未保存：" + strings.Join(names, "、"), Buttons: []string{"保存", "不保存", "取消"}, DefaultButton: 0, CancelButton: 2})
		a.update(func() {
			if err != nil || res.Button == 2 {
				release()
				return
			}
			if res.Button == 1 {
				a.syncAll()
				if !a.closeSnapshotUnchanged(dirty) {
					release()
					a.notice = "确认期间文档发生变化，请再次关闭以确认新修改"
					return
				}
				finish()
				return
			}
			a.saveThenNotify(dirty, finish, release)
		})
	}()
}

func (a *nativeApp) closeSnapshotUnchanged(dirty []documents.Document) bool {
	for _, before := range dirty {
		if a.saving[before.ID] {
			return false
		}
		if after, ok := a.document(before.ID); ok && after.Content != before.Content {
			return false
		}
	}
	return true
}

// saveThenNotify 逐个保存。未保存文档会弹出保存框；取消或失败时调用 failed，不再继续关闭。
func (a *nativeApp) saveThenNotify(dirty []documents.Document, done func(), failed func()) {
	ids := make([]string, 0, len(dirty))
	for _, doc := range dirty {
		ids = append(ids, doc.ID)
	}
	a.saveThenScoped(dirty, ids, done, failed)
}

func (a *nativeApp) saveThenScoped(dirty []documents.Document, ids []string, done func(), failed func()) {
	if len(dirty) == 0 {
		a.syncAll()
		// 保存完成后仍有新输入时中止关闭，保留输入和恢复记录。
		changed := false
		for _, id := range ids {
			if doc, ok := a.document(id); ok && (doc.Dirty || a.saving[id]) {
				changed = true
			}
		}
		if changed {
			a.notice = "保存期间文档发生变化，请再次关闭以保存新修改"
			if failed != nil {
				failed()
			}
			return
		}
		done()
		return
	}
	doc := dirty[0]
	content := doc.Content
	if tab := a.tabByID(doc.ID); tab != nil && tab.editor != nil {
		a.syncEditor(tab)
		content = tab.editor.Markdown()
	}
	a.saveDocument(doc.ID, content, false, func(ok bool) {
		if !ok {
			if failed != nil {
				failed()
			}
			return
		}
		a.saveThenScoped(dirty[1:], ids, done, failed)
	})
}

// dirtyDocuments 供关闭前读取。调用方须已在主线程同步过编辑器。
func (a *nativeApp) dirtyDocuments() []documents.Document {
	a.syncAll()
	dirty := []documents.Document{}
	for _, doc := range a.files.store.List() {
		if doc.Dirty {
			dirty = append(dirty, doc)
		}
	}
	return dirty
}

// markClosed 拒绝随后的界面回写。关闭确认仍可用已经取出的窗口句柄。
func (a *nativeApp) markClosed() { a.closed.Store(true) }
