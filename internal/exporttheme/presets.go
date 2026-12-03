package exporttheme

const (
	fontSerifCJK = `"Newsreader", "Songti SC", "STSong", "Noto Serif CJK SC", "Source Han Serif SC", "SimSun", Georgia, serif`
	fontSansCJK  = `-apple-system, BlinkMacSystemFont, "Inter", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK SC", "Segoe UI", sans-serif`
	fontMono     = `"Geist Mono", "SFMono-Regular", Menlo, Consolas, "Liberation Mono", monospace`
)

// Presets 按界面展示顺序返回全部内置导出主题。
func Presets() []PresetInfo {
	return []PresetInfo{
		{ID: ThemeDefault, Name: "默认暖纸", Description: "延续暖纸排版，不受编辑器深色模式影响"},
		{ID: ThemeFollow, Name: "跟随应用", Description: "与当前编辑器浅色或深色主题保持一致"},
		{ID: ThemeTechnical, Name: "技术文档", Description: "无衬线清晰层级，强化代码块与表格结构"},
		{ID: ThemeAcademic, Name: "学术出版", Description: "衬线正文与紧凑行距，适合报告与长文阅读"},
		{ID: ThemeBusiness, Name: "商务报告", Description: "沉稳蓝灰风格，突出章节层级与数据表格"},
		{ID: ThemeEditorial, Name: "杂志随笔", Description: "宽舒留白与优雅衬线，适合专栏与深度长文"},
		{ID: ThemeMinimal, Name: "极简打印", Description: "黑白高对比、去装饰底色，节省打印耗材"},
	}
}

// PresetName 返回主题的中文名称，未知 ID 时返回默认主题名。
func PresetName(id string) string {
	for _, p := range Presets() {
		if p.ID == id {
			return p.Name
		}
	}
	return "默认暖纸"
}

// Resolve 根据导出配置与应用当前是否深色，解析出最终生效的主题。
// 仅当主题为 ThemeFollow 时才参考 appDark；其他主题完全独立于编辑器明暗模式。
func Resolve(cfg Config, appDark bool) Theme {
	switch cfg.Normalized().Theme {
	case ThemeFollow:
		if appDark {
			return leafmarkDarkTheme()
		}
		return leafmarkLightTheme()
	case ThemeTechnical:
		return technicalTheme()
	case ThemeAcademic:
		return academicTheme()
	case ThemeBusiness:
		return businessTheme()
	case ThemeEditorial:
		return editorialTheme()
	case ThemeMinimal:
		return minimalTheme()
	default:
		return leafmarkLightTheme()
	}
}

func leafmarkLightTheme() Theme {
	return Theme{
		ID:               ThemeDefault,
		Name:             "默认暖纸",
		Description:      "暖纸色背景与温和墨色，适合日常阅读与分享",
		BodyFont:         fontSerifCJK,
		HeadingFont:      fontSerifCJK,
		CodeFont:         fontMono,
		LineHeight:       1.6,
		HeadingWeight:    500,
		H1Scale:          1.89,
		H2Scale:          1.28,
		H3Scale:          1.06,
		ParagraphGapEm:   1.3,
		MaxWidthPX:       856,
		Paper:            "#faf9f5",
		Ink:              "#47423c",
		Heading:          "#47423c",
		Muted:            "#797168",
		Accent:           "#bd7858",
		Surface:          "#f1eee6",
		CodeSurface:      "#f2efe8",
		Callout:          "#efe8dc",
		Border:           "#e8e1d7",
		Rule:             "#cfc6b8",
		Bullet:           "#797168bf",
		Mark:             "#e9b94959",
		DiagramFont:      fontSansCJK,
		DiagramNodeFill:  "#f3e8dd",
		DiagramNodeLine:  "#d6b19a",
		DiagramEdge:      "#9b8b7b",
		DiagramGroupFill: "#f4f0e8",
		DiagramGroupLine: "#e0d6c8",
	}
}

