package workspace

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// SearchMatch 描述工作区全文搜索的一条命中记录。
type SearchMatch struct {
	Path    string // 相对工作区根目录的路径（使用正斜杠）
	Name    string // 文件名
	Line    int    // 1-based 行号
	Snippet string // 裁剪后的命中行预览
}

const maxSearchFileBytes = 2 << 20

// Search 在当前工作区内全文检索 Markdown 文件，返回按路径和行号排序的命中列表。
func (s *Store) Search(query string, limit int) ([]SearchMatch, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 80
	}
	s.mu.Lock()
	var workspacePath string
	if s.state.Workspace != nil {
		workspacePath = s.state.Workspace.Path
	}
	s.mu.Unlock()
	if workspacePath == "" {
		return nil, ErrNoWorkspace
	}
	root, err := openWorkspaceRoot(workspacePath)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	count := 0
	nodes, err := scan(root, ".", 0, &count)
	if err != nil {
		return nil, err
	}
	var out []SearchMatch
	var walk func(list []Node)
	walk = func(list []Node) {
		for _, node := range list {
			if len(out) >= limit {
				return
			}
			if node.Directory {
				walk(node.Children)
				continue
			}
			searchFile(root, node, q, limit, &out)
		}
	}
	walk(nodes)
	return out, nil
}

func searchFile(root *os.Root, node Node, lowerQuery string, limit int, out *[]SearchMatch) {
	f, err := root.Open(filepath.FromSlash(node.Path))
	if err != nil {
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSearchFileBytes {
		return
	}
	scanner := bufio.NewScanner(io.LimitReader(f, maxSearchFileBytes))
	scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		if len(*out) >= limit {
			return
		}
		line := scanner.Text()
		if !strings.Contains(strings.ToLower(line), lowerQuery) {
			continue
		}
		snippet := strings.TrimSpace(line)
		if runes := []rune(snippet); len(runes) > 96 {
			snippet = string(runes[:96]) + "…"
		}
		*out = append(*out, SearchMatch{
			Path:    node.Path,
			Name:    node.Name,
			Line:    lineNo,
			Snippet: snippet,
		})
	}
}
