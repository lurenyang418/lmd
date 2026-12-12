package desktop

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/nativeeditor"
)

func (a *nativeApp) openLightbox(pic *nativeeditor.Picture, alt string) {
	if pic == nil {
		return
	}
	a.lightboxPic = pic
	a.lightboxAlt = strings.TrimSpace(alt)
	a.lightboxZoom = 1
	a.lightboxOpen = true
	a.notify()
}

func (a *nativeApp) closeLightbox() {
	a.lightboxOpen = false
	a.lightboxPic = nil
	a.lightboxAlt = ""
	a.lightboxZoom = 1
	a.notify()
}

func (a *nativeApp) stepLightboxZoom(delta float32) {
	next := a.lightboxZoom + delta
	if next < 0.5 {
		next = 0.5
	} else if next > 3.0 {
		next = 3.0
	}
	a.lightboxZoom = float32(int(next*100+0.5)) / 100
	a.notify()
}

// viewLightbox 在双击正文图片时弹出轻量灯箱预览，支持缩放与滚览。
func (a *nativeApp) viewLightbox() {
	c := ui.Current()
	ui.Dialog(a.lightboxOpenSig, func(panel ui.Element) {
		panel.OverlayShortcut(ui.Cmd, ui.KeyEqual, func() { a.stepLightboxZoom(0.25) })
		panel.OverlayShortcut(ui.Cmd, ui.KeyMinus, func() { a.stepLightboxZoom(-0.25) })
		panel.OverlayShortcut(ui.Cmd, ui.Key0, func() {
			a.lightboxZoom = 1
			a.notify()
		})
		ui.Dynamic(func() {
			_ = a.uiRev.Get()
			p := settingsColors(c.Theme().Dark)
			title := a.lightboxAlt
			if title == "" {
				title = "图片预览"
			}
			ui.Row().Style(style.Width(500), style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(scaledNum(15)), style.TextColor(p.ink), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
				ui.Row().Style(style.Height(scaledPx(28)), style.Padding(0, 6), style.Gap(4), style.Align(style.Center), style.Radius(8), style.Background(p.fillStrong)).Children(func() {
					stepBtn := func(lbl, sign string, delta float32, disabled bool) {
						b := ui.ButtonBase().Style(style.Width(scaledPx(22)), style.Height(scaledPx(22)), style.Radius(6), style.Cursor(style.CursorPointer)).Label(lbl).Disabled(disabled)
						if disabled {
							b.Style(style.Opacity(.4), style.Cursor(style.CursorDefault))
						}
						b.Children(func() {
							ui.Text(sign).Style(style.FontSize(scaledNum(14)), style.TextColor(p.ink))
						})
						b.OnClick(func() { a.stepLightboxZoom(delta) })
					}
					stepBtn("缩小图片", "−", -0.25, a.lightboxZoom <= 0.5)
					reset := ui.ButtonBase().Style(style.Padding(0, 4), style.Height(scaledPx(22)), style.Radius(6), style.Cursor(style.CursorPointer)).Label("重置缩放")
					reset.Children(func() {
						ui.Text(fmt.Sprintf("%d%%", int(a.lightboxZoom*100+0.5))).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(11)), style.TextColor(p.ink))
					})
					reset.OnClick(func() {
						a.lightboxZoom = 1
						a.notify()
					})
					stepBtn("放大图片", "+", 0.25, a.lightboxZoom >= 3.0)
				})
				nativeIconButton("x", "关闭预览").OnClick(func() { a.closeLightbox() })
			})

			pic := a.lightboxPic
			dark := c.Theme().Dark
			zoom := a.lightboxZoom
			if zoom <= 0 {
				zoom = 1
			}
			const viewW, viewH = float32(500), float32(380)
			drawW, drawH := viewW, viewH
			if pic != nil {
				pw, ph := pic.Size()
				if pw > 0 && ph > 0 {
					baseScale := min(1, min(viewW/float32(pw), viewH/float32(ph)))
					drawW = max(viewW, float32(pw)*baseScale*zoom)
					drawH = max(viewH, float32(ph)*baseScale*zoom)
				}
			}
			ui.ScrollView().Style(
				style.Width(viewW),
				style.Height(viewH),
				style.Margin(8, 0, 0, 0),
				style.Radius(10),
				style.Background(p.fill),
			).Children(func() {
				ui.Box().Style(style.Width(drawW), style.Height(drawH)).Label("图片预览画布").Draw(func(painter *ui.Painter, r ui.Rect) {
					if pic == nil {
						return
					}
					pw, ph := pic.Size()
					if pw <= 0 || ph <= 0 {
						return
					}
					baseScale := min(1, min(viewW/float32(pw), viewH/float32(ph)))
					w := float32(pw) * baseScale * zoom
					h := float32(ph) * baseScale * zoom
					x := r.X + max(0, (r.W-w)/2)
					y := r.Y + max(0, (r.H-h)/2)
					pic.Paint(painter, ui.Rect{X: x, Y: y, W: w, H: h}, dark)
				})
			})
		})
	})
}

// openRelativeMarkdownLink 解析并安全打开当前文档内的相对 .md/.markdown 链接。
// 仅允许落在当前文档目录或所属工作区根目录内的普通文件，拒绝目录越界与符号链接逃逸。
func (a *nativeApp) openRelativeMarkdownLink(rawURL string) bool {
	s := strings.TrimSpace(rawURL)
	if s == "" || strings.ContainsAny(s, "\x00\\:") || strings.HasPrefix(s, "/") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return false
	}
	rel := u.Path
	low := strings.ToLower(rel)
	if !strings.HasSuffix(low, ".md") && !strings.HasSuffix(low, ".markdown") {
		return false
	}
	tab := a.active()
	if tab == nil {
		return true
	}
	doc, ok := a.document(tab.id)
	if !ok || doc.Path == "" {
		a.notice = "请先保存当前文档再打开相对路径链接"
		a.notify()
		return true
	}
	docDir := filepath.Dir(doc.Path)
	target := filepath.Clean(filepath.Join(docDir, filepath.FromSlash(rel)))

	realTarget, allowed := resolvedPathWithinBase(docDir, target)
	if !allowed && a.workspace != nil {
		if st, err := a.workspace.Current(); err == nil && st.Workspace != nil && st.Workspace.Path != "" {
			if _, docInWS := resolvedPathWithinBase(st.Workspace.Path, doc.Path); docInWS {
				realTarget, allowed = resolvedPathWithinBase(st.Workspace.Path, target)
			}
		}
	}
	if !allowed {
		if _, err := os.Lstat(target); os.IsNotExist(err) {
			a.notice = "未找到目标文档：" + filepath.Base(target)
		} else {
			a.notice = "相对链接超出当前文档或工作区目录，已拒绝打开"
		}
		a.notify()
		return true
	}
	info, err := os.Stat(realTarget)
	if err != nil || info.IsDir() {
		a.notice = "未找到目标文档：" + filepath.Base(target)
		a.notify()
		return true
	}
	a.enqueueOpen([]string{realTarget})
	return true
}

func resolvedPathWithinBase(baseDir, target string) (string, bool) {
	if !pathWithinBase(baseDir, target) {
		return "", false
	}
	realBase, err := filepath.EvalSymlinks(baseDir)
	if err != nil {
		return "", false
	}
	realTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", false
	}
	if !pathWithinBase(realBase, realTarget) {
		return "", false
	}
	return realTarget, true
}

func pathWithinBase(baseDir, target string) bool {
	if baseDir == "" || target == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(baseDir), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
