package exporttheme

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const (
	CustomThemePrefix   = "custom:"
	customThemesFile    = "export-themes.json"
	maxCustomThemes     = 32
	maxCustomThemesSize = 512 << 10
)

var (
	customSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)
	hexColorPattern   = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
)

// IsValidCustomThemeID 判断字符串是否是合法的自定义主题 ID（格式为 custom:<slug>）。
func IsValidCustomThemeID(id string) bool {
	slug, ok := strings.CutPrefix(id, CustomThemePrefix)
	return ok && customSlugPattern.MatchString(slug)
}

// MakeCustomThemeID 根据显示名称生成稳定的自定义主题 ID，冲突时追加数字后缀。
func MakeCustomThemeID(name string, existing []Theme) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || unicode.IsSpace(r):
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
		if b.Len() >= 36 {
			break
		}
	}
	base := strings.Trim(b.String(), "-_")
	if base == "" {
		base = "theme"
	}
	used := map[string]bool{}
	for _, t := range existing {
		used[t.ID] = true
	}
	candidate := CustomThemePrefix + base
	for i := 2; used[candidate]; i++ {
		candidate = fmt.Sprintf("%s%s-%d", CustomThemePrefix, base, i)
	}
	return candidate
}

// ValidateCustomTheme 校验并补全自定义主题，拒绝非法色值或危险字体字符串以防 CSS 注入。
func ValidateCustomTheme(t Theme) (Theme, error) {
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" || len([]rune(t.Name)) > 40 {
		return Theme{}, errors.New("主题名称不能为空且不超过 40 个字符")
	}
	if !IsValidCustomThemeID(t.ID) {
		return Theme{}, errors.New("自定义主题标识须使用 custom: 前缀及小写字母数字")
	}
	base := leafmarkLightTheme()
	if t.Dark {
		base = leafmarkDarkTheme()
	}

	checkColor := func(field, val, fallback string) (string, error) {
		val = strings.TrimSpace(val)
		if val == "" {
			return fallback, nil
		}
		if !hexColorPattern.MatchString(val) {
			return "", fmt.Errorf("%s 颜色格式无效：%q（请使用 #RRGGBB）", field, val)
		}
		return strings.ToLower(val), nil
	}
	checkFont := func(field, val, fallback string) (string, error) {
		val = strings.TrimSpace(val)
		if val == "" {
			return fallback, nil
		}
		if strings.ContainsAny(val, ";{}<>\\") || len(val) > 240 {
			return "", fmt.Errorf("%s 字体定义包含不允许的字符", field)
		}
		return val, nil
	}

	var err error
	if t.Paper, err = checkColor("页面背景", t.Paper, base.Paper); err != nil {
		return Theme{}, err
	}
	if t.Ink, err = checkColor("正文", t.Ink, base.Ink); err != nil {
		return Theme{}, err
	}
	if t.Heading, err = checkColor("标题", t.Heading, t.Ink); err != nil {
		return Theme{}, err
	}
	if t.Muted, err = checkColor("次文字", t.Muted, base.Muted); err != nil {
		return Theme{}, err
	}
	if t.Accent, err = checkColor("强调色", t.Accent, base.Accent); err != nil {
		return Theme{}, err
	}
	if t.Surface, err = checkColor("次级表面", t.Surface, base.Surface); err != nil {
		return Theme{}, err
	}
	if t.CodeSurface, err = checkColor("代码块背景", t.CodeSurface, t.Surface); err != nil {
		return Theme{}, err
	}
	if t.Callout, err = checkColor("提示块背景", t.Callout, t.Surface); err != nil {
		return Theme{}, err
	}
	if t.Border, err = checkColor("边框", t.Border, base.Border); err != nil {
		return Theme{}, err
	}
	if t.Rule, err = checkColor("引用竖线", t.Rule, t.Accent); err != nil {
		return Theme{}, err
	}
	if t.Bullet, err = checkColor("列表符号", t.Bullet, t.Muted); err != nil {
		return Theme{}, err
	}
	if t.Mark, err = checkColor("高亮底色", t.Mark, base.Mark); err != nil {
		return Theme{}, err
	}
	if t.DiagramNodeFill, err = checkColor("图表节点填充", t.DiagramNodeFill, t.Surface); err != nil {
		return Theme{}, err
	}
	if t.DiagramNodeLine, err = checkColor("图表节点边框", t.DiagramNodeLine, t.Border); err != nil {
		return Theme{}, err
	}
	if t.DiagramEdge, err = checkColor("图表连线", t.DiagramEdge, t.Muted); err != nil {
		return Theme{}, err
	}
	if t.DiagramGroupFill, err = checkColor("图表分组填充", t.DiagramGroupFill, t.Surface); err != nil {
		return Theme{}, err
	}
	if t.DiagramGroupLine, err = checkColor("图表分组边框", t.DiagramGroupLine, t.Border); err != nil {
		return Theme{}, err
	}
	if t.BodyFont, err = checkFont("正文字体", t.BodyFont, base.BodyFont); err != nil {
		return Theme{}, err
	}
	if t.HeadingFont, err = checkFont("标题字体", t.HeadingFont, t.BodyFont); err != nil {
		return Theme{}, err
	}
	if t.CodeFont, err = checkFont("代码字体", t.CodeFont, base.CodeFont); err != nil {
		return Theme{}, err
	}
	if t.DiagramFont, err = checkFont("图表字体", t.DiagramFont, fontSansCJK); err != nil {
		return Theme{}, err
	}

	if t.LineHeight < 1.2 || t.LineHeight > 2.4 {
		t.LineHeight = base.LineHeight
	}
	if t.HeadingWeight < 400 || t.HeadingWeight > 800 {
		t.HeadingWeight = base.HeadingWeight
	}
	if t.H1Scale < 1.2 || t.H1Scale > 3.0 {
		t.H1Scale = base.H1Scale
	}
	if t.H2Scale < 1.1 || t.H2Scale > 2.5 {
		t.H2Scale = base.H2Scale
	}
	if t.H3Scale < 1.0 || t.H3Scale > 2.0 {
		t.H3Scale = base.H3Scale
	}
	if t.ParagraphGapEm < 0.5 || t.ParagraphGapEm > 2.5 {
		t.ParagraphGapEm = base.ParagraphGapEm
	}
	if t.MaxWidthPX < 520 || t.MaxWidthPX > 1200 {
		t.MaxWidthPX = base.MaxWidthPX
	}
	t.Dark = isDarkHex(t.Paper)
	return t, nil
}

