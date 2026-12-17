package exporttheme

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

var (
	headingTagRe = regexp.MustCompile(`(?is)<h([1-3])([^>]*)>(.*?)</h[1-3]>`)
	htmlTagRe    = regexp.MustCompile(`<[^>]+>`)
	tableBlockRe = regexp.MustCompile(`(?is)<table\b([^>]*)>([\s\S]*?)</table>`)
	firstRowRe   = regexp.MustCompile(`(?is)<tr\b[^>]*>([\s\S]*?)</tr>`)
	cellTagRe    = regexp.MustCompile(`(?is)<t[hd]\b`)
)

type tocEntry struct {
	Level int
	ID    string
	Text  string
}

// PrepareBody 在正文 HTML 上按配置注入宽表打印标记、标题锚点、自动目录（TOC）与独立首页封面。
func PrepareBody(body, docTitle string, cfg Config) string {
	cfg = cfg.Normalized()
	body = annotateWideTables(body)
	if !cfg.ShowTOC && !cfg.CoverPage {
		return body
	}
	var entries []tocEntry
	var firstH1 string
	seq := 0
	rewritten := headingTagRe.ReplaceAllStringFunc(body, func(match string) string {
		sub := headingTagRe.FindStringSubmatch(match)
		if len(sub) != 4 {
			return match
		}
		level := int(sub[1][0] - '0')
		attrs := sub[2]
		inner := sub[3]
		plain := strings.TrimSpace(html.UnescapeString(htmlTagRe.ReplaceAllString(inner, "")))
		if level == 1 && firstH1 == "" && plain != "" {
			firstH1 = plain
		}
		if !cfg.ShowTOC || plain == "" {
			return match
		}
		seq++
		id := fmt.Sprintf("toc-%d", seq)
		entries = append(entries, tocEntry{Level: level, ID: id, Text: plain})
		if strings.Contains(strings.ToLower(attrs), "id=") {
			return match
		}
		return fmt.Sprintf(`<h%d id="%s"%s>%s</h%d>`, level, id, attrs, inner, level)
	})

	var prefix strings.Builder
	if cfg.CoverPage {
		coverTitle := firstH1
		if coverTitle == "" {
			coverTitle = strings.TrimSpace(docTitle)
		}
		if coverTitle == "" {
			coverTitle = "未命名文档"
		}
		prefix.WriteString(`<section class="export-cover">`)
		prefix.WriteString(`<div class="export-cover-title">` + html.EscapeString(coverTitle) + `</div>`)
		if docTitle != "" && docTitle != coverTitle {
			prefix.WriteString(`<div class="export-cover-sub">` + html.EscapeString(docTitle) + `</div>`)
		}
		prefix.WriteString("</section>\n")
	}
	if cfg.ShowTOC && len(entries) > 0 {
		prefix.WriteString("<nav class=\"export-toc\" aria-label=\"目录\">\n<div class=\"export-toc-title\">目录</div>\n<ol>\n")
		for _, e := range entries {
			prefix.WriteString(fmt.Sprintf(`<li class="toc-l%d"><a href="#%s">%s</a></li>`+"\n", e.Level, e.ID, html.EscapeString(e.Text)))
		}
		prefix.WriteString("</ol>\n</nav>\n")
	}
	return prefix.String() + rewritten
}

// annotateWideTables 按首行列数给宽表格标记打印样式类：5-6 列为 table-wide，7 列及以上为 table-dense。
func annotateWideTables(body string) string {
	if !strings.Contains(strings.ToLower(body), "<table") {
		return body
	}
	return tableBlockRe.ReplaceAllStringFunc(body, func(match string) string {
		sub := tableBlockRe.FindStringSubmatch(match)
		if len(sub) != 3 {
			return match
		}
		attrs, inner := sub[1], sub[2]
		row := firstRowRe.FindStringSubmatch(inner)
		if len(row) != 2 {
			return match
		}
		cols := len(cellTagRe.FindAllStringIndex(row[1], -1))
		cls := ""
		switch {
		case cols >= 7:
			cls = "table-dense"
		case cols >= 5:
			cls = "table-wide"
		default:
			return match
		}
		if strings.Contains(strings.ToLower(attrs), "class=") {
			return match
		}
		return fmt.Sprintf(`<table class="%s"%s>%s</table>`, cls, attrs, inner)
	})
}
