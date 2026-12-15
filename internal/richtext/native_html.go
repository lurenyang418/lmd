package richtext

import (
	"encoding/xml"
	"io"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
)

// convertHTML 把受支持的 HTML 块收成可编辑块。不认识的标签整块保留。
func convertHTML(n *ast.HTMLBlock, src []byte, nextID *int) ([]editBlock, bool) {
	raw := n.Lines().Value(src)
	if n.HasClosure() {
		raw = append(raw, n.ClosureLine.Value(src)...)
	}
	blocks, ok := parseNativeHTML(string(raw), nextID)
	if !ok {
		return nil, false
	}
	return blocks, true
}

// normalizeBareAttrs 给没有值的 HTML 属性补上空值，标准库解码器只接受带等号的属性。
func normalizeBareAttrs(source string) string {
	var b strings.Builder
	for i := 0; i < len(source); {
		if source[i] != '<' {
			b.WriteByte(source[i])
			i++
			continue
		}
		end := tagClose(source, i)
		if end < 0 {
			b.WriteString(source[i:])
			break
		}
		tag := source[i:end]
		b.WriteString(quoteBare(tag))
		b.WriteByte('>')
		i = end + 1
	}
	return b.String()
}

// tagClose 返回从 i 开始的标签里 '>' 的位置。引号中的 '>' 不算标签结束。
func tagClose(source string, i int) int {
	quote := byte(0)
	for j := i + 1; j < len(source); j++ {
		c := source[j]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '>' {
			return j
		}
	}
	return -1
}

