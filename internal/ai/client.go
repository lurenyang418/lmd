// Package ai 提供零第三方依赖的 OpenAI 兼容流式对话客户端，用于选区改写与块级写作辅助。
package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Config 保存 OpenAI 兼容接口配置（支持 OpenAI、DeepSeek、通义、OpenRouter 及本地 Ollama/LM Studio）。
type Config struct {
	Enabled bool   `json:"enabled"`
	BaseURL string `json:"baseURL"`
	Model   string `json:"model"`
	APIKey  string `json:"-"` // 单独以 0600 权限文件持久化，不写入普通设置文件
}

var httpClient = &http.Client{Timeout: 90 * time.Second}

// Validate 检查必填配置。API Key 允许留空以兼容本机 Ollama / LM Studio。
func (c Config) Validate() error {
	if err := c.validateBaseURL(); err != nil {
		return err
	}
	if strings.TrimSpace(c.Model) == "" {
		return errors.New("请填写模型名称（Model）")
	}
	return nil
}

func (c Config) validateBaseURL() error {
	base := strings.TrimSpace(c.BaseURL)
	if base == "" {
		return errors.New("请填写 Base URL")
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("Base URL 需为有效的 http(s) 地址")
	}
	return nil
}

func (c Config) chatCompletionsURL() string {
	base := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

func (c Config) modelsURL() string {
	base := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	base = strings.TrimSuffix(base, "/chat/completions")
	if strings.HasSuffix(base, "/models") {
		return base
	}
	return base + "/models"
}

type modelsResponse struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
}

// ListModels 调用 OpenAI 兼容的 GET /models 接口拉取可用模型 ID 列表（去重并排序）。
func ListModels(ctx context.Context, cfg Config) ([]string, error) {
	if err := cfg.validateBaseURL(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.modelsURL(), nil)
	if err != nil {
		return nil, err
	}
	if key := strings.TrimSpace(cfg.APIKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法获取模型列表：%w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, formatHTTPError(resp.StatusCode, body)
	}
	var parsed modelsResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("解析模型列表失败：%w", err)
	}
	seen := make(map[string]bool, len(parsed.Data))
	out := make([]string, 0, len(parsed.Data))
	for _, item := range parsed.Data {
		id := strings.TrimSpace(item.ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return nil, errors.New("远端未返回可用模型")
	}
	return out, nil
}

