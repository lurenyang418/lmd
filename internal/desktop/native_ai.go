package desktop

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/ai"
)

type aiEditorProvider interface {
	SelectedMarkdown() string
	ReplaceSelectionMarkdown(markdown string) bool
	InsertAfterSelectionMarkdown(markdown string) bool
	ContextBeforeCaret(maxRunes int) string
}

var aiRewriteActions = []struct{ id, label string }{
	{"polish", "润色"},
	{"fix", "纠错"},
	{"concise", "精简"},
	{"expand", "扩写"},
	{"translate", "中英互译"},
}

var aiGenerateActions = []struct{ id, label, placeholder string }{
	{"continue", "接着写", "补充续写方向（选填，回车生成）…"},
	{"table", "生成表格", "描述表格主题与列（回车生成）…"},
	{"mermaid", "生成流程图", "描述流程或结构（回车生成）…"},
	{"math", "生成公式", "描述需要的数学公式（回车生成）…"},
}

func (a *nativeApp) openAIRewrite(editor documentEditor) {
	if a.reading || !a.settings.AI.Enabled {
		return
	}
	p, ok := editor.(aiEditorProvider)
	if !ok {
		return
	}
	selected := strings.TrimSpace(p.SelectedMarkdown())
	if selected == "" {
		a.openAIGenerate(editor)
		return
	}
	tab := a.active()
	if tab == nil {
		return
	}
	a.stopAIRequest()
	a.paletteOpen = false
	a.quickOpen = false
	a.wsSearchOpen = false
	a.aiOpen = true
	a.aiMode = "rewrite"
	a.aiAction = "polish"
	a.aiTabID = tab.id
	a.aiSource = selected
	a.aiContext = ""
	a.aiPrompt = ""
	a.aiResult = ""
	a.aiError = ""
	a.notify()
	a.runAIRequest("polish", "")
}

func (a *nativeApp) openAIGenerate(editor documentEditor) {
	if a.reading || !a.settings.AI.Enabled {
		return
	}
	tab := a.active()
	if tab == nil {
		return
	}
	ctxBefore := ""
	if p, ok := editor.(aiEditorProvider); ok {
		ctxBefore = p.ContextBeforeCaret(1500)
	}
	a.stopAIRequest()
	a.paletteOpen = false
	a.quickOpen = false
	a.wsSearchOpen = false
	a.aiOpen = true
	a.aiMode = "generate"
	a.aiAction = "continue"
	a.aiTabID = tab.id
	a.aiSource = ""
	a.aiContext = ctxBefore
	a.aiPrompt = ""
	a.aiResult = ""
	a.aiError = ""
	a.notify()
}

func (a *nativeApp) openAIDocAction(action string) {
	if a.reading || !a.settings.AI.Enabled {
		return
	}
	tab := a.active()
	if tab == nil || tab.editor == nil {
		return
	}
	md := strings.TrimSpace(tab.editor.Markdown())
	if md == "" {
		a.notice = "当前文档为空，无法生成"
		a.notify()
		return
	}
	if runes := []rune(md); len(runes) > 4000 {
		md = string(runes[:4000])
	}
	a.stopAIRequest()
	a.paletteOpen = false
	a.quickOpen = false
	a.wsSearchOpen = false
	a.aiOpen = true
	a.aiMode = "generate"
	a.aiAction = action
	a.aiTabID = tab.id
	a.aiSource = ""
	a.aiContext = md
	a.aiPrompt = ""
	a.aiResult = ""
	a.aiError = ""
	a.notify()
	a.runAIRequest(action, "")
}

func (a *nativeApp) stopAIRequest() {
	a.aiGen++
	if a.aiCancel != nil {
		a.aiCancel()
		a.aiCancel = nil
	}
	a.aiBusy = false
}

func (a *nativeApp) closeAIDialog() {
	a.stopAIRequest()
	a.aiOpen = false
	a.notify()
}