// quoteBare 把标签名之后的 open 这类裸属性写成 open=""。引号里的内容原样保留。
func quoteBare(tag string) string {
	var b strings.Builder
	quote := byte(0)
	i := 0
	if len(tag) > 1 && tag[1] == '/' {
		i = 2
	} else if len(tag) > 0 {
		i = 1
	}
	for i < len(tag) && tag[i] != ' ' && tag[i] != '\t' && tag[i] != '\n' && tag[i] != '\r' && tag[i] != '>' && tag[i] != '/' {
		i++
	}
	b.WriteString(tag[:i])
	for ; i < len(tag); i++ {
		c := tag[i]
		if quote != 0 {
			b.WriteByte(c)
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			b.WriteByte(c)
			continue
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			j := i + 1
			for j < len(tag) && (tag[j] == ' ' || tag[j] == '\t' || tag[j] == '\n' || tag[j] == '\r') {
				j++
			}
			if j >= len(tag) || tag[j] == '/' || tag[j] == '>' {
				b.WriteString(tag[i:])
				break
			}
			k := j
			for k < len(tag) && tag[k] != ' ' && tag[k] != '\t' && tag[k] != '=' && tag[k] != '/' && tag[k] != '>' && tag[k] != '"' && tag[k] != '\'' {
				k++
			}
			m := k
			for m < len(tag) && (tag[m] == ' ' || tag[m] == '\t') {
				m++
			}
			b.WriteString(tag[i:j])
			b.WriteString(tag[j:k])
			if m >= len(tag) || tag[m] != '=' {
				b.WriteString(`=""`)
			}
			i = k - 1
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// parseNativeHTML 只解释文档语义标签，不执行脚本、样式或事件属性。
// 不认识的标签保留为 Raw；受支持内容编辑后按等价 Markdown 写回。
func parseNativeHTML(source string, nextID *int) ([]editBlock, bool) {
	decoder := xml.NewDecoder(strings.NewReader("<leafmark>" + normalizeBareAttrs(source) + "</leafmark>"))
	decoder.Strict = false
	decoder.AutoClose = xml.HTMLAutoClose
	decoder.Entity = xml.HTMLEntity
	type state struct {
		tag   string
		marks Mark
		link  *Link
		align Align
	}
	stack := []state{{tag: "leafmark"}}
	var out []editBlock
	var parents []Container
	current := Block{Kind: Paragraph}
	sealed := 0
	flush := func() {
		keep := current.Kind == Code || current.Kind == Image || current.Kind == Horizontal || len(current.Runs) > 0
		if keep {
			out = append(out, editBlock{Block: current})
		}
		current = Block{Kind: Paragraph}
	}
	// 容器标题在子节点里才补全，所以等到容器结束再复制。
	seal := func() {
		for i := sealed; i < len(out); i++ {
			out[i].Containers = append([]Container(nil), parents...)
		}
		sealed = len(out)
	}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false
		}
		switch t := token.(type) {
		case xml.StartElement:
			tag := strings.ToLower(t.Name.Local)
			next := stack[len(stack)-1]
			next.tag = tag
			attrs := map[string]string{}
			for _, a := range t.Attr {
				attrs[strings.ToLower(a.Name.Local)] = a.Value
			}
			if al := parseHTMLAlign(tag, attrs); al != AlignNone {
				next.align = al
			}
			switch tag {
			case "leafmark", "span":
			case "b", "strong":
				next.marks |= MarkBold
			case "i", "em":
				next.marks |= MarkItalic
			case "s", "del", "strike":
				next.marks |= MarkStrike
			case "mark":
				next.marks |= MarkHighlight
			case "sub":
				next.marks |= MarkSub
			case "sup":
				next.marks |= MarkSup
			case "code":
				if current.Kind != Code {
					next.marks |= MarkCode
				}
			case "u", "ins":
				next.marks |= MarkUnderline
			case "kbd":
				next.marks |= MarkKbd
			case "a":
				next.link = &Link{URL: attrs["href"], Title: attrs["title"]}
			case "br":
				appendRun(&current.Runs, "\n", next.marks, next.link)
			case "p", "div", "section", "article", "center":
				flush()
				current.Align = next.align
			case "h1", "h2", "h3", "h4", "h5", "h6":
				flush()
				current.Kind = Heading
				current.Level = int(tag[1] - '0')
				current.Align = next.align
			case "blockquote":
				flush()
				current.Kind = Quote
				current.Level = 1
				current.Align = next.align
			case "pre":
				flush()
				current.Kind = Code
			case "ul", "ol":
				flush()
			case "li":
				flush()
				current.Kind = List
				current.Level = 1
				for _, s := range stack {
					if s.tag == "ol" {
						current.Ordered = true
					}
				}
			case "hr":
				flush()
				current.Kind = Horizontal
				flush()
			case "details":
				flush()
				fold := "-"
				if _, open := attrs["open"]; open {
					fold = "+"
				}
				parents = append(parents, Container{
					Kind: Callout, ID: *nextID, Level: len(parents) + 1, html: true,
					Callout: &CalloutData{Type: "details", Fold: fold},
				})
				(*nextID)++
			case "summary":
			case "img":
				flush()
				current = Block{
					Kind:  Image,
					URL:   attrs["src"],
					Alt:   attrs["alt"],
					Title: attrs["title"],
					Size:  parseHTMLImageSize(attrs),
					Align: next.align,
				}
				flush()
			default:
				return nil, false
			}
			stack = append(stack, next)
		case xml.EndElement:
			tag := strings.ToLower(t.Name.Local)
			switch tag {
			case "p", "div", "section", "article", "center", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "pre", "li", "details":
				flush()
				if tag == "details" && len(parents) > 0 {
					seal()
					parents = parents[:len(parents)-1]
				}
			}
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			if current.Kind == Paragraph && len(current.Runs) == 0 {
				current.Align = stack[len(stack)-1].align
			}
		case xml.CharData:
			value := string(t)
			s := stack[len(stack)-1]
			if s.tag == "summary" && len(parents) > 0 && parents[len(parents)-1].Callout != nil {
				// 解码器已经还原实体，这里不再解一次。
				parents[len(parents)-1].Callout.Title += strings.TrimSpace(string(value))
			} else if current.Kind == Code {
				current.Code += value
			} else if strings.TrimSpace(value) != "" || len(current.Runs) > 0 {
				appendRun(&current.Runs, string(value), s.marks, s.link)
			}
		case xml.Comment:
		default:
			return nil, false
		}
	}
	flush()
	seal()
	return out, len(out) > 0
}

// parseHTMLAlign 提取标签上的水平对齐方式：支持 <center>、align 属性及 style="text-align: ..."。
func parseHTMLAlign(tag string, attrs map[string]string) Align {
	if tag == "center" {
		return AlignCenter
	}
	if a := alignFromWord(attrs["align"]); a != AlignNone {
		return a
	}
	if style := attrs["style"]; style != "" {
		for _, decl := range strings.Split(style, ";") {
			k, v, ok := strings.Cut(decl, ":")
			if !ok {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(k), "text-align") {
				if a := alignFromWord(v); a != AlignNone {
					return a
				}
			}
		}
	}
	return AlignNone
}

func alignFromWord(s string) Align {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "left", "start":
		return AlignLeft
	case "center":
		return AlignCenter
	case "right", "end":
		return AlignRight
	default:
		return AlignNone
	}
}

