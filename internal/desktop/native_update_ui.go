package desktop

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/richtext"
)

// releaseNoteBlock 缓存更新日志解析后的块、纯文本和标题版本号判定，避免动画帧重复解析 Markdown。
type releaseNoteBlock struct {
	block     richtext.Block
	text      string
	isVersion bool
}

var releaseNotesCache struct {
	mu       sync.Mutex
	ready    bool
	markdown string
	blocks   []releaseNoteBlock
}

// parseReleaseNoteBlocks 允许测试统计 Markdown 解析次数，正式运行调用 richtext.Parse。
var parseReleaseNoteBlocks = func(markdown string) []richtext.Block {
	return richtext.Parse(markdown).Blocks()
}

func cachedReleaseNoteBlocks(markdown string) []releaseNoteBlock {
	releaseNotesCache.mu.Lock()
	defer releaseNotesCache.mu.Unlock()
	if releaseNotesCache.ready && releaseNotesCache.markdown == markdown {
		return releaseNotesCache.blocks
	}
	parsed := parseReleaseNoteBlocks(markdown)
	items := make([]releaseNoteBlock, len(parsed))
	for i, b := range parsed {
		var sb strings.Builder
		for _, r := range b.Runs {
			sb.WriteString(r.Text)
		}
		text := sb.String()
		isVersion := false
		if b.Kind == richtext.Heading {
			_, isVersion = parseVersion(text)
		}
		items[i] = releaseNoteBlock{
			block:     b,
			text:      text,
			isVersion: isVersion,
		}
	}
	releaseNotesCache.ready = true
	releaseNotesCache.markdown = markdown
	releaseNotesCache.blocks = items
	return items
}

// viewReleaseNotes 把 Markdown 写成的更新日志排成小标题、段落与列表，不露出标记符号。
func viewReleaseNotes(markdown string, muted style.Color) {
	items := cachedReleaseNoteBlocks(markdown)
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		for i, item := range items {
			b, text := item.block, item.text
			switch b.Kind {
			case richtext.Heading:
				top := float32(10)
				if i == 0 {
					top = 0
				}
				// 跨版本升级时日志按版本分节，版本号标题比分类标题醒目一级。
				if item.isVersion {
					if i > 0 {
						top = 18
					}
					ui.Text(text).Style(style.FontSize(scaledNum(16)), style.FontWeight(700), style.LineHeight(1.5), style.Margin(top, 0, 0, 0))
					break
				}
				ui.Text(text).Style(style.FontSize(scaledNum(14)), style.FontWeight(600), style.LineHeight(1.5), style.Margin(top, 0, 0, 0))
			case richtext.List, richtext.Task:
				marker := "•"
				if b.Ordered {
					marker = strconv.Itoa(max(1, b.Start)) + "."
				}
				ui.Row().Key("note:"+strconv.Itoa(i)).Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(8), style.Padding(0, 0, 0, float32(6+max(b.Level-1, 0)*16))).Children(func() {
					ui.Text(marker).Style(style.FontSize(scaledNum(13)), style.LineHeight(1.8), style.TextColor(muted), style.NoShrink(true))
					ui.Text(text).Style(style.FontSize(scaledNum(13)), style.LineHeight(1.8), style.Grow(1), style.MinWidth(0))
				})
			case richtext.Code:
				ui.Text(strings.TrimRight(b.Code, "\n")).Style(style.Font(sourceFontFamily), style.FontSize(scaledNum(12)), style.LineHeight(1.7))
			case richtext.Horizontal, richtext.Image:
			case richtext.Raw:
				ui.Text(strings.TrimSpace(b.Raw)).Style(style.FontSize(scaledNum(13)), style.LineHeight(1.8))
			default:
				if text != "" {
					ui.Text(text).Style(style.FontSize(scaledNum(13)), style.LineHeight(1.8))
				}
			}
		}
	})
}

// drawScrollFade 在可滚动卡片的上下边缘叠加同底色渐变遮罩，避免文字半行硬切并提示可继续滚动；
// 右侧留出滚动条区域，避免遮暗滚动条滑块。
func drawScrollFade(painter *ui.Painter, r ui.Rect, radius float32, bg style.Color, scrollY, scrollMaxY, rightInset float32) {
	w := r.W - rightInset
	if w <= 0 || r.H <= 0 {
		return
	}
	showTop := scrollY > 1
	showBottom := scrollMaxY > 1 && scrollY < scrollMaxY-1
	if !showTop && !showBottom {
		return
	}
	clear := bg.Alpha(0)
	painter.Clip(r, radius, func() {
		if showTop {
			h := min(float32(24), r.H/3)
			painter.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: w, H: h}, ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: bg, At: 0},
					{Color: bg, At: 0.2},
					{Color: clear, At: 1},
				},
			}, 0)
		}
		if showBottom {
			h := min(float32(36), r.H/3)
			painter.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H - h, W: w, H: h}, ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: clear, At: 0},
					{Color: bg, At: 0.8},
					{Color: bg, At: 1},
				},
			}, 0)
		}
	})
}