func leafmarkDarkTheme() Theme {
	return Theme{
		ID:               ThemeFollow,
		Name:             "跟随应用（深色）",
		Description:      "暖中性灰深色纸面，与深色编辑器保持一致",
		Dark:             true,
		BodyFont:         fontSerifCJK,
		HeadingFont:      fontSerifCJK,
		CodeFont:         fontMono,
		LineHeight:       1.6,
		HeadingWeight:    500,
		H1Scale:          1.89,
		H2Scale:          1.28,
		H3Scale:          1.06,
		ParagraphGapEm:   1.3,
		MaxWidthPX:       856,
		Paper:            "#242220",
		Ink:              "#d6d1ca",
		Heading:          "#d6d1ca",
		Muted:            "#a29a90",
		Accent:           "#d49a7b",
		Surface:          "#2e2b28",
		CodeSurface:      "#2c2926",
		Callout:          "#332f2a",
		Border:           "#3b3834",
		Rule:             "#5c554e",
		Bullet:           "#a29a90bf",
		Mark:             "#e9b94959",
		DiagramFont:      fontSansCJK,
		DiagramNodeFill:  "#3a322c",
		DiagramNodeLine:  "#6e5a4c",
		DiagramEdge:      "#9c8f82",
		DiagramGroupFill: "#2b2926",
		DiagramGroupLine: "#44403b",
	}
}

func technicalTheme() Theme {
	return Theme{
		ID:               ThemeTechnical,
		Name:             "技术文档",
		Description:      "清晰的无衬线标题层级与高区分度代码块",
		BodyFont:         fontSansCJK,
		HeadingFont:      fontSansCJK,
		CodeFont:         fontMono,
		LineHeight:       1.65,
		HeadingWeight:    600,
		H1Scale:          1.9,
		H2Scale:          1.38,
		H3Scale:          1.14,
		ParagraphGapEm:   1.1,
		MaxWidthPX:       880,
		Paper:            "#ffffff",
		Ink:              "#1f2328",
		Heading:          "#111827",
		Muted:            "#59636e",
		Accent:           "#0969da",
		Surface:          "#f6f8fa",
		CodeSurface:      "#f3f5f7",
		Callout:          "#eef4fb",
		Border:           "#d8dee4",
		Rule:             "#b6c2cf",
		Bullet:           "#59636ebf",
		Mark:             "#fff3b0a6",
		DiagramFont:      fontSansCJK,
		DiagramNodeFill:  "#f0f5fa",
		DiagramNodeLine:  "#8cb4e1",
		DiagramEdge:      "#6e7781",
		DiagramGroupFill: "#f6f8fa",
		DiagramGroupLine: "#d0d7de",
	}
}

func academicTheme() Theme {
	return Theme{
		ID:               ThemeAcademic,
		Name:             "学术出版",
		Description:      "传统衬线字体与正式层级，适合论文与研究报告",
		BodyFont:         fontSerifCJK,
		HeadingFont:      fontSerifCJK,
		CodeFont:         fontMono,
		LineHeight:       1.52,
		HeadingWeight:    600,
		H1Scale:          1.75,
		H2Scale:          1.3,
		H3Scale:          1.1,
		ParagraphGapEm:   0.95,
		MaxWidthPX:       780,
		Paper:            "#ffffff",
		Ink:              "#1c1917",
		Heading:          "#0f0e0d",
		Muted:            "#57534e",
		Accent:           "#7c2d12",
		Surface:          "#f5f5f4",
		CodeSurface:      "#f5f5f4",
		Callout:          "#f5f5f4",
		Border:           "#d6d3d1",
		Rule:             "#a8a29e",
		Bullet:           "#57534ebf",
		Mark:             "#fde68a80",
		DiagramFont:      fontSerifCJK,
		DiagramNodeFill:  "#f7f5f2",
		DiagramNodeLine:  "#a8a29e",
		DiagramEdge:      "#57534e",
		DiagramGroupFill: "#fafaf9",
		DiagramGroupLine: "#d6d3d1",
	}
}