// parseHTMLImageSize 从 <img> 的 width / height 属性或 style 样式提取尺寸规格，
// 归一化为 "300"、"300x200"、"x200" 或 "50%" 形式。
func parseHTMLImageSize(attrs map[string]string) string {
	w := normalizeHTMLDim(attrs["width"], true)
	h := normalizeHTMLDim(attrs["height"], false)
	if style := attrs["style"]; style != "" {
		var maxW string
		for _, decl := range strings.Split(style, ";") {
			k, v, ok := strings.Cut(decl, ":")
			if !ok {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "width":
				if dim := normalizeHTMLDim(v, true); dim != "" {
					w = dim
				}
			case "max-width":
				if dim := normalizeHTMLDim(v, true); dim != "" {
					maxW = dim
				}
			case "height":
				if dim := normalizeHTMLDim(v, false); dim != "" {
					h = dim
				}
			}
		}
		if w == "" && maxW != "" {
			w = maxW
		}
	}
	if w == "" && h == "" {
		return ""
	}
	if h == "" {
		return w
	}
	return w + "x" + h
}

func normalizeHTMLDim(raw string, allowPercent bool) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimSuffix(s, "!important")
	s = strings.TrimSpace(s)
	if s == "" || s == "auto" {
		return ""
	}
	if strings.HasSuffix(s, "%") {
		if !allowPercent {
			return ""
		}
		num := strings.TrimSpace(strings.TrimSuffix(s, "%"))
		if v, err := strconv.ParseFloat(num, 64); err == nil && v > 0 {
			if v > 100 {
				v = 100
			}
			if v == float64(int(v)) {
				return strconv.Itoa(int(v)) + "%"
			}
			return strconv.FormatFloat(v, 'f', -1, 64) + "%"
		}
		return ""
	}
	s = strings.TrimSpace(strings.TrimSuffix(s, "px"))
	if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
		n := int(v + 0.5)
		if n > 0 {
			return strconv.Itoa(n)
		}
	}
	return ""
}

// parseHTMLImgTag 解析单个独立的 <img ...> 标签为图片块，供段落单图和行内 HTML 图片复用。
func parseHTMLImgTag(raw string) (Block, bool) {
	s := strings.TrimSpace(raw)
	if len(s) < 5 || !strings.HasPrefix(strings.ToLower(s), "<img") {
		return Block{}, false
	}
	if s[4] != ' ' && s[4] != '\t' && s[4] != '\n' && s[4] != '\r' && s[4] != '/' && s[4] != '>' {
		return Block{}, false
	}
	if end := tagClose(s, 0); end != len(s)-1 {
		return Block{}, false
	}
	dec := xml.NewDecoder(strings.NewReader(normalizeBareAttrs(s)))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity
	tok, err := dec.Token()
	if err != nil {
		return Block{}, false
	}
	start, ok := tok.(xml.StartElement)
	if !ok || !strings.EqualFold(start.Name.Local, "img") {
		return Block{}, false
	}
	attrs := map[string]string{}
	for _, a := range start.Attr {
		attrs[strings.ToLower(a.Name.Local)] = a.Value
	}
	if strings.TrimSpace(attrs["src"]) == "" {
		return Block{}, false
	}
	return Block{
		Kind:  Image,
		URL:   attrs["src"],
		Alt:   attrs["alt"],
		Title: attrs["title"],
		Size:  parseHTMLImageSize(attrs),
		Align: parseHTMLAlign("img", attrs),
	}, true
}

func isHTMLBreakTag(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	return s == "<br>" || s == "<br/>" || s == "<br />"
}
