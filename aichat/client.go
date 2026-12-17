package aichat

import (
	"dst-management-platform-api/database/models"
	"dst-management-platform-api/utils"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

// ChatConfig 是一次大模型对话所需的配置，AI 对话与 AI 诊断共用。
type ChatConfig struct {
	BaseURL               string
	APIKey                string
	Model                 string
	Temperature           float64
	MaxTokens             int
	RequestTimeoutSeconds int
}

// ChatConfigFromModel 从数据库配置构造 ChatConfig。
func ChatConfigFromModel(config models.AIModelConfig) ChatConfig {
	return ChatConfig{
		BaseURL:               config.ChatBaseURL,
		APIKey:                config.ChatApiKey,
		Model:                 config.ChatModel,
		Temperature:           config.Temperature,
		MaxTokens:             config.MaxTokens,
		RequestTimeoutSeconds: config.RequestTimeoutSeconds,
	}.Normalize()
}

// Normalize 去掉配置中的首尾空白。
func (c ChatConfig) Normalize() ChatConfig {
	c.BaseURL = strings.TrimSpace(c.BaseURL)
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.Model = strings.TrimSpace(c.Model)
	return c
}

// ValidateEndpoint 只校验连接所需的字段。
// 采样参数与超时由调用方的 ChatOptions 指定时，不需要再要求 ChatConfig 携带这些值。
func (c ChatConfig) ValidateEndpoint() error {
	c = c.Normalize()
	if c.BaseURL == "" || !utils.IsValidURL(c.BaseURL) {
		return fmt.Errorf("大模型 Base URL 不合法")
	}
	if c.Model == "" {
		return fmt.Errorf("大模型名称不能为空")
	}
	if utf8.RuneCountInString(c.Model) > 256 {
		return fmt.Errorf("大模型名称过长")
	}
	if len(c.APIKey) > 16*1024 {
		return fmt.Errorf("API Key 过长")
	}
	return nil
}

type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// ChatClient 是 OpenAI Chat Completions 兼容客户端，配置由调用方传入。
// 所有对话请求统一通过流式接口（stream=true）调用模型。
type ChatClient struct {
	httpClient *http.Client
}

// NewChatClient 创建大模型客户端。
func NewChatClient() *ChatClient {
	return &ChatClient{
		httpClient: &http.Client{
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func chatCompletionsEndpoint(baseURL string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return "", fmt.Errorf("解析大模型 Base URL 失败: %w", err)
	}

	path := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(path, "/chat/completions") {
		if path == "" {
			path = "/chat/completions"
		} else {
			path += "/chat/completions"
		}
	}
	u.Path = path
	return u.String(), nil
}
