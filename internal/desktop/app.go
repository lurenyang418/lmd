package desktop

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/documents"
	// 注册中文目录，让 MyGo 的菜单、控件和系统面板使用简体中文。
	_ "leafmark/internal/locales"
)

// skipSystemIntegration 在原生验证期间置为 true，避免验证进程抢占单实例锁或改动用户的系统最近文档与任务栏列表。
var skipSystemIntegration bool

const welcome = "# Make room for a thought.\n\nA quiet afternoon. A simple document.\nLet your words keep pace with your mind.\n\n> Writing turns a passing thought into something clear.\n\n## Start with something small\n\nOpen a Markdown file and pick up where you left off. Headings, lists and quotes take shape as you type, right here in your document.\n\nMake space for **what matters**.\n\n### Three things for today\n\n- [ ] Capture a sudden idea\n- [ ] Write the first paragraph\n- [x] Leave a thought for tomorrow\n\n```javascript\nconst thought = 'Start here';\nwrite(thought);\n```\n\n## 写下一点想法\n\n中文、English 和 emoji 🌿 都可以在这里书写。选中一段文字，试试加粗或撤销。\n"

// Run 装配原生桌面窗口并运行应用。文档服务仍复用 Files、Workspace 与 Assets，
// 窗口内容由 MyGo 自己绘制，不再绑定网页，也不经 Page 或 Eval 读写编辑器。
func Run() {
	RunWithFiles(nil)
}

// RunWithFiles 启动原生桌面窗口，并在就绪后打开命令行传入的文档路径。
func RunWithFiles(initialPaths []string) {
	workspace := NewWorkspace()
	files := &Files{store: documents.NewStore("A small thought.md", welcome), workspace: workspace}
	prepareVerification(files)
	if !skipSystemIntegration && !mygo.App.RequestSingleInstanceLock() {
		return
	}
	updates := &Updates{}
	assets := NewAssets(files)
	app := newNativeApp(files, workspace, assets, updates)
	handleLaunchArgs(app, initialPaths, "")
	// 启动前注册，才能收到双击或“打开方式”启动应用时带来的文档或文件夹。
	// 窗口尚未创建时只排队，创建后由主线程打开。
	mygo.App.OnOpenFile(func(path string) {
		handleLaunchArgs(app, []string{path}, "")
	})
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		handleLaunchArgs(app, args, workingDir)
		app.focusMainWindow()
	})
	mygo.App.OnActivate(func(_ bool) {
		app.focusMainWindow()
	})
	mygo.App.WhenReady(func() {
		if err := registerNativeFonts(); err != nil {
			log.Printf("加载原生字体失败：%v", err)
		}
		opts := mygo.WindowOptions{
			Title: "lmd", Width: 1200, Height: 900,
			MinWidth: 760, MinHeight: 560, StateKey: "main",
			TitleBarStyle: mygo.TitleBarHiddenInset, TitleBarHeight: nativeTitleBarHeight,
			BackgroundColor: "light-dark(" + nativeLightPaper + ", " + nativeDarkPaper + ")",
			Vibrancy:        mygo.VibrancySidebar, AutoHideMenuBar: true,
			Content: ui.View(app.View),
		}
		if runtime.GOOS == "darwin" {
			// 按钮直径 12，顶边 20 让中心落在标题栏中线 26 上。
			opts.TrafficLightPosition = &mygo.Point{X: 20, Y: 20}
		}
		win := mygo.NewWindow(opts)
		app.attach(win)
		if runtime.GOOS == "darwin" {
			mygo.App.SetMenu(nativeApplicationMenu(app))
			if !skipSystemIntegration {
				mygo.App.Dock.SetMenu(nativeDockMenu(app))
			}
		}
		if runtime.GOOS == "windows" && !skipSystemIntegration {
			if err := mygo.App.JumpList.SetTasks(windowsJumpListTasks()); err != nil {
				log.Printf("注册 Windows 任务栏跳转列表失败：%v", err)
			}
		}
		win.OnFileDrop(func(e *mygo.FileDropEvent) {
			app.handleFileDrop(e.Paths)
		})
		startNativeVerification(win, app)
		updates.restartFn = installNativeCloseHandler(win, app)
		app.watchUpdates()
		updates.start()
		app.boot()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func windowsJumpListTasks() []mygo.JumpListTask {
	return []mygo.JumpListTask{
		{
			Title:       "新建文档",
			Description: "在 lmd 中新建一篇空白 Markdown 文档",
			Args:        []string{"--action=new"},
		},
		{
			Title:       "打开文件夹…",
			Description: "在 lmd 中打开文件夹作为工作区",
			Args:        []string{"--action=open-folder"},
		},
	}
}

// handleLaunchArgs 解析启动参数或第二实例转发的参数：识别动作标志、文件夹与文档路径。
func handleLaunchArgs(app *nativeApp, args []string, workingDir string) {
	if app == nil || len(args) == 0 {
		return
	}
	var files []string
	for i, raw := range args {
		arg := strings.TrimSpace(raw)
		if arg == "" || strings.HasPrefix(arg, "-psn_") {
			continue
		}
		if i == 0 && arg == "open" {
			continue
		}
		switch arg {
		case "--action=new":
			app.enqueueAction("new")
			continue
		case "--action=open-folder":
			app.enqueueAction("folder")
			continue
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		p := arg
		if !filepath.IsAbs(p) && workingDir != "" {
			p = filepath.Join(workingDir, p)
		}
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			app.enqueueOpenFolder(p)
		} else {
			files = append(files, p)
		}
	}
	if len(files) > 0 {
		app.enqueueOpen(files)
	}
}