func (a *nativeApp) runAIRequest(action, custom string) {
	if err := a.settings.AI.Validate(); err != nil {
		a.aiError = err.Error() + "（可在设置 → 集成 → AI 助手中配置）"
		a.notify()
		return
	}
	a.stopAIRequest()
	a.aiAction = action
	a.aiResult = ""
	a.aiError = ""
	a.aiBusy = true
	gen := a.aiGen
	ctx, cancel := context.WithCancel(context.Background())
	a.aiCancel = cancel
	cfg := a.settings.AI

	var sysPrompt, userPrompt string
	if a.aiMode == "rewrite" {
		sysPrompt, userPrompt = ai.RewritePrompt(action, custom, a.aiSource)
	} else {
		sysPrompt, userPrompt = ai.GeneratePrompt(action, custom, a.aiContext)
	}
	a.notify()

	go func() {
		_, err := ai.StreamChat(ctx, cfg, sysPrompt, userPrompt, func(delta string) {
			if a.closed.Load() {
				return
			}
			win := a.window()
			if win == nil || win.IsDestroyed() {
				return
			}
			// 流式增量仅更新 aiResultSig，避免每个 token 触发全局 uiRev 重建主界面。
			win.Update(func() {
				if a.closed.Load() || gen != a.aiGen {
					return
				}
				a.aiResult += delta
				if a.aiResultSig != nil {
					a.aiResultSig.Set(a.aiResult)
				}
			})
		})
		a.update(func() {
			if gen != a.aiGen {
				return
			}
			a.aiBusy = false
			a.aiCancel = nil
			if err != nil && !errors.Is(err, context.Canceled) {
				a.aiError = err.Error()
			}
		})
	}()
}

func (a *nativeApp) applyAIResult(insertBelow bool) {
	result := strings.TrimSpace(a.aiResult)
	if result == "" || a.reading {
		return
	}
	tab := a.tabByID(a.aiTabID)
	if tab == nil {
		tab = a.active()
	}
	if tab == nil || tab.editor == nil {
		return
	}
	p, ok := tab.editor.(aiEditorProvider)
	if !ok {
		return
	}
	var applied bool
	if insertBelow {
		applied = p.InsertAfterSelectionMarkdown(result)
	} else {
		applied = p.ReplaceSelectionMarkdown(result)
	}
	if applied {
		a.syncEditor(tab)
	}
	a.closeAIDialog()
}

