package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIOutlineStatsExportNewAppend(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "note.md")

	// 1. new --stdin
	var out, errOut bytes.Buffer
	handled, code := Run([]string{"new", "--stdin", note}, "0.4.0", strings.NewReader("# 标题一\n\n第一段 Hello。\n\n## 小节\n"), &out, &errOut, nil)
	if !handled || code != 0 {
		t.Fatalf("new 失败: handled=%v code=%d err=%s", handled, code, errOut.String())
	}

	// 2. append
	out.Reset()
	errOut.Reset()
	handled, code = Run([]string{"append", note}, "0.4.0", strings.NewReader("\n追加一段正文。\n"), &out, &errOut, nil)
	if !handled || code != 0 {
		t.Fatalf("append 失败: handled=%v code=%d err=%s", handled, code, errOut.String())
	}

	// 3. outline --json
	out.Reset()
	errOut.Reset()
	handled, code = Run([]string{"outline", "--json", note}, "0.4.0", nil, &out, &errOut, nil)
	if !handled || code != 0 {
		t.Fatalf("outline 失败: handled=%v code=%d err=%s", handled, code, errOut.String())
	}
	var items []OutlineItem
	if err := json.Unmarshal(out.Bytes(), &items); err != nil {
		t.Fatalf("解析 outline JSON 失败: %v", err)
	}
	if len(items) != 2 || items[0].Level != 1 || items[0].Text != "标题一" || items[1].Level != 2 || items[1].Text != "小节" {
		t.Fatalf("outline 结果异常: %+v", items)
	}

	// 4. stats --json from stdin (-)
	out.Reset()
	errOut.Reset()
	handled, code = Run([]string{"stats", "--json", "-"}, "0.4.0", strings.NewReader("你好 world\n\n第二段"), &out, &errOut, nil)
	if !handled || code != 0 {
		t.Fatalf("stats 失败: handled=%v code=%d err=%s", handled, code, errOut.String())
	}
	var st StatsResult
	if err := json.Unmarshal(out.Bytes(), &st); err != nil {
		t.Fatalf("解析 stats JSON 失败: %v", err)
	}
	if st.Words != 6 || st.Han != 5 || st.Paragraphs != 2 {
		t.Fatalf("stats 结果异常: %+v", st)
	}

	// 5. export --toc --cover -o out.html
	outHTML := filepath.Join(dir, "out.html")
	out.Reset()
	errOut.Reset()
	handled, code = Run([]string{"export", "--toc", "--cover", "-o", outHTML, note}, "0.4.0", nil, &out, &errOut, nil)
	if !handled || code != 0 {
		t.Fatalf("export 失败: handled=%v code=%d err=%s", handled, code, errOut.String())
	}
	rawHTML, err := os.ReadFile(outHTML)
	if err != nil {
		t.Fatalf("读取导出 HTML 失败: %v", err)
	}
	htmlStr := string(rawHTML)
	if !strings.Contains(htmlStr, "export-cover") || !strings.Contains(htmlStr, "export-toc") || !strings.Contains(htmlStr, "追加一段正文") {
		t.Fatalf("导出 HTML 内容不完整")
	}

	// 6. 直接传文件路径与 open 子命令均应交给 GUI 启动回调。
	var launched []string
	handled, code = Run([]string{"open", note}, "0.4.0", nil, &out, &errOut, func(files []string) {
		launched = files
	})
	if handled || code != 0 || len(launched) != 1 || launched[0] != note {
		t.Fatalf("open 启动回调异常: handled=%v code=%d launched=%v", handled, code, launched)
	}

	// 7. JumpList 动作参数应透传给 GUI 启动回调。
	for _, action := range []string{"--action=new", "--action=open-folder"} {
		launched = nil
		handled, code = Run([]string{action}, "0.4.0", nil, &out, &errOut, func(files []string) {
			launched = files
		})
		if handled || code != 0 || len(launched) != 1 || launched[0] != action {
			t.Fatalf("action %s 启动回调异常: handled=%v code=%d launched=%v", action, handled, code, launched)
		}
	}
}
