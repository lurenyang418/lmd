package exporttheme

// DocumentInput 是与具体输出格式解耦的导出输入，供 HTML、PDF 及未来 DOCX/EPUB 导出器复用。
type DocumentInput struct {
	Title    string
	Markdown string
	Config   Config
	Theme    Theme
}

// StyleTokens 把主题与页面配置转换成格式无关的样式令牌（英寸、磅值与十六进制色值），
// 便于未来 DOCX 等非 CSS 导出格式直接映射段落样式、页边距与字号。
type StyleTokens struct {
	ThemeID       string
	ThemeName     string
	PageWidthIn   float64
	PageHeightIn  float64
	Landscape     bool
	MarginHorizIn float64
	MarginVertIn  float64
	BodySizePt    float32
	LineHeight    float32
	Monochrome    bool
	Colors        Theme
}

// Tokens 从主题与页面配置派生格式无关的样式令牌。
func Tokens(t Theme, cfg Config) StyleTokens {
	norm := cfg.Normalized()
	w, h := norm.PageSizeInches()
	return StyleTokens{
		ThemeID:       t.ID,
		ThemeName:     t.Name,
		PageWidthIn:   w,
		PageHeightIn:  h,
		Landscape:     norm.Landscape,
		MarginHorizIn: norm.MarginInches(),
		MarginVertIn:  norm.VerticalMarginInches(),
		BodySizePt:    norm.FontSize * 0.75, // 96 DPI 下 1px = 0.75pt
		LineHeight:    t.LineHeight,
		Monochrome:    t.Monochrome,
		Colors:        t,
	}
}

// Exporter 是面向多格式扩展的统一导出接口（当前实现为 HTML/PDF，预留 DOCX 等格式接入）。
type Exporter interface {
	Format() string
	Extension() string
	Export(in DocumentInput) ([]byte, error)
}
