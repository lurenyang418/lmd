package exporttheme

import (
	"fmt"
	"strings"
)

// CSS 根据已解析的主题与页面配置生成完整的导出样式表，HTML 与 PDF 共用。
func CSS(t Theme, cfg Config) string {
	return CSSForDocument(t, cfg, "")
}

// CSSForDocument 在 CSS 之上按需写入文档标题页眉与页码页脚的 @page 规则。
func CSSForDocument(t Theme, cfg Config, docTitle string) string {
	cfg = cfg.Normalized()
	scheme := "light"
	if t.Dark {
		scheme = "dark"
	}
	pageRule := pageSizeKeyword(cfg.PageSize)
	if cfg.Landscape {
		pageRule += " landscape"
	}
	maxW := t.MaxWidthPX
	if cfg.Landscape && maxW < 1040 {
		maxW = 1040
	}

	var b strings.Builder
	fmt.Fprintf(&b, ":root { color-scheme: %s; --paper: %s; --ink: %s; --heading: %s; --muted: %s; --accent: %s; --surface: %s; --code-surface: %s; --callout: %s; --border: %s; --rule: %s; --bullet: %s; --mark: %s; }\n",
		scheme, t.Paper, t.Ink, t.Heading, t.Muted, t.Accent, t.Surface, t.CodeSurface, t.Callout, t.Border, t.Rule, t.Bullet, t.Mark)
	writePageRules(&b, t, cfg, pageRule, docTitle)
	fmt.Fprintf(&b, `* { box-sizing: border-box; }
body { margin: 0; background: var(--paper); color: var(--ink); font: %.0fpx/%.2f %s; }
main { max-width: %dpx; margin: 0 auto; padding: 48px 40px 80px; }
h1, h2, h3, h4, h5, h6 { color: var(--heading); font-family: %s; font-weight: %d; line-height: 1.35; margin: 1.4em 0 .6em; }
h1 { font-size: %.2fem; margin-top: 0; }
h2 { font-size: %.2fem; }
h3 { font-size: %.2fem; }
p, ul, ol, blockquote, pre, table, .callout { margin: 0 0 %.2fem; }
a { color: var(--accent); }
ul, ol { padding-left: 1.4em; }
li > ul, li > ol { margin-bottom: 0; }
ul > li::marker { color: var(--bullet); }
li + li { margin-top: calc(4em / 15); }
li.task { list-style: none; margin-left: -1.4em; }
blockquote { margin-left: 0; padding: 10px 16px; border-left: 3px solid var(--rule); border-radius: 10px; background: var(--surface); color: var(--muted); }
blockquote p { margin: 0; }
.callout { padding: 12px 16px; border-radius: 10px; background: var(--callout); font: .85em/1.5 %s; }
.callout p { margin: 0; }
.callout-title { font-weight: 600; }
code, kbd { font: .85em %s; background: var(--surface); border-radius: 3px; padding: 1px 4px; }
pre { padding: 14px 18px; border-radius: 10px; background: var(--code-surface); overflow-x: auto; }
pre code { background: none; padding: 0; font-size: .88em; line-height: 1.7; }
mark { background: var(--mark); color: inherit; border-radius: 2px; }
.math { font-style: italic; }
table { width: 100%%; border-collapse: separate; border-spacing: 0; }
th, td { padding: 7px 11px; border-bottom: 1px solid var(--border); text-align: left; }
th { background: var(--surface); font-weight: 600; border-bottom: 0; }
th:first-child { border-radius: 10px 0 0 10px; }
th:last-child { border-radius: 0 10px 10px 0; }
th:only-child { border-radius: 10px; }
tbody tr:last-child > * { border-bottom: 0; }
hr { border: 0; border-top: 1px solid var(--border); margin: 2em 0; }
img { max-width: 100%%; }
.math svg { vertical-align: middle; }
.math-display { margin: 0 0 %.2fem; text-align: center; }
.math-display svg { max-width: 100%%; height: auto; }
.diagram { margin: 0 0 %.2fem; text-align: center; }
.diagram svg { max-width: 100%%; height: auto; }
.footnotes { margin-top: 2.6em; padding-top: 1em; border-top: 1px solid var(--border); color: var(--muted); font-size: .92em; }
.footnotes ol { padding-left: 1.4em; }
.footnote-back { margin-left: .4em; text-decoration: none; }
.export-cover { min-height: 60vh; display: flex; flex-direction: column; justify-content: center; align-items: center; text-align: center; padding: 64px 24px; margin-bottom: 2.4em; border-bottom: 1px solid var(--border); }
.export-cover-title { color: var(--heading); font-family: var(--heading-font, inherit); font-size: 2.25em; font-weight: 600; line-height: 1.25; }
.export-cover-sub { margin-top: 1em; color: var(--muted); font-size: 1em; }
.export-toc { margin: 0 0 2em; padding: 16px 20px; border-radius: 10px; background: var(--surface); }
.export-toc-title { font-size: .9em; font-weight: 600; color: var(--muted); margin-bottom: .7em; letter-spacing: .06em; }
.export-toc ol { list-style: none; margin: 0; padding: 0; }
.export-toc li { margin: .3em 0; }
.export-toc li.toc-l2 { padding-left: 1.2em; }
.export-toc li.toc-l3 { padding-left: 2.4em; font-size: .94em; }
.export-toc a { text-decoration: none; color: var(--ink); }
.export-toc a:hover { color: var(--accent); text-decoration: underline; }
`,
		cfg.FontSize, t.LineHeight, t.BodyFont,
		maxW,
		t.HeadingFont, t.HeadingWeight,
		t.H1Scale, t.H2Scale, t.H3Scale,
		t.ParagraphGapEm,
		t.DiagramFont,
		t.CodeFont,
		t.ParagraphGapEm,
		t.ParagraphGapEm,
	)

	if t.ID == ThemeTechnical {
		b.WriteString(`h1 { padding-bottom: .3em; border-bottom: 1px solid var(--border); }
h2 { padding-bottom: .25em; border-bottom: 1px solid var(--border); }
pre { border: 1px solid var(--border); }
table { border-collapse: collapse; }
th, td { border: 1px solid var(--border); }
th:first-child, th:last-child, th:only-child { border-radius: 0; }
`)
	}
	if t.ID == ThemeAcademic {
		b.WriteString(`h1 { text-align: center; margin-bottom: 1em; }
table { border-collapse: collapse; border-top: 2px solid var(--ink); border-bottom: 2px solid var(--ink); }
th { background: none; border-bottom: 1px solid var(--ink); }
td { border-bottom: 1px solid var(--border); }
th:first-child, th:last-child, th:only-child { border-radius: 0; }
`)
	}
	if t.ID == ThemeBusiness {
		b.WriteString(`h1 { padding-bottom: .35em; border-bottom: 2px solid var(--accent); }
h2 { color: var(--heading); padding-left: 10px; border-left: 3px solid var(--accent); }
pre { border: 1px solid var(--border); }
table { border-collapse: collapse; }
th { background: #e2e8f0; color: var(--heading); border: 1px solid var(--border); }
td { border: 1px solid var(--border); }
th:first-child, th:last-child, th:only-child { border-radius: 0; }
`)
	}
	if t.ID == ThemeEditorial {
		b.WriteString(`h1 { letter-spacing: -.02em; margin-bottom: .75em; }
blockquote { background: none; border-radius: 0; border-left-width: 2px; padding: 4px 18px; font-style: italic; }
hr { width: 32%; margin: 2.6em auto; }
`)
	}
	if t.MinimalPrint {
		b.WriteString(`blockquote { background: none; border-radius: 0; padding: 4px 14px; }
.callout { background: none; border: 1px solid var(--border); border-radius: 4px; }
.export-toc { background: none; border: 1px solid var(--border); border-radius: 4px; }
code, kbd { background: none; border: 1px solid var(--border); }
pre { background: none; border: 1px solid var(--border); border-radius: 4px; }
table { border-collapse: collapse; }
th { background: none; border-top: 1.5px solid var(--ink); border-bottom: 1.5px solid var(--ink); }
td { border-bottom: 1px solid var(--border); }
th:first-child, th:last-child, th:only-child { border-radius: 0; }
a { text-decoration: underline; }
`)
	}

	b.WriteString("@media print { html, body { background: var(--paper); -webkit-print-color-adjust: exact; print-color-adjust: exact; } main { max-width: none; padding: 0; } pre, table, blockquote, .callout, img, .diagram, .math-display, .export-toc { break-inside: avoid; } h1, h2, h3 { break-after: avoid; } .export-cover { min-height: 82vh; border-bottom: 0; break-after: page; } }\n")
	return b.String()
}

