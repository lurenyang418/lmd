package nativeeditor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"leafmark/internal/richtext"
)

// insertable 是格式栏可插入的整块内容，光标落在新块开头。
var insertable = map[string]string{
	"table":     "|  |  |\n| --- | --- |\n|  |  |\n",
	"codeblock": "```\n\n```\n",
	"hr":        "---\n",
}

// insertBlock 在当前块之后插入表格、代码块或分隔线。
func (e *Editor) insertBlock(name string) bool {
	if e.readOnly {
		return false
	}
	markdown, ok := insertable[name]
	if !ok {
		return false
	}
	e.cancelCompose()
	sel := e.doc.InsertBlockAfter(e.selection().End, markdown)
	if name == "hr" {
		// 分隔线之后接着写正文。
		sel = e.doc.CreateParagraphAfter(sel.Start)
	}
	e.anchor, e.focus = sel.Start, sel.End
	e.hasGoalX = false
	return true
}

// tabKey 处理 Tab 与 Shift+Tab：列表项增减层级，表格里在单元格间移动。
func (e *Editor) tabKey(back bool) bool {
	if e.readOnly {
		return false
	}
	sel := e.selection()
	if block, row, col, ok := e.doc.TableCell(e.focus); ok {
		e.cancelCompose()
		e.moveCell(block, row, col, back)
		return true
	}
	blocks := e.doc.Blocks()
	bi := e.doc.BlockIndexAt(sel.Start)
	if bi < 0 || bi >= len(blocks) || !isListItem(blocks[bi]) && !inListItem(blocks[bi]) {
		return false
	}
	delta := 1
	if back {
		delta = -1
	}
	e.cancelCompose()
	if e.doc.ShiftListLevel(sel, delta) {
		e.dirty = true
	}
	return true
}

// inListItem 报告块是否是某个列表项里首段之后的正文、代码块等内容。
func inListItem(b richtext.Block) bool {
	for _, c := range b.Containers {
		if isListContainer(c) {
			return true
		}
	}
	return false
}

// moveCell 把光标移到下一个或上一个单元格；在最后一格按 Tab 追加一行。
func (e *Editor) moveCell(block, row, col int, back bool) {
	table := e.doc.Blocks()[block].Table
	if table == nil {
		return
	}
	cells := 0
	index := 0
	for ri, r := range table.Rows {
		if ri < row {
			index += len(r)
		}
		cells += len(r)
	}
	index += col
	if back {
		index--
	} else {
		index++
	}
	if index < 0 {
		return
	}
	if index >= cells {
		if sel, ok := e.doc.TableInsertRow(block, len(table.Rows), e.selection()); ok {
			e.anchor, e.focus = sel.Start, sel.End
			e.hasGoalX = false
			e.dirty, e.reveal = true, true
		}
		return
	}
	start, _, _, _ := e.cellSpan(block, index)
	e.anchor, e.focus = start, start
	e.hasGoalX = false
	e.reveal = true
}

// cellSpan 返回表格里第 index 个单元格（按行展开）的文档区间。
func (e *Editor) cellSpan(block, index int) (start, end, row, col int) {
	origin := e.blockOrigin(block)
	table := e.doc.Blocks()[block].Table
	pos, n := origin, 0
	for ri, r := range table.Rows {
		if ri > 0 {
			pos++
		}
		for ci, cell := range r {
			if ci > 0 {
				pos++
			}
			size := len([]rune(visibleRuns(cell.Runs)))
			if n == index {
				return pos, pos + size, ri, ci
			}
			pos += size
			n++
		}
	}
	return pos, pos, 0, 0
}

// contextMenu 是正文的右键菜单：剪贴板命令，以及表格里的行列操作。
func (e *Editor) contextMenu(c *ui.Context, m *ui.Menu) {
	sel := e.selection()
	empty := sel.Start == sel.End
	if e.readOnly {
		m.Item("复制").Disabled(empty).OnClick(func() {
			e.copy(c, false)
		})
		return
	}
	m.Item("剪切").Disabled(empty).OnClick(func() {
		e.copy(c, true)
		e.touch()
	})
	m.Item("复制").Disabled(empty).OnClick(func() {
		e.copy(c, false)
	})
	m.Item("粘贴").OnClick(func() {
		e.paste(c)
		e.touch()
	})
	block, row, col, ok := e.doc.TableCell(e.focus)
	if !ok {
		return
	}
	table := e.doc.Blocks()[block].Table
	header := table != nil && table.Header && row == 0
	apply := func(next richtext.Selection, changed bool) {
		if changed {
			e.cancelCompose()
			e.anchor, e.focus = next.Start, next.End
			e.hasGoalX = false
			e.dirty, e.reveal = true, true
			e.touch()
		}
	}
	m.Separator()
	m.Item("在上方插入行").Disabled(header).OnClick(func() {
		apply(e.doc.TableInsertRow(block, row, sel))
	})
	m.Item("在下方插入行").OnClick(func() {
		apply(e.doc.TableInsertRow(block, row+1, sel))
	})
	m.Item("在左侧插入列").OnClick(func() {
		apply(e.doc.TableInsertColumn(block, col, sel))
	})
	m.Item("在右侧插入列").OnClick(func() {
		apply(e.doc.TableInsertColumn(block, col+1, sel))
	})
	m.Separator()
	m.Submenu("对齐", func(m *ui.Menu) {
		for _, item := range []struct {
			label string
			align richtext.Align
		}{{"左对齐", richtext.AlignLeft}, {"居中", richtext.AlignCenter}, {"右对齐", richtext.AlignRight}, {"默认", richtext.AlignNone}} {
			align := item.align
			m.Item(item.label).OnClick(func() {
				apply(e.doc.TableSetAlign(block, col, align, sel))
			})
		}
	})
	m.Separator()
	m.Item("删除行").Disabled(header).OnClick(func() {
		apply(e.doc.TableDeleteRow(block, row, sel))
	})
	m.Item("删除列").Disabled(table == nil || len(table.Aligns) <= 1).OnClick(func() {
		apply(e.doc.TableDeleteColumn(block, col, sel))
	})
	m.Item("删除表格").OnClick(func() {
		apply(e.doc.DeleteBlock(block, sel))
	})
}