func (a *nativeApp) viewAIDialog() {
	c := ui.Current()
	ui.Dialog(a.aiOpenSig, func(panel ui.Element) {
		ui.Dynamic(func() {
			_ = a.uiRev.Get()
			p := settingsColors(c.Theme().Dark)
			title := "AI 改写"
			if a.aiMode == "generate" {
				title = "AI 写作"
			}
			ui.Row().Style(style.Width(500), style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Icon(nativeIcons["sparkles"]).Style(style.Width(scaledPx(16)), style.Height(scaledPx(16)), style.TextColor(p.accent), style.NoShrink(true))
				ui.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(scaledNum(18)), style.Grow(1), style.MinWidth(0))
				if a.settings.AI.Model != "" {
					ui.Text(a.settings.AI.Model).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(11)), style.TextColor(p.muted), style.SingleLine(true), style.MaxWidth(200))
				}
			})

			// 预设动作胶囊行。
			ui.Row().Style(style.Width(500), style.Gap(6), style.Margin(6, 0, 4, 0), style.Align(style.Center)).Children(func() {
				if a.aiMode == "rewrite" {
					for _, act := range aiRewriteActions {
						item := act
						active := a.aiAction == item.id
						bg, ink := p.fill, p.ink
						if active {
							bg, ink = p.selected, p.accent
						}
						b := ui.ButtonBase().Key("ai-act:"+item.id).Style(
							style.Height(scaledPx(28)),
							style.Padding(0, 12),
							style.Radius(8),
							style.Background(bg),
							style.Cursor(style.CursorPointer),
							style.Hover(style.Background(p.fillStrong)),
						).Label("AI：" + item.label)
						b.Children(func() {
							ui.Text(item.label).Style(style.FontSize(scaledNum(12)), style.TextColor(ink))
						})
						b.OnClick(func() {
							a.runAIRequest(item.id, "")
						})
					}
				} else {
					for _, act := range aiGenerateActions {
						item := act
						active := a.aiAction == item.id
						bg, ink := p.fill, p.ink
						if active {
							bg, ink = p.selected, p.accent
						}
						b := ui.ButtonBase().Key("ai-gen:"+item.id).Style(
							style.Height(scaledPx(28)),
							style.Padding(0, 12),
							style.Radius(8),
							style.Background(bg),
							style.Cursor(style.CursorPointer),
							style.Hover(style.Background(p.fillStrong)),
						).Label("AI：" + item.label)
						b.Children(func() {
							ui.Text(item.label).Style(style.FontSize(scaledNum(12)), style.TextColor(ink))
						})
						b.OnClick(func() {
							a.aiAction = item.id
							if item.id == "continue" && strings.TrimSpace(a.aiPrompt) == "" {
								a.runAIRequest(item.id, "")
							} else {
								a.notify()
							}
						})
					}
				}
			})
		})

		// 自定义指令输入框，保持稳定挂载避免输入失焦。
		ui.TextInput(a.aiPromptSig).
			Placeholder("输入自定义指令后按回车运行（如：改成更克制的书面语气）…").
			OnChange(func() { a.aiPrompt = a.aiPromptSig.Peek() }).
			OnSubmit(func() {
				q := strings.TrimSpace(a.aiPromptSig.Peek())
				a.aiPrompt = q
				if a.aiMode == "rewrite" {
					act := a.aiAction
					if q != "" {
						act = "custom"
					}
					a.runAIRequest(act, q)
				} else {
					a.runAIRequest(a.aiAction, q)
				}
			}).
			Label("AI 指令输入").
			Style(
				style.Width(500),
				style.Height(scaledPx(32)),
				style.Margin(4, 0, 8, 0),
				style.Radius(10),
				style.BorderWidth(0),
				style.Padding(0, 10),
				style.FontSize(scaledNum(12)),
				style.Dynamic(func() style.Attr {
					p := settingsColors(c.Theme().Dark)
					return style.Of(style.Background(p.fillStrong), style.TextColor(p.ink))
				}),
			)

		// 流式结果预览区：独立订阅 aiResultSig，流式生成期间仅局部重绘预览文本。
		ui.ScrollView().Style(
			style.Width(500),
			style.MinHeight(120),
			style.MaxHeight(300),
			style.Padding(12, 14),
			style.Radius(10),
			style.Background(func() style.Color { return settingsColors(c.Theme().Dark).fill }),
		).Children(func() {
			ui.Dynamic(func() {
				res := a.aiResultSig.Get()
				if res != "" {
					p := settingsColors(c.Theme().Dark)
					ui.Text(res).Style(style.FontSize(scaledNum(13)), style.LineHeight(1.75), style.TextColor(p.ink))
					return
				}
				_ = a.uiRev.Get()
				p := settingsColors(c.Theme().Dark)
				switch {
				case a.aiError != "":
					ui.Text(a.aiError).Style(style.FontSize(scaledNum(12)), style.LineHeight(1.6), style.TextColor(p.muted))
				case a.aiBusy:
					ui.Text("正在生成…").Style(style.FontSize(scaledNum(12)), style.TextColor(p.muted))
				default:
					ui.Text("点击上方动作或输入指令按回车开始生成。").Style(style.FontSize(scaledNum(12)), style.TextColor(p.muted))
				}
			})
		})

		// 底部操作按钮。
		ui.Dynamic(func() {
			_ = a.uiRev.Get()
			p := settingsColors(c.Theme().Dark)
			hasResult := strings.TrimSpace(a.aiResult) != ""
			ui.Row().Style(style.Width(500), style.Gap(8), style.Padding(10, 0, 0, 0), style.Align(style.Center)).Children(func() {
				if a.aiBusy {
					settingsFilled(p, "停止生成").OnClick(func() {
						a.stopAIRequest()
						a.notify()
					})
				} else if hasResult || a.aiError != "" {
					settingsFilled(p, "重新生成").OnClick(func() {
						a.runAIRequest(a.aiAction, a.aiPrompt)
					})
				}
				ui.Spacer()
				settingsLink(p, "关闭").OnClick(func() {
					a.closeAIDialog()
				})
				if a.aiMode == "rewrite" && hasResult && !a.aiBusy {
					settingsFilled(p, "插到下方").OnClick(func() {
						a.applyAIResult(true)
					})
				}
				primaryLabel := "替换选区"
				if a.aiMode == "generate" {
					primaryLabel = "插入正文"
				}
				applyBtn := ui.PrimaryButton(primaryLabel).Disabled(!hasResult || a.aiBusy)
				if hasResult && !a.aiBusy {
					applyBtn.Style(style.Cursor(style.CursorPointer))
				}
				applyBtn.OnClick(func() {
					a.applyAIResult(false)
				})
			})
		})
	})
}
