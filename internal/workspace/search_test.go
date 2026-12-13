package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreSearch(t *testing.T) {
	dataDir := t.TempDir()
	wsDir := t.TempDir()

	store, err := NewAt(dataDir)
	if err != nil {
		t.Fatalf("NewAt: %v", err)
	}

	// 未选择工作区时应返回 ErrNoWorkspace。
	if _, err := store.Search("leaf", 10); !errors.Is(err, ErrNoWorkspace) {
		t.Fatalf("未选择工作区应返回 ErrNoWorkspace，实际 = %v", err)
	}

	if _, err := store.SelectFolder(wsDir); err != nil {
		t.Fatalf("SelectFolder: %v", err)
	}

	// 写入根目录与子目录文档，以及一个非 Markdown 文件。
	subDir := filepath.Join(wsDir, "notes")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "intro.md"), []byte("# Leafmark\n第一行正文\n这里有 Leaf 关键词\n"), 0o644); err != nil {
		t.Fatalf("WriteFile intro.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "daily.md"), []byte("今日记录\nLEAF 在子目录也出现\n第二处 leaf 命中\n"), 0o644); err != nil {
		t.Fatalf("WriteFile daily.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "ignore.txt"), []byte("leaf should be ignored\n"), 0o644); err != nil {
		t.Fatalf("WriteFile ignore.txt: %v", err)
	}

	// 空关键词返回空切片且无错误。
	empty, err := store.Search("   ", 10)
	if err != nil || len(empty) != 0 {
		t.Fatalf("空查询应返回空结果，实际 len=%d err=%v", len(empty), err)
	}

	// 大小写不敏感检索，跨根目录与子目录，忽略非 Markdown 文件。
	matches, err := store.Search("leaf", 20)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(matches) != 4 {
		t.Fatalf("预期命中 4 条，实际 %d 条: %+v", len(matches), matches)
	}
	for _, m := range matches {
		if strings.HasSuffix(m.Path, ".txt") {
			t.Fatalf("不应检索非 Markdown 文件: %+v", m)
		}
		if m.Line <= 0 || m.Snippet == "" {
			t.Fatalf("命中项缺少行号或摘要: %+v", m)
		}
	}

	// 核对具体行号（intro.md 第 1 行和第 3 行）。
	foundLine3 := false
	for _, m := range matches {
		if m.Path == "intro.md" && m.Line == 3 && strings.Contains(m.Snippet, "Leaf") {
			foundLine3 = true
		}
	}
	if !foundLine3 {
		t.Fatalf("未找到 intro.md 第 3 行命中: %+v", matches)
	}

	// limit 生效。
	limited, err := store.Search("leaf", 2)
	if err != nil {
		t.Fatalf("Search(limit=2): %v", err)
	}
	if len(limited) != 2 {
		t.Fatalf("limit=2 应返回 2 条，实际 %d 条", len(limited))
	}
}

func TestStoreProjectsHistory(t *testing.T) {
	dataDir := t.TempDir()
	p1 := t.TempDir()
	p2 := t.TempDir()

	store, err := NewAt(dataDir)
	if err != nil {
		t.Fatalf("NewAt: %v", err)
	}
	f1, err := store.SelectFolder(p1)
	if err != nil {
		t.Fatalf("SelectFolder p1: %v", err)
	}
	f2, err := store.SelectFolder(p2)
	if err != nil {
		t.Fatalf("SelectFolder p2: %v", err)
	}
	cur := store.Current()
	if len(cur.Projects) != 2 || cur.Projects[0].Path != f2.Path || cur.Projects[1].Path != f1.Path {
		t.Fatalf("项目列表应按最近使用倒序: %+v", cur.Projects)
	}
	// 再次切回 p1 时应置顶且去重。
	if _, err := store.SelectFolder(p1); err != nil {
		t.Fatalf("SelectFolder p1 again: %v", err)
	}
	cur = store.Current()
	if len(cur.Projects) != 2 || cur.Projects[0].Path != f1.Path {
		t.Fatalf("重复选择应置顶去重: %+v", cur.Projects)
	}
	// 移除 p2 后仅剩 p1。
	if err := store.RemoveProject(f2.Path); err != nil {
		t.Fatalf("RemoveProject: %v", err)
	}
	cur = store.Current()
	if len(cur.Projects) != 1 || cur.Projects[0].Path != f1.Path {
		t.Fatalf("移除后项目列表异常: %+v", cur.Projects)
	}
}