// TableAnchor 在光标停留在表格单元格且无选区时返回表格左上角在视口内的位置，供桌面层浮出轻量表格工具条。
func (e *Editor) TableAnchor() (x, y, viewW float32, ok bool) {
	if e.readOnly || e.sourceMode || e.anchor != e.focus || e.compose != "" || e.dragging || e.width <= 0 {
		return 0, 0, 0, false
	}
	block, _, _, inTable := e.doc.TableCell(e.focus)
	if !inTable {
		return 0, 0, 0, false
	}
	sx, sy := e.scrollPos()
	for _, b := range e.lay.blocks {
		if b.kind == richtext.TableBlock && b.index == block {
			tx := b.x - sx
			ty := b.y - sy
			if e.viewH > 0 && (ty+b.h < 20 || ty > e.viewH-10) {
				return 0, 0, 0, false
			}
			return tx, ty, e.width, true
		}
	}
	return 0, 0, 0, false
}

// TableAction 对光标所在表格执行轻量结构操作，完整保留撤销栈。
func (e *Editor) TableAction(action string) bool {
	if e.readOnly || e.sourceMode {
		return false
	}
	block, row, col, ok := e.doc.TableCell(e.focus)
	if !ok {
		return false
	}
	sel := e.selection()
	var next richtext.Selection
	var changed bool
	switch action {
	case "row-below":
		next, changed = e.doc.TableInsertRow(block, row+1, sel)
	case "row-delete":
		table := e.doc.Blocks()[block].Table
		if table != nil && table.Header && row == 0 {
			return false
		}
		next, changed = e.doc.TableDeleteRow(block, row, sel)
	case "col-right":
		next, changed = e.doc.TableInsertColumn(block, col+1, sel)
	case "col-delete":
		table := e.doc.Blocks()[block].Table
		if table == nil || len(table.Aligns) <= 1 {
			return false
		}
		next, changed = e.doc.TableDeleteColumn(block, col, sel)
	case "align-left":
		next, changed = e.doc.TableSetAlign(block, col, richtext.AlignLeft, sel)
	case "align-center":
		next, changed = e.doc.TableSetAlign(block, col, richtext.AlignCenter, sel)
	case "align-right":
		next, changed = e.doc.TableSetAlign(block, col, richtext.AlignRight, sel)
	default:
		return false
	}
	if !changed {
		return false
	}
	e.cancelCompose()
	e.anchor, e.focus = next.Start, next.End
	e.hasGoalX = false
	e.dirty, e.reveal, e.wantFocus = true, true, true
	e.touch()
	return true
}

// SetEditRaw 设置双击原文占位块（公式、图表、HTML 等）时的回调，由宿主弹出源码编辑框。
func (e *Editor) SetEditRaw(fn func(index int, source string)) { e.editRaw = fn }

// requestRawEdit 在 off 落在原文占位块上时请求宿主编辑它的源码。
func (e *Editor) requestRawEdit(off int) bool {
	if e.editRaw == nil || e.readOnly {
		return false
	}
	blocks := e.doc.Blocks()
	bi := e.doc.BlockIndexAt(off)
	if bi < 0 || bi >= len(blocks) || blocks[bi].Kind != richtext.Raw {
		return false
	}
	e.cancelCompose()
	e.dragging = false
	e.anchor, e.focus = off, off
	e.hasGoalX = false
	e.editRaw(bi, strings.TrimRight(blocks[bi].Raw, " \t\r\n"))
	return true
}

// requestImagePreview 在双击已加载的正文图片时触发桌面层灯箱预览。
func (e *Editor) requestImagePreview(x, y float32) bool {
	if e.openImage == nil || e.sourceMode {
		return false
	}
	for _, b := range e.lay.blocks {
		if b.kind != richtext.Image || b.image == nil {
			continue
		}
		if x >= b.x && x <= b.x+b.w && y >= b.y && y <= b.y+b.h {
			e.cancelCompose()
			e.dragging = false
			e.openImage(b.image, b.alt)
			return true
		}
	}
	return false
}

// ReplaceRaw 用新的 Markdown 替换第 index 个原文占位块，返回是否成功。
// 新内容重新解析：改成受支持的语法后即成为可直接编辑的块。
func (e *Editor) ReplaceRaw(index int, markdown string) bool {
	blocks := e.doc.Blocks()
	if e.readOnly || index < 0 || index >= len(blocks) || blocks[index].Kind != richtext.Raw || strings.TrimSpace(blocks[index].Raw) == strings.TrimSpace(markdown) {
		return false
	}
	if strings.TrimSpace(markdown) == "" {
		sel, ok := e.doc.DeleteBlock(index, e.selection())
		if ok {
			e.anchor, e.focus = sel.Start, sel.End
			e.hasGoalX = false
			e.dirty, e.reveal = true, true
			e.touch()
		}
		return ok
	}
	if e.doc.ReplaceRaw(index, markdown) != nil {
		return false
	}
	at := e.blockOrigin(index)
	e.anchor, e.focus = at, at
	e.hasGoalX = false
	e.dirty, e.reveal = true, true
	e.touch()
	return true
}
