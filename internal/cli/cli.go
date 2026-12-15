// Package cli 提供 lmd 的轻量命令行能力，不依赖 MyGo，可在不拉起 GUI 窗口的情况下直接执行。
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"leafmark/internal/assets"
	"leafmark/internal/diagram"
	"leafmark/internal/exporttheme"
	"leafmark/internal/mathlayout"
	"leafmark/internal/richtext"
)

// OutlineItem 表示 CLI 大纲输出中的一条标题记录。
type OutlineItem struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
}

// StatsResult 表示 CLI 统计输出中的文档指标。
type StatsResult struct {
	Words          int `json:"words"`
	Chars          int `json:"chars"`
	Han            int `json:"han"`
	Lines          int `json:"lines"`
	Paragraphs     int `json:"paragraphs"`
	ReadingMinutes int `json:"readingMinutes"`
}

// Run 解析命令行参数；若属于无界面子命令则直接执行并返回 (true, exitCode)；
// 若需要启动桌面窗口，则调用 launch(files) 并返回 (false, 0)。
func Run(args []string, version string, in io.Reader, out, errOut io.Writer, launch func(files []string)) (handled bool, code int) {
	// 过滤 macOS 访达双击启动时注入的 -psn_* 参数。
	clean := make([]string, 0, len(args))
	for _, a := range args {
		if strings.HasPrefix(a, "-psn_") {
			continue
		}
		clean = append(clean, a)
	}
	if len(clean) == 0 {
		if launch != nil {
			launch(nil)
		}
		return false, 0
	}

	switch clean[0] {
	case "help", "--help", "-h":
		fmt.Fprint(out, usageText())
		return true, 0
	case "version", "--version", "-v":
		v := strings.TrimSpace(version)
		if v == "" {
			v = "dev"
		}
		fmt.Fprintf(out, "lmd %s\n", v)
		return true, 0
	case "open":
		files, err := parseOpenArgs(clean[1:])
		if err != nil {
			fmt.Fprintln(errOut, err)
			return true, 2
		}
		if launch != nil {
			launch(files)
		}
		return false, 0
	case "outline":
		return true, runOutline(clean[1:], in, out, errOut)
	case "stats":
		return true, runStats(clean[1:], in, out, errOut)
	case "export":
		return true, runExport(clean[1:], in, out, errOut)
	case "new":
		return true, runNew(clean[1:], in, out, errOut)
	case "append":
		return true, runAppend(clean[1:], in, out, errOut)
	case "--action=new", "--action=open-folder":
		if launch != nil {
			launch([]string{clean[0]})
		}
		return false, 0
	default:
		if strings.HasPrefix(clean[0], "-") {
			fmt.Fprintf(errOut, "未知选项：%s\n\n%s", clean[0], usageText())
			return true, 2
		}
		// 直接传入文件路径（如 lmd notes.md）时启动桌面窗口并打开这些文档。
		if launch != nil {
			launch(resolvePaths(clean))
		}
		return false, 0
	}
}

func usageText() string {
	return `lmd — 轻量原生 Markdown 编辑器与命令行工具

用法：
  lmd [FILE...]                          打开桌面窗口（可选直接打开指定文档）
  lmd open FILE...                       在桌面窗口中打开文档
  lmd outline [--json] FILE|-            提取文档标题大纲
  lmd stats [--json] FILE|-              统计字数、字符、段落与预计阅读时间
  lmd export [选项] FILE|-               离线导出为独立 HTML
  lmd new [--stdin] [--force] FILE       新建 Markdown 文档
  lmd append FILE                        从标准输入追加内容到文档
  lmd --version                          查看版本信息
  lmd --help                             查看帮助

export 选项：
  --theme NAME     导出主题（default/technical/academic/minimal/business/editorial）
  --title TITLE    自定义网页标题（默认取文件名）
  --toc            生成文档目录
  --cover          生成封面页
  -o FILE          输出路径（省略时输出到标准输出）
`
}

func parseOpenArgs(args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, errors.New("用法：lmd open FILE...")
	}
	return resolvePaths(args), nil
}

func resolvePaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if abs, err := filepath.Abs(p); err == nil {
			out = append(out, abs)
		} else {
			out = append(out, p)
		}
	}
	return out
}

func readInput(target string, in io.Reader) (content string, absPath string, err error) {
	if target == "-" {
		raw, rerr := io.ReadAll(in)
		if rerr != nil {
			return "", "", rerr
		}
		return string(raw), "", nil
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", "", err
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return "", "", err
	}
	return string(raw), abs, nil
}

func runOutline(args []string, in io.Reader, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("outline", flag.ContinueOnError)
	fs.SetOutput(errOut)
	asJSON := fs.Bool("json", false, "以 JSON 格式输出")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errOut, "用法：lmd outline [--json] FILE|-")
		return 2
	}
	md, _, err := readInput(fs.Arg(0), in)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	doc := richtext.Parse(md)
	items := []OutlineItem{}
	for _, b := range doc.Blocks() {
		if b.Kind != richtext.Heading {
			continue
		}
		var sb strings.Builder
		for _, r := range b.Runs {
			sb.WriteString(r.Text)
		}
		items = append(items, OutlineItem{Level: b.Level, Text: strings.TrimSpace(sb.String())})
	}
	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(items)
		return 0
	}
	for _, item := range items {
		indent := strings.Repeat("  ", max(0, item.Level-1))
		fmt.Fprintf(out, "%s- %s\n", indent, item.Text)
	}
	return 0
}

func computeStats(md string) StatsResult {
	words, inWord := 0, false
	chars, han := 0, 0
	for _, r := range md {
		chars++
		switch {
		case r < 128:
			isWord := (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
			if isWord && !inWord {
				words++
			}
			inWord = isWord
		case unicode.Is(unicode.Han, r):
			words++
			han++
			inWord = false
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			if !inWord {
				words++
			}
			inWord = true
		case !unicode.IsMark(r):
			inWord = false
		}
	}
	lines := 0
	if md != "" {
		lines = strings.Count(md, "\n") + 1
	}
	paragraphs, inPara := 0, false
	for _, ln := range strings.Split(md, "\n") {
		if strings.TrimSpace(ln) != "" {
			if !inPara {
				paragraphs++
				inPara = true
			}
		} else {
			inPara = false
		}
	}
	return StatsResult{
		Words:          words,
		Chars:          chars,
		Han:            han,
		Lines:          lines,
		Paragraphs:     paragraphs,
		ReadingMinutes: max(1, (words+299)/300),
	}
}

func runStats(args []string, in io.Reader, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	fs.SetOutput(errOut)
	asJSON := fs.Bool("json", false, "以 JSON 格式输出")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errOut, "用法：lmd stats [--json] FILE|-")
		return 2
	}
	md, _, err := readInput(fs.Arg(0), in)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	st := computeStats(md)
	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(st)
		return 0
	}
	fmt.Fprintf(out, "字数：%d\n字符数：%d（汉字 %d）\n段落数：%d\n行数：%d\n预计阅读：%d 分钟\n",
		st.Words, st.Chars, st.Han, st.Paragraphs, st.Lines, st.ReadingMinutes)
	return 0
}