// updateProgress 返回更新窗口的提示文字与进度（0–1）。shown 为 false 时不画进度条，
// fraction 为负表示还不知道总大小。
func (a *nativeApp) updateProgress(installed bool) (hint string, fraction float64, shown bool) {
	switch {
	case installed:
		return "更新已安装，重启应用即可使用新版本。", 1, true
	case a.updateError != "":
		return a.updateError, 0, false
	case !a.updateDownloading:
		return "安装完成后可重启应用以使用新版本，重启前会检查未保存的文档。", 0, false
	case a.updateTotal <= 0 && a.updateDownloaded <= 0:
		return "正在连接下载，请稍候…", -1, true
	case a.updateTotal <= 0:
		return "正在下载更新，请稍候…", -1, true
	case a.updateDownloaded >= a.updateTotal:
		// 下载结束不代表安装成功：保留满格进度，等待签名校验与替换完成。
		return "下载完成，正在校验并安装更新…", 1, true
	}
	fraction = float64(a.updateDownloaded) / float64(a.updateTotal)
	return fmt.Sprintf("正在下载更新… %d%%", int(fraction*100)), fraction, true
}

// viewUpdateDialog 展示新版本的更新日志；确认后下载安装并显示进度，装好后可直接重启。
// 它挂在主视图上，书写界面和设置页里都能弹出。
func (a *nativeApp) viewUpdateDialog() {
	c := ui.Current()
	ui.Dialog(a.updateOpenSig, func(panel ui.Element) {
		if a.updates == nil {
			return
		}
		status := a.updates.Status()
		version := status.Version
		if version == "" {
			version = "开发版"
		}
		ui.Text("发现新版本 "+status.Available).Style(style.FontWeight(style.Bold), style.FontSize(scaledNum(18)))
		ui.Text("当前版本："+version).Style(style.FontSize(scaledNum(12)), style.TextColor(style.Palette.TextMuted))
		ui.Text("更新日志").Style(style.FontSize(scaledNum(13)), style.FontWeight(600))
		var notesBg style.Color
		var notesScrollY, notesScrollMaxY float32
		var notesBox ui.Element
		notesBox = ui.ScrollView().
			Style(
				style.Width(500),
				style.MinHeight(0),
				style.MaxHeight(320),
				style.Padding(16, 20, 22, 16),
				style.Radius(8),
				style.Background(func() style.Color { return settingsColors(c.Theme().Dark).fillStrong }),
			).
			TrackScroll(a.updateNotesScroll).KeepScrollbars(true).
			DrawOver(func(painter *ui.Painter, r ui.Rect) {
				drawScrollFade(painter, r, 8, notesBg, notesScrollY, notesScrollMaxY, 14)
			}).
			Ref(&notesBox)
		notesBox.Children(func() {
			ui.Dynamic(func() {
				_ = a.uiRev.Get()
				curNotes := a.updates.Status().Notes
				if curNotes == "" {
					curNotes = "此版本未提供更新日志。"
				}
				viewReleaseNotes(curNotes, settingsColors(c.Theme().Dark).muted)
			})
		})
		ui.Effect(func() {
			notesBg = settingsColors(c.Theme().Dark).fillStrong
			if a.updateNotesScroll != nil {
				notesScrollY = a.updateNotesScroll.Y()
				notesScrollMaxY = a.updateNotesScroll.MaxY()
			}
			if notesBox.Valid() {
				notesBox.Repaint()
			}
		})
		ui.Dynamic(func() {
			_ = a.uiRev.Get()
			curP := settingsColors(c.Theme().Dark)
			curStatus := a.updates.Status()
			hint, fraction, shown := a.updateProgress(curStatus.Installed)
			ui.Text(hint).Style(style.FontSize(scaledNum(12)), style.LineHeight(1.6), style.TextColor(curP.muted), style.Width(500))
			if shown {
				accent := curP.accent
				track := curP.fillStrong
				frac := fraction
				ui.Box().Style(style.Width(500), style.Height(6), style.NoShrink(true)).Label("更新下载进度").Draw(func(painter *ui.Painter, r ui.Rect) {
					painter.Fill(r, track, 3)
					bar := ui.Rect{X: r.X, Y: r.Y, W: r.W * float32(frac), H: r.H}
					if frac < 0 {
						phase := float32(painter.Now().UnixMilli()%1400) / 1400
						bar.W = r.W * .3
						bar.X = r.X + (r.W-bar.W)*phase
						painter.RepaintAfter(40 * time.Millisecond)
					}
					if bar.W > 0 {
						painter.Fill(bar, accent, 3)
					}
				})
			}
			ui.Row().Style(style.Width(500), style.NoShrink(true), style.Gap(8), style.Justify(style.End)).Children(func() {
				later := "取消"
				if curStatus.Installed {
					later = "稍后"
				}
				ui.Button(later).Style(style.BorderWidth(0), style.BorderColor(style.Transparent), style.Cursor(style.CursorPointer)).OnClick(func() {
					a.dismissUpdate()
				})
				if curStatus.Installed {
					ui.PrimaryButton("重启应用").Style(style.Cursor(style.CursorPointer)).OnClick(func() {
						if err := a.updates.Restart(); err != nil {
							a.updateError = err.Error()
							a.notify()
						}
					})
				} else {
					attrs := []style.Attr{}
					if !a.updateDownloading {
						attrs = append(attrs, style.Cursor(style.CursorPointer))
					}
					upgrade := ui.PrimaryButton("确定升级").Disabled(a.updateDownloading).Style(attrs...)
					upgrade.OnClick(func() {
						a.installUpdate()
					})
				}
			})
		})
	})
}
