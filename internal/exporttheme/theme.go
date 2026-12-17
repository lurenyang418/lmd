// Package exporttheme 定义独立的文档导出主题与页面排版配置。
// 该包不依赖 MyGo 或界面状态，供 HTML、PDF 及未来其他导出格式共用。
package exporttheme

import "math"

const (
	ThemeDefault   = "default"
	ThemeFollow    = "follow"
	ThemeTechnical = "technical"
	ThemeAcademic  = "academic"
	ThemeMinimal   = "minimal"
	ThemeBusiness  = "business"
	ThemeEditorial = "editorial"

	PageA4     = "a4"
	PageA5     = "a5"
	PageLetter = "letter"

	MarginCompact  = "compact"
	MarginStandard = "standard"
	MarginWide     = "wide"

	MinFontSize     float32 = 12
	MaxFontSize     float32 = 20
	DefaultFontSize float32 = 16
)

// Config 是持久化保存的导出偏好。字段均为值类型，保持 Go 可比较（comparable）约束。
type Config struct {
	Theme                 string  `json:"theme"`
	PageSize              string  `json:"pageSize"`
	Landscape             bool    `json:"landscape"`
	Margin                string  `json:"margin"`
	FontSize              float32 `json:"fontSize"`
	ShowHeader            bool    `json:"showHeader"`
	ShowFooter            bool    `json:"showFooter"`
	HideFirstHeaderFooter bool    `json:"hideFirstHeaderFooter"`
	ShowTOC               bool    `json:"showTOC"`
	CoverPage             bool    `json:"coverPage"`
}

// DefaultConfig 返回默认导出配置：默认暖纸主题、A4 纵向、标准边距、16px 字号。
func DefaultConfig() Config {
	return Config{
		Theme:     ThemeDefault,
		PageSize:  PageA4,
		Landscape: false,
		Margin:    MarginStandard,
		FontSize:  DefaultFontSize,
	}
}

// Normalized 逐字段校验导出配置，非法或缺失值回落默认。
func (c Config) Normalized() Config {
	out := DefaultConfig()
	switch c.Theme {
	case ThemeDefault, ThemeFollow, ThemeTechnical, ThemeAcademic, ThemeMinimal, ThemeBusiness, ThemeEditorial:
		out.Theme = c.Theme
	default:
		if IsValidCustomThemeID(c.Theme) {
			out.Theme = c.Theme
		}
	}
	switch c.PageSize {
	case PageA4, PageA5, PageLetter:
		out.PageSize = c.PageSize
	}
	out.Landscape = c.Landscape
	switch c.Margin {
	case MarginCompact, MarginStandard, MarginWide:
		out.Margin = c.Margin
	}
	if c.FontSize >= MinFontSize && c.FontSize <= MaxFontSize {
		out.FontSize = float32(int(c.FontSize + 0.5))
	}
	out.ShowHeader = c.ShowHeader
	out.ShowFooter = c.ShowFooter
	out.HideFirstHeaderFooter = c.HideFirstHeaderFooter
	out.ShowTOC = c.ShowTOC
	out.CoverPage = c.CoverPage
	return out
}

// PageSizeInches 返回纵向纸张的宽高（英寸），与 mygo.PageSize 单位一致。
func (c Config) PageSizeInches() (width, height float64) {
	switch c.Normalized().PageSize {
	case PageA5:
		return 5.83, 8.27
	case PageLetter:
		return 8.5, 11.0
	default:
		return 8.27, 11.69
	}
}

// MarginInches 返回四周边距（英寸），与 mygo.Margins 单位一致。
// 启用页眉或页脚时，上下边距至少保留 0.6 英寸，避免与正文重叠。
func (c Config) MarginInches() float64 {
	switch c.Normalized().Margin {
	case MarginCompact:
		return 0.4
	case MarginWide:
		return 0.9
	default:
		return 0.6
	}
}