func pageSizeKeyword(pageSize string) string {
	switch pageSize {
	case PageA5:
		return "A5"
	case PageLetter:
		return "letter"
	default:
		return "A4"
	}
}

func writePageRules(b *strings.Builder, t Theme, cfg Config, pageRule, docTitle string) {
	if !cfg.ShowHeader && !cfg.ShowFooter {
		fmt.Fprintf(b, "@page { size: %s; }\n", pageRule)
		return
	}
	b.WriteString("@page { size: " + pageRule + ";")
	if cfg.ShowHeader {
		headerText := strings.TrimSpace(docTitle)
		if headerText == "" {
			headerText = "lmd"
		}
		fmt.Fprintf(b, ` @top-left { content: "%s"; font: 9pt %s; color: %s; }`, escapeCSSString(headerText), t.BodyFont, t.Muted)
	}
	if cfg.ShowFooter {
		fmt.Fprintf(b, ` @bottom-center { content: counter(page) " / " counter(pages); font: 9pt %s; color: %s; }`, t.BodyFont, t.Muted)
	}
	b.WriteString(" }\n")
	if cfg.HideFirstHeaderFooter {
		b.WriteString("@page :first {")
		if cfg.ShowHeader {
			b.WriteString(" @top-left { content: none; }")
		}
		if cfg.ShowFooter {
			b.WriteString(" @bottom-center { content: none; }")
		}
		b.WriteString(" }\n")
	}
}

func escapeCSSString(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n', '\r', '\f':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