func minimalTheme() Theme {
	return Theme{
		ID:               ThemeMinimal,
		Name:             "极简打印",
		Description:      "黑白为主、减少底色填充，节省打印耗材",
		Monochrome:       true,
		MinimalPrint:     true,
		BodyFont:         fontSansCJK,
		HeadingFont:      fontSansCJK,
		CodeFont:         fontMono,
		LineHeight:       1.55,
		HeadingWeight:    600,
		H1Scale:          1.72,
		H2Scale:          1.28,
		H3Scale:          1.08,
		ParagraphGapEm:   1.0,
		MaxWidthPX:       820,
		Paper:            "#ffffff",
		Ink:              "#111111",
		Heading:          "#000000",
		Muted:            "#4a4a4a",
		Accent:           "#111111",
		Surface:          "#f7f7f7",
		CodeSurface:      "#ffffff",
		Callout:          "#ffffff",
		Border:           "#b8b8b8",
		Rule:             "#666666",
		Bullet:           "#333333",
		Mark:             "#e5e5e5",
		DiagramFont:      fontSansCJK,
		DiagramNodeFill:  "#ffffff",
		DiagramNodeLine:  "#333333",
		DiagramEdge:      "#333333",
		DiagramGroupFill: "#fafafa",
		DiagramGroupLine: "#999999",
	}
}

func businessTheme() Theme {
	return Theme{
		ID:               ThemeBusiness,
		Name:             "商务报告",
		Description:      "蓝灰色视觉层次，适合项目报告、方案与总结",
		BodyFont:         fontSansCJK,
		HeadingFont:      fontSansCJK,
		CodeFont:         fontMono,
		LineHeight:       1.62,
		HeadingWeight:    600,
		H1Scale:          1.88,
		H2Scale:          1.34,
		H3Scale:          1.12,
		ParagraphGapEm:   1.05,
		MaxWidthPX:       860,
		Paper:            "#ffffff",
		Ink:              "#1e293b",
		Heading:          "#0f2942",
		Muted:            "#64748b",
		Accent:           "#1d4ed8",
		Surface:          "#f1f5f9",
		CodeSurface:      "#f8fafc",
		Callout:          "#eff6ff",
		Border:           "#cbd5e1",
		Rule:             "#3b82f6",
		Bullet:           "#475569bf",
		Mark:             "#bfdbfe99",
		DiagramFont:      fontSansCJK,
		DiagramNodeFill:  "#eff6ff",
		DiagramNodeLine:  "#93c5fd",
		DiagramEdge:      "#475569",
		DiagramGroupFill: "#f8fafc",
		DiagramGroupLine: "#cbd5e1",
	}
}

func editorialTheme() Theme {
	return Theme{
		ID:               ThemeEditorial,
		Name:             "杂志随笔",
		Description:      "柔米纸面、舒展留白与出版级衬线节奏",
		BodyFont:         fontSerifCJK,
		HeadingFont:      fontSerifCJK,
		CodeFont:         fontMono,
		LineHeight:       1.78,
		HeadingWeight:    600,
		H1Scale:          2.1,
		H2Scale:          1.36,
		H3Scale:          1.12,
		ParagraphGapEm:   1.35,
		MaxWidthPX:       740,
		Paper:            "#fcfbf7",
		Ink:              "#292524",
		Heading:          "#1c1917",
		Muted:            "#78716c",
		Accent:           "#9a3412",
		Surface:          "#f5f2eb",
		CodeSurface:      "#f4f1ea",
		Callout:          "#f7f2e8",
		Border:           "#e7e2d8",
		Rule:             "#9a3412",
		Bullet:           "#78716cbf",
		Mark:             "#fed7aa8c",
		DiagramFont:      fontSansCJK,
		DiagramNodeFill:  "#f5efe6",
		DiagramNodeLine:  "#c99b7c",
		DiagramEdge:      "#78716c",
		DiagramGroupFill: "#f8f5ef",
		DiagramGroupLine: "#e2dad0",
	}
}