// VerticalMarginInches 返回打印上下边距（英寸），开启页眉/页脚时保证最小留白。
func (c Config) VerticalMarginInches() float64 {
	cfg := c.Normalized()
	m := cfg.MarginInches()
	if (cfg.ShowHeader || cfg.ShowFooter) && m < 0.6 {
		return 0.6
	}
	return m
}

// WindowSizePX 返回 96 DPI 下与纸张方向匹配的隐藏打印窗口像素尺寸。
func (c Config) WindowSizePX() (width, height int) {
	cfg := c.Normalized()
	wIn, hIn := cfg.PageSizeInches()
	if cfg.Landscape {
		wIn, hIn = hIn, wIn
	}
	return int(math.Round(wIn * 96)), int(math.Round(hIn * 96))
}

// PrintContentInches 返回按纸张方向与页边距扣除后的单页可用内容宽高（英寸）。
func (c Config) PrintContentInches() (width, height float64) {
	cfg := c.Normalized()
	wIn, hIn := cfg.PageSizeInches()
	if cfg.Landscape {
		wIn, hIn = hIn, wIn
	}
	width = wIn - 2*cfg.MarginInches()
	height = hIn - 2*cfg.VerticalMarginInches()
	return max(width, 2), max(height, 2)
}

// ContentWidthPX 返回扣除页边距后的可用正文宽度（像素），供 Mermaid 布局限宽使用。
func (c Config) ContentWidthPX() float32 {
	cfg := c.Normalized()
	wIn, hIn := cfg.PageSizeInches()
	if cfg.Landscape {
		wIn = hIn
	}
	usable := (wIn - 2*cfg.MarginInches()) * 96
	if usable < 320 {
		usable = 320
	}
	return float32(math.Round(usable))
}

// Theme 描述一套已解析的导出排版主题，所有颜色采用 CSS 十六进制格式。
type Theme struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	Dark         bool   `json:"dark,omitempty"`
	Monochrome   bool   `json:"monochrome,omitempty"`   // 为真时 Mermaid 图表使用灰度高对比色板，适合黑白打印
	MinimalPrint bool   `json:"minimalPrint,omitempty"` // 为真时减少底色填充，以细线区分代码块、引用和表头，节省耗材

	// 排版参数
	BodyFont       string  `json:"bodyFont,omitempty"`
	HeadingFont    string  `json:"headingFont,omitempty"`
	CodeFont       string  `json:"codeFont,omitempty"`
	LineHeight     float32 `json:"lineHeight,omitempty"`
	HeadingWeight  int     `json:"headingWeight,omitempty"`
	H1Scale        float32 `json:"h1Scale,omitempty"`
	H2Scale        float32 `json:"h2Scale,omitempty"`
	H3Scale        float32 `json:"h3Scale,omitempty"`
	ParagraphGapEm float32 `json:"paragraphGapEm,omitempty"`
	MaxWidthPX     int     `json:"maxWidthPX,omitempty"`

	// 文档语义配色
	Paper       string `json:"paper"`
	Ink         string `json:"ink"`
	Heading     string `json:"heading,omitempty"`
	Muted       string `json:"muted,omitempty"`
	Accent      string `json:"accent,omitempty"`
	Surface     string `json:"surface,omitempty"`
	CodeSurface string `json:"codeSurface,omitempty"`
	Callout     string `json:"callout,omitempty"`
	Border      string `json:"border,omitempty"`
	Rule        string `json:"rule,omitempty"`
	Bullet      string `json:"bullet,omitempty"`
	Mark        string `json:"mark,omitempty"`

	// Mermaid 图表配色
	DiagramFont      string `json:"diagramFont,omitempty"`
	DiagramNodeFill  string `json:"diagramNodeFill,omitempty"`
	DiagramNodeLine  string `json:"diagramNodeLine,omitempty"`
	DiagramEdge      string `json:"diagramEdge,omitempty"`
	DiagramGroupFill string `json:"diagramGroupFill,omitempty"`
	DiagramGroupLine string `json:"diagramGroupLine,omitempty"`
}

// PresetInfo 提供界面展示用的主题元信息。
type PresetInfo struct {
	ID          string
	Name        string
	Description string
}