// isDarkHex 根据纸面背景色亮度自动判定明暗模式，确保 color-scheme 与深浅色一致。
func isDarkHex(hex string) bool {
	s := strings.TrimPrefix(hex, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) < 6 {
		return false
	}
	r, err1 := strconv.ParseUint(s[0:2], 16, 8)
	g, err2 := strconv.ParseUint(s[2:4], 16, 8)
	b, err3 := strconv.ParseUint(s[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	lum := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255
	return lum < 0.4
}

// BodyFontPreset 返回简化的系统字体栈选项（serif 或 sans），供原生自定义主题编辑器使用。
func BodyFontPreset(kind string) string {
	if kind == "sans" {
		return fontSansCJK
	}
	return fontSerifCJK
}

// ResolveWithCustom 先在用户自定义主题中查找匹配项，未命中时回落至内置主题。
func ResolveWithCustom(cfg Config, appDark bool, custom []Theme) Theme {
	norm := cfg.Normalized()
	if IsValidCustomThemeID(norm.Theme) {
		for _, t := range custom {
			if t.ID == norm.Theme {
				if clean, err := ValidateCustomTheme(t); err == nil {
					return clean
				}
			}
		}
	}
	return Resolve(norm, appDark)
}

// PresetNameWithCustom 返回内置或自定义主题的显示名称。
func PresetNameWithCustom(id string, custom []Theme) string {
	for _, t := range custom {
		if t.ID == id {
			return t.Name
		}
	}
	return PresetName(id)
}

// LoadCustomThemes 从配置目录加载用户自定义导出主题；文件不存在时返回空列表。
func LoadCustomThemes(dir string) ([]Theme, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, customThemesFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) > maxCustomThemesSize {
		return nil, errors.New("自定义主题文件超过 512 KiB 限制")
	}
	var list []Theme
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]Theme, 0, len(list))
	for _, item := range list {
		if len(out) >= maxCustomThemes {
			break
		}
		clean, err := ValidateCustomTheme(item)
		if err != nil || seen[clean.ID] {
			continue
		}
		seen[clean.ID] = true
		out = append(out, clean)
	}
	return out, nil
}

// SaveCustomThemes 以原子临时文件方式把自定义主题列表写入配置目录。
func SaveCustomThemes(dir string, themes []Theme) error {
	if len(themes) > maxCustomThemes {
		return fmt.Errorf("自定义主题数量不能超过 %d 个", maxCustomThemes)
	}
	clean := make([]Theme, 0, len(themes))
	seen := map[string]bool{}
	for _, item := range themes {
		v, err := ValidateCustomTheme(item)
		if err != nil {
			return err
		}
		if seen[v.ID] {
			return fmt.Errorf("存在重复的主题标识：%s", v.ID)
		}
		seen[v.ID] = true
		clean = append(clean, v)
	}
	raw, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return err
	}
	if len(raw) > maxCustomThemesSize {
		return errors.New("自定义主题数据超过 512 KiB 限制")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".export-themes-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(raw); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, customThemesFile))
}

// MarshalThemeFile 导出单份主题配置为可读 JSON，便于分享和备份。
func MarshalThemeFile(t Theme) ([]byte, error) {
	if IsValidCustomThemeID(t.ID) {
		var err error
		if t, err = ValidateCustomTheme(t); err != nil {
			return nil, err
		}
	}
	return json.MarshalIndent(t, "", "  ")
}

// ParseThemeFile 解析导入的单份主题 JSON，并赋予合法的自定义主题 ID。
func ParseThemeFile(raw []byte, existing []Theme) (Theme, error) {
	if len(raw) == 0 || len(raw) > 64<<10 {
		return Theme{}, errors.New("主题文件为空或超过 64 KiB 限制")
	}
	var t Theme
	if err := json.Unmarshal(raw, &t); err != nil {
		return Theme{}, fmt.Errorf("主题 JSON 格式无效：%w", err)
	}
	if !IsValidCustomThemeID(t.ID) {
		t.ID = MakeCustomThemeID(t.Name, existing)
	} else {
		for _, item := range existing {
			if item.ID == t.ID {
				t.ID = MakeCustomThemeID(t.Name, existing)
				break
			}
		}
	}
	return ValidateCustomTheme(t)
}
