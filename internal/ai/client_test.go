package ai

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStreamChatSSEAndConnection(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			for _, part := range []string{"你好", "，世界"} {
				fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", part)
				if flusher != nil {
					flusher.Flush()
				}
			}
			fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"pong"}}]}`)
	}))
	defer srv.Close()

	cfg := Config{
		Enabled: true,
		BaseURL: srv.URL + "/v1",
		Model:   "deepseek-chat",
		APIKey:  "sk-test-secret",
	}

	// 1. 测试连接校验。
	if err := TestConnection(context.Background(), cfg); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	if gotAuth != "Bearer sk-test-secret" {
		t.Fatalf("Authorization 头异常: %q", gotAuth)
	}

	// 2. 测试流式 SSE 输出。
	var chunks []string
	full, err := StreamChat(context.Background(), cfg, "sys", "hi", func(delta string) {
		chunks = append(chunks, delta)
	})
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	if full != "你好，世界" || len(chunks) != 2 {
		t.Fatalf("流式输出异常: full=%q chunks=%v", full, chunks)
	}
}

func TestStreamChatErrorDoesNotLeakKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	secret := "sk-never-leak-this-key"
	cfg := Config{
		Enabled: true,
		BaseURL: srv.URL,
		Model:   "gpt-4o-mini",
		APIKey:  secret,
	}
	if _, err := StreamChat(context.Background(), cfg, "", "hi", nil); err == nil {
		t.Fatal("401 应返回错误")
	} else if strings.Contains(err.Error(), secret) {
		t.Fatalf("错误文案泄露了 API Key: %v", err)
	}
}

func TestListModels(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"gpt-4o"},{"id":"deepseek-chat"},{"id":"gpt-4o"},{"id":""}]}`)
	}))
	defer srv.Close()

	// 即使 BaseURL 误填了 /chat/completions 也能正确拼出 /models。
	cfg := Config{
		BaseURL: srv.URL + "/v1/chat/completions",
		APIKey:  "sk-list",
	}
	models, err := ListModels(context.Background(), cfg)
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if gotPath != "/v1/models" {
		t.Fatalf("请求路径应为 /v1/models，实际 = %q", gotPath)
	}
	if len(models) != 2 || models[0] != "deepseek-chat" || models[1] != "gpt-4o" {
		t.Fatalf("模型列表排序/去重异常: %v", models)
	}
}