type chatRequest struct {
	Model     string        `json:"model"`
	Messages  []chatMessage `json:"messages"`
	Stream    bool          `json:"stream"`
	MaxTokens int           `json:"max_tokens,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// StreamChat 发起流式补全请求，每收到一段增量文本回调 onDelta，最终返回完整文本。
func StreamChat(ctx context.Context, cfg Config, systemPrompt, userPrompt string, onDelta func(string)) (string, error) {
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	msgs := make([]chatMessage, 0, 2)
	if s := strings.TrimSpace(systemPrompt); s != "" {
		msgs = append(msgs, chatMessage{Role: "system", Content: s})
	}
	msgs = append(msgs, chatMessage{Role: "user", Content: userPrompt})

	payload, err := json.Marshal(chatRequest{
		Model:    strings.TrimSpace(cfg.Model),
		Messages: msgs,
		Stream:   true,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.chatCompletionsURL(), bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if key := strings.TrimSpace(cfg.APIKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return "", context.Canceled
		}
		return "", fmt.Errorf("无法连接 AI 服务：%w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", formatHTTPError(resp.StatusCode, body)
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		// 兼容部分忽略 stream:true、直接返回 JSON 的服务端。
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return "", err
		}
		var chunk streamChunk
		if err := json.Unmarshal(raw, &chunk); err != nil {
			return "", fmt.Errorf("解析响应失败：%w", err)
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return "", errors.New(chunk.Error.Message)
		}
		if len(chunk.Choices) > 0 {
			text := chunk.Choices[0].Message.Content
			if text == "" {
				text = chunk.Choices[0].Delta.Content
			}
			if text != "" && onDelta != nil {
				onDelta(text)
			}
			return text, nil
		}
		return "", errors.New("模型未返回内容")
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 16*1024), 512*1024)
	var full strings.Builder
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			break
		}
		var chunk streamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return full.String(), errors.New(chunk.Error.Message)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		delta := chunk.Choices[0].Delta.Content
		if delta == "" {
			delta = chunk.Choices[0].Message.Content
		}
		if delta != "" {
			full.WriteString(delta)
			if onDelta != nil {
				onDelta(delta)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, context.Canceled) {
			return full.String(), context.Canceled
		}
		return full.String(), fmt.Errorf("读取流式响应失败：%w", err)
	}
	if full.Len() == 0 {
		return "", errors.New("模型未返回内容")
	}
	return full.String(), nil
}

// TestConnection 发送一次极短的补全请求以验证 Base URL、API Key 与 Model 是否可用。
func TestConnection(ctx context.Context, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	payload, err := json.Marshal(chatRequest{
		Model:     strings.TrimSpace(cfg.Model),
		Messages:  []chatMessage{{Role: "user", Content: "ping"}},
		Stream:    false,
		MaxTokens: 4,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.chatCompletionsURL(), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if key := strings.TrimSpace(cfg.APIKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接 AI 服务：%w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return formatHTTPError(resp.StatusCode, body)
}

func formatHTTPError(status int, body []byte) error {
	var parsed streamChunk
	if json.Unmarshal(body, &parsed) == nil && parsed.Error != nil && strings.TrimSpace(parsed.Error.Message) != "" {
		msg := strings.TrimSpace(parsed.Error.Message)
		if len(msg) > 160 {
			msg = msg[:160] + "…"
		}
		return fmt.Errorf("请求失败（HTTP %d）：%s", status, msg)
	}
	switch status {
	case http.StatusUnauthorized:
		return errors.New("鉴权失败（401），请检查 API Key")
	case http.StatusNotFound:
		return errors.New("接口或模型不存在（404），请检查 Base URL 与 Model")
	case http.StatusTooManyRequests:
		return errors.New("请求过于频繁或额度不足（429）")
	default:
		return fmt.Errorf("请求失败（HTTP %d）", status)
	}
}

// RewritePrompt 根据改写动作与选区原文组装系统与用户提示词。
func RewritePrompt(action, custom, selected string) (system, user string) {
	system = "你是一位克制、专业的 Markdown 写作助手。只输出改写后的正文结果，不要添加任何解释、前言或多余的代码围栏，尽量保留原有的 Markdown 行内格式。"
	var task string
	switch action {
	case "polish":
		task = "请润色以下文字，使其更流畅自然、表达更清晰，保持原意不变："
	case "fix":
		task = "请仅修正以下文字中的错别字、标点错误和明显语病，尽量不改变原有文风和措辞："
	case "concise":
		task = "请精简以下文字，去除冗余表述，保留核心信息："
	case "expand":
		task = "请适当扩写以下文字，补充自然具体的细节或例证，保持语气一致："
	case "translate":
		task = "请对以下文字做中英互译（中文译为地道英文，英文译为自然流畅的简体中文）："
	default:
		inst := strings.TrimSpace(custom)
		if inst == "" {
			inst = "请优化以下文字："
		}
		task = inst + "\n\n原文："
	}
	return system, task + "\n\n" + selected
}

// GeneratePrompt 根据生成类型、指令与前文上下文组装提示词。
func GeneratePrompt(kind, instruction, contextBefore string) (system, user string) {
	system = "你是一位克制、专业的 Markdown 写作助手。直接输出符合 Markdown 语法的正文内容，不要添加寒暄或额外说明。"
	inst := strings.TrimSpace(instruction)
	var b strings.Builder
	if ctx := strings.TrimSpace(contextBefore); ctx != "" {
		b.WriteString("以下是光标前的文档上下文（供延续语气与内容参考）：\n")
		b.WriteString(ctx)
		b.WriteString("\n\n")
	}
	switch kind {
	case "continue":
		b.WriteString("请紧接上文自然续写一段内容。")
		if inst != "" {
			b.WriteString("补充要求：")
			b.WriteString(inst)
		}
	case "table":
		b.WriteString("请生成标准的 Markdown 表格。")
		if inst != "" {
			b.WriteString("主题与要求：")
			b.WriteString(inst)
		}
	case "mermaid":
		b.WriteString("请只输出一个 ```mermaid 代码块（优先使用 flowchart TD 或 sequenceDiagram 等常用语法，节点文案含特殊符号时用双引号包裹）。")
		if inst != "" {
			b.WriteString("图表描述：")
			b.WriteString(inst)
		}
	case "math":
		b.WriteString("请输出标准 TeX 数学公式块（使用 $$...$$ 包裹）。")
		if inst != "" {
			b.WriteString("公式描述：")
			b.WriteString(inst)
		}
	case "summary":
		b.WriteString("请为上述文档提炼一份简洁清晰的核心摘要与 3–5 条要点（使用 Markdown 引用块或无序列表）。")
		if inst != "" {
			b.WriteString("补充要求：")
			b.WriteString(inst)
		}
	case "titles":
		b.WriteString("请根据上述文档内容，拟出 5 个克制、准确、有吸引力的中文标题建议（使用有序列表列出）。")
		if inst != "" {
			b.WriteString("补充要求：")
			b.WriteString(inst)
		}
	default:
		if inst != "" {
			b.WriteString(inst)
		} else {
			b.WriteString("请根据上下文写一段简洁清晰的内容。")
		}
	}
	return system, b.String()
}