func runExport(args []string, in io.Reader, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	fs.SetOutput(errOut)
	themeName := fs.String("theme", exporttheme.ThemeDefault, "导出主题")
	title := fs.String("title", "", "网页标题")
	showTOC := fs.Bool("toc", false, "生成目录")
	coverPage := fs.Bool("cover", false, "生成封面页")
	outputPath := fs.String("o", "", "输出 HTML 路径")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errOut, "用法：lmd export [--theme NAME] [--toc] [--cover] [-o FILE.html] FILE|-")
		return 2
	}
	src := fs.Arg(0)
	md, absPath, err := readInput(src, in)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	cfg := exporttheme.DefaultConfig()
	cfg.Theme = *themeName
	cfg.ShowTOC = *showTOC
	cfg.CoverPage = *coverPage
	cfg = cfg.Normalized()
	theme := exporttheme.Resolve(cfg, false)

	maxWidth := cfg.ContentWidthPX()
	fontSize := cfg.FontSize
	diagramStyle := diagram.Style{
		Font:       ui.Font{Family: theme.DiagramFont, Size: 16},
		Text:       style.Hex(theme.Ink),
		LabelFill:  style.Hex(theme.Paper),
		NodeFill:   style.Hex(theme.DiagramNodeFill),
		NodeLine:   style.Hex(theme.DiagramNodeLine),
		Edge:       style.Hex(theme.DiagramEdge),
		GroupFill:  style.Hex(theme.DiagramGroupFill),
		GroupLine:  style.Hex(theme.DiagramGroupLine),
		Monochrome: theme.Monochrome,
	}
	renderers := richtext.Renderers{
		InlineMath: func(source string) (string, float32, bool) {
			box, err := mathlayout.Layout(source, fontSize, false)
			if err != nil || box == nil {
				return "", 0, false
			}
			svg, err := box.SVG()
			return svg, box.Descent, err == nil
		},
		DisplayMath: func(source string) (string, bool) {
			box, err := mathlayout.Layout(source, fontSize, true)
			if err != nil || box == nil {
				return "", false
			}
			svg, err := box.SVG()
			return svg, err == nil
		},
		Diagram: func(source string) (string, bool) {
			graph, err := diagram.Parse(source)
			if err != nil || graph == nil {
				return "", false
			}
			svg := graph.Layout(diagramStyle, maxWidth).SVG()
			return svg, svg != ""
		},
	}
	var imgCache map[string]string
	body := richtext.Parse(md).HTMLWithRenderers(func(u string) string {
		low := strings.ToLower(strings.TrimSpace(u))
		if absPath == "" || strings.HasPrefix(low, "data:") || strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
			return ""
		}
		if imgCache == nil {
			imgCache = map[string]string{}
		}
		if cached, ok := imgCache[u]; ok {
			return cached
		}
		uri, err := assets.ReadImage(absPath, u)
		if err != nil {
			imgCache[u] = ""
			return ""
		}
		imgCache[u] = uri
		return uri
	}, renderers)

	docTitle := strings.TrimSpace(*title)
	if docTitle == "" {
		if absPath != "" {
			docTitle = strings.TrimSuffix(filepath.Base(absPath), filepath.Ext(absPath))
		} else {
			docTitle = "Document"
		}
	}
	prepared := exporttheme.PrepareBody(body, docTitle, cfg)
	css := exporttheme.CSSForDocument(theme, cfg, docTitle)
	fullHTML := fmt.Sprintf("<!doctype html>\n<html lang=\"zh-CN\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>%s</title>\n<style>%s</style>\n</head>\n<body>\n<main>\n%s</main>\n</body>\n</html>\n",
		html.EscapeString(docTitle), css, prepared)

	if *outputPath == "" {
		_, _ = io.WriteString(out, fullHTML)
		return 0
	}
	if err := os.WriteFile(*outputPath, []byte(fullHTML), 0o644); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func runNew(args []string, in io.Reader, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("new", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fromStdin := fs.Bool("stdin", false, "从标准输入读取初始内容")
	force := fs.Bool("force", false, "允许覆盖已存在文件")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errOut, "用法：lmd new [--stdin] [--force] FILE")
		return 2
	}
	target := fs.Arg(0)
	if !*force {
		if _, err := os.Stat(target); err == nil {
			fmt.Fprintf(errOut, "文件已存在：%s（使用 --force 覆盖）\n", target)
			return 1
		}
	}
	var content []byte
	if *fromStdin {
		var err error
		content, err = io.ReadAll(in)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	if dir := filepath.Dir(target); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	if err := os.WriteFile(target, content, 0o644); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	fmt.Fprintln(out, target)
	return 0
}

func runAppend(args []string, in io.Reader, out, errOut io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(errOut, "用法：lmd append FILE")
		return 2
	}
	target := args[0]
	raw, err := io.ReadAll(in)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if dir := filepath.Dir(target); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	_, werr := f.Write(raw)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		fmt.Fprintln(errOut, errors.Join(werr, cerr))
		return 1
	}
	fmt.Fprintln(out, target)
	return 0
}
