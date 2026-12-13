package desktop

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/assets"
	"leafmark/internal/richtext"
)

type docIssue struct {
	kind   string // "image" | "link" | "anchor"
	target string
	detail string
	offset int
}

type headingAnchor struct {
	title string
	slug  string
}

func headingAnchorSlug(title string) string {
	var sb strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			sb.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || unicode.IsSpace(r):
			if !prevDash && sb.Len() > 0 {
				sb.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.TrimRight(sb.String(), "-")
}

func isRemoteOrDataURL(raw string) bool {
	low := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") ||
		strings.HasPrefix(low, "mailto:") || strings.HasPrefix(low, "data:")
}

// checkDocumentIssues 静态扫描当前文档中的缺失本地图片、失效相对 .md 链接与无效页内 #锚点。
func checkDocumentIssues(markdown, docPath, workspaceRoot string) ([]docIssue, []headingAnchor) {
	doc := richtext.Parse(markdown)
	blocks := doc.Blocks()

	anchors := make([]headingAnchor, 0, 8)
	validAnchors := map[string]bool{}
	for _, b := range blocks {
		if b.Kind != richtext.Heading {
			continue
		}
		var sb strings.Builder
		for _, r := range b.Runs {
			sb.WriteString(r.Text)
		}
		title := strings.TrimSpace(sb.String())
		if title == "" {
			continue
		}
		slug := headingAnchorSlug(title)
		anchors = append(anchors, headingAnchor{title: title, slug: slug})
		validAnchors[strings.ToLower(title)] = true
		if slug != "" {
			validAnchors[slug] = true
		}
	}

	var issues []docIssue
	checkImage := func(rawURL string, at int) {
		u := strings.TrimSpace(rawURL)
		if u == "" || isRemoteOrDataURL(u) {
			return
		}
		if docPath == "" {
			issues = append(issues, docIssue{kind: "image", target: u, detail: "文档未保存，无法解析相对图片", offset: at})
			return
		}
		if _, _, err := assets.FindImageRaw(docPath, workspaceRoot, u); err != nil {
			issues = append(issues, docIssue{kind: "image", target: u, detail: "未找到对应图片文件", offset: at})
		}
	}

	checkLink := func(rawURL string, at int) {
		u := strings.TrimSpace(rawURL)
		if u == "" || isRemoteOrDataURL(u) {
			return
		}
		if strings.HasPrefix(u, "#") {
			frag := strings.TrimPrefix(u, "#")
			if unesc, err := url.PathUnescape(frag); err == nil {
				frag = unesc
			}
			low := strings.ToLower(strings.TrimSpace(frag))
			if low != "" && !validAnchors[low] && !validAnchors[headingAnchorSlug(frag)] {
				issues = append(issues, docIssue{kind: "anchor", target: u, detail: "未找到匹配的页内标题锚点", offset: at})
			}
			return
		}
		parsed, err := url.Parse(u)
		if err != nil || parsed.Scheme != "" || parsed.Host != "" {
			return
		}
		rel := parsed.Path
		low := strings.ToLower(rel)
		if !strings.HasSuffix(low, ".md") && !strings.HasSuffix(low, ".markdown") {
			return
		}
		if docPath == "" {
			issues = append(issues, docIssue{kind: "link", target: u, detail: "文档未保存，无法验证相对链接", offset: at})
			return
		}
		docDir := filepath.Dir(docPath)
		target := filepath.Clean(filepath.Join(docDir, filepath.FromSlash(rel)))
		realTarget, allowed := resolvedPathWithinBase(docDir, target)
		if !allowed && workspaceRoot != "" {
			if _, docInWS := resolvedPathWithinBase(workspaceRoot, docPath); docInWS {
				realTarget, allowed = resolvedPathWithinBase(workspaceRoot, target)
			}
		}
		if !allowed {
			issues = append(issues, docIssue{kind: "link", target: u, detail: "目标文档不存在或超出目录范围", offset: at})
			return
		}
		if info, err := os.Stat(realTarget); err != nil || info.IsDir() {
			issues = append(issues, docIssue{kind: "link", target: u, detail: "目标文档不存在", offset: at})
		}
	}

	at := 0
	for _, b := range blocks {
		if b.Kind == richtext.Image {
			checkImage(b.URL, at)
		}
		for _, r := range b.Runs {
			if r.Image != nil {
				checkImage(r.Image.URL, at)
			}
			if r.Link != nil && r.Link.URL != "" && r.Link.Footnote == "" {
				checkLink(r.Link.URL, at)
			}
		}
		if b.Kind == richtext.TableBlock && b.Table != nil {
			for _, row := range b.Table.Rows {
				for _, cell := range row {
					for _, r := range cell.Runs {
						if r.Image != nil {
							checkImage(r.Image.URL, at)
						}
						if r.Link != nil && r.Link.URL != "" && r.Link.Footnote == "" {
							checkLink(r.Link.URL, at)
						}
					}
				}
			}
		}
		at += nativeBlockRunes(b) + 1
	}
	return issues, anchors
}

// fixAnchorInMarkdown 将文档中失效的行内锚点链接目标替换为有效锚点。
func fixAnchorInMarkdown(markdown, oldAnchor, newAnchor string) (string, bool) {
	if oldAnchor == "" || newAnchor == "" || oldAnchor == newAnchor {
		return markdown, false
	}
	oldPat := "](" + oldAnchor + ")"
	if !strings.Contains(markdown, oldPat) {
		return markdown, false
	}
	return strings.Replace(markdown, oldPat, "]("+newAnchor+")", 1), true
}

func (a *nativeApp) openDocCheck() {
	a.paletteOpen = false
	a.quickOpen = false
	a.wsSearchOpen = false
	a.checkOpen = true
	a.runDocCheck()
}

func (a *nativeApp) runDocCheck() {
	tab := a.active()
	if tab == nil || tab.editor == nil {
		a.checkIssues = nil
		a.checkAnchors = nil
		a.notify()
		return
	}
	md := tab.editor.Markdown()
	docPath := ""
	if doc, ok := a.document(tab.id); ok {
		docPath = doc.Path
	}
	wsRoot := a.folderPath
	a.checkIssues, a.checkAnchors = checkDocumentIssues(md, docPath, wsRoot)
	a.notify()
}

func (a *nativeApp) repairBrokenAnchor(oldAnchor, newSlug string) {
	tab := a.active()
	if tab == nil || tab.editor == nil || a.reading {
		return
	}
	md := tab.editor.Markdown()
	updated, ok := fixAnchorInMarkdown(md, oldAnchor, "#"+newSlug)
	if !ok {
		a.notice = "未能定位行内锚点写法，请切到源码模式手动修改"
		a.notify()
		return
	}
	a.replaceEditor(tab.id, updated)
	if doc, exists := a.document(tab.id); exists {
		_ = a.files.store.Draft(doc.ID, updated)
	}
	a.runDocCheck()
	a.notice = "已修复锚点链接"
	a.notify()
}

func (a *nativeApp) viewCheckDialog() {
	c := ui.Current()
	ui.Dialog(a.checkOpenSig, func(panel ui.Element) {
		ui.Dynamic(func() {
			_ = a.uiRev.Get()
			p := settingsColors(c.Theme().Dark)
			ui.Row().Style(style.Width(500), style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Text("文档体检").Style(style.FontWeight(style.Bold), style.FontSize(scaledNum(18)), style.Grow(1), style.MinWidth(0))
				if len(a.checkIssues) > 0 {
					ui.Text(fmt.Sprintf("发现 %d 处问题", len(a.checkIssues))).Style(style.FontSize(scaledNum(12)), style.TextColor(p.muted))
				}
				settingsFilled(p, "重新检查").OnClick(func() {
					a.runDocCheck()
				})
			})
			ui.Text("检查当前文档中的缺失图片、失效相对文档链接与无效页内锚点。").Style(style.FontSize(scaledNum(12)), style.TextColor(p.muted), style.Width(500), style.Margin(2, 0, 8, 0))

			ui.ScrollView().Style(style.Width(500), style.MinHeight(120), style.MaxHeight(340), style.Padding(8, 10), style.Radius(10), style.Background(p.fill)).Children(func() {
				if len(a.checkIssues) == 0 {
					ui.Text("一切正常：未发现缺失图片或失效链接。").Style(style.FontSize(scaledNum(13)), style.TextColor(p.muted), style.Padding(16, 4))
					return
				}
				ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
					for i, item := range a.checkIssues {
						issue := item
						badge := "断链"
						switch issue.kind {
						case "image":
							badge = "缺图"
						case "anchor":
							badge = "锚点"
						}
						ui.Row().Key(fmt.Sprintf("issue:%d:%s", i, issue.target)).Style(style.Width(style.Fill), style.Padding(8, 10), style.Gap(8), style.Align(style.Center), style.Radius(8), style.Background(p.paper)).Children(func() {
							ui.Box().Style(style.Padding(2, 6), style.Radius(5), style.Background(p.fillStrong), style.NoShrink(true)).Children(func() {
								ui.Text(badge).Style(style.FontSize(scaledNum(10)), style.FontWeight(600), style.TextColor(p.ink))
							})
							jump := ui.ButtonBase().Style(style.Grow(1), style.MinWidth(0), style.Direction(style.Vertical), style.Align(style.Start), style.Gap(2), style.Cursor(style.CursorPointer)).Label("定位问题：" + issue.target)
							jump.Children(func() {
								ui.Text(issue.target).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(11)), style.TextColor(p.ink), style.SingleLine(true))
								ui.Text(issue.detail).Style(style.FontSize(scaledNum(11)), style.TextColor(p.muted), style.SingleLine(true))
							})
							jump.OnClick(func() {
								if tab := a.active(); tab != nil && tab.editor != nil {
									tab.editor.SetSelection(issue.offset, issue.offset)
								}
								a.checkOpen = false
								a.notify()
							})
							if issue.kind == "anchor" && len(a.checkAnchors) > 0 && !a.reading {
								anchors := append([]headingAnchor(nil), a.checkAnchors...)
								fixBtn := settingsFilled(p, "修复")
								fixBtn.Menu(func(m *ui.Menu) {
									for _, h := range anchors {
										target := h
										m.Item(fmt.Sprintf("%s  (#%s)", target.title, target.slug)).OnClick(func() {
											a.repairBrokenAnchor(issue.target, target.slug)
										})
									}
								})
							}
						})
					}
				})
			})
			ui.Row().Style(style.Width(500), style.Padding(10, 0, 0, 0), style.Justify(style.End)).Children(func() {
				settingsFilled(p, "关闭").OnClick(func() {
					a.checkOpen = false
					a.notify()
				})
			})
		})
	})
}
