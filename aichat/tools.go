package aichat

import (
	"bufio"
	"bytes"
	"context"
	"dst-management-platform-api/constant"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// ToolFunction 是 OpenAI Chat Completions 风格的工具定义。
type ToolFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// Tool 是一个可被模型调用的函数工具。
type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

// ToolCall 是模型返回的一次工具调用。
type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// ChatOptions 覆盖单次 AI 请求的采样与超时参数。
type ChatOptions struct {
	Temperature float64
	MaxTokens   int
	Timeout     time.Duration
	ToolChoice  any
	// OnDelta 在流式响应收到正文增量时触发，可为空。
	OnDelta func(string) error
}

// ChatUsage 是一次 AI 请求的 token 用量。
type ChatUsage struct {
	PromptTokens     int `json:"promptTokens"`
	CompletionTokens int `json:"completionTokens"`
	TotalTokens      int `json:"totalTokens"`
}

// ChatResult 是一次带工具能力的对话结果，底层始终以流式响应接收并聚合。
type ChatResult struct {
	Message Message
	Usage   ChatUsage
	Model   string
}

type apiUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type completionResponse struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
	Usage *apiUsage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type streamCompletionRequest struct {
	Model         string         `json:"model"`
	Messages      []Message      `json:"messages"`
	Temperature   float64        `json:"temperature"`
	MaxTokens     int            `json:"max_tokens"`
	Stream        bool           `json:"stream"`
	Tools         []Tool         `json:"tools,omitempty"`
	ToolChoice    any            `json:"tool_choice,omitempty"`
	StreamOptions *streamOptions `json:"stream_options,omitempty"`
}

type streamToolCallDelta struct {
	Index    *int   `json:"index,omitempty"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function"`
}

type streamChunk struct {
	Choices []struct {
		Index int `json:"index"`
		Delta struct {
			Role      string                `json:"role,omitempty"`
			Content   string                `json:"content,omitempty"`
			ToolCalls []streamToolCallDelta `json:"tool_calls,omitempty"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason,omitempty"`
	} `json:"choices"`
	Usage *apiUsage `json:"usage,omitempty"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type toolCallAccumulator struct {
	id        string
	typ       string
	name      strings.Builder
	arguments strings.Builder
}

// ChatWithTools 使用给定配置执行一次带工具定义的对话。
// 请求固定携带 stream=true，工具调用参数通过 SSE 增量拼接，最终聚合为完整的 ChatResult。
func (c *ChatClient) ChatWithTools(ctx context.Context, config ChatConfig, messages []Message, tools []Tool, opts ChatOptions) (*ChatResult, error) {
	return c.streamCompletion(ctx, config, messages, tools, opts, opts.OnDelta)
}

// ChatStream 使用给定配置执行一次流式对话，通过 onDelta 回调推送正文增量。
func (c *ChatClient) ChatStream(ctx context.Context, config ChatConfig, messages []Message, opts ChatOptions, onDelta func(string) error) (ChatUsage, error) {
	result, err := c.streamCompletion(ctx, config, messages, nil, opts, onDelta)
	if err != nil {
		return ChatUsage{}, err
	}
	return result.Usage, nil
}

// ChatText 通过流式对话聚合完整文本回答，用于需要一次性拿到全文的场景。
func (c *ChatClient) ChatText(ctx context.Context, config ChatConfig, messages []Message, opts ChatOptions) (string, ChatUsage, error) {
	var builder strings.Builder
	result, err := c.streamCompletion(ctx, config, messages, nil, opts, func(delta string) error {
		builder.WriteString(delta)
		return nil
	})
	if err != nil {
		return "", ChatUsage{}, err
	}
	return strings.TrimSpace(builder.String()), result.Usage, nil
}

func (c *ChatClient) streamCompletion(ctx context.Context, config ChatConfig, messages []Message, tools []Tool, opts ChatOptions, onDelta func(string) error) (*ChatResult, error) {
	config = config.Normalize()
	if err := config.ValidateEndpoint(); err != nil {
		return nil, err
	}

	temperature := config.Temperature
	if opts.Temperature > 0 {
		temperature = opts.Temperature
	}
	maxTokens := config.MaxTokens
	if opts.MaxTokens > 0 {
		maxTokens = opts.MaxTokens
	}
	timeout := time.Duration(config.RequestTimeoutSeconds) * time.Second
	if opts.Timeout > 0 {
		timeout = opts.Timeout
	}
	if timeout <= 0 {
		timeout = 120 * time.Second
	}

	requestBody := streamCompletionRequest{
		Model:         config.Model,
		Messages:      messages,
		Temperature:   temperature,
		MaxTokens:     maxTokens,
		Stream:        true,
		Tools:         tools,
		ToolChoice:    opts.ToolChoice,
		StreamOptions: &streamOptions{IncludeUsage: true},
	}
	body, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("序列化大模型请求失败: %w", err)
	}

	endpoint, err := chatCompletionsEndpoint(config.BaseURL)
	if err != nil {
		return nil, err
	}
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("创建大模型请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("User-Agent", fmt.Sprintf("DMP-AI/%s", constant.Version))
	if config.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+config.APIKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求大模型失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return nil, apiErrorFromBody(resp.StatusCode, responseBody)
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(contentType, "text/event-stream") {
		// 兼容少数忽略 stream 参数、直接返回普通 JSON 的服务端。
		responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
		if readErr != nil {
			return nil, fmt.Errorf("读取大模型响应失败: %w", readErr)
		}
		if len(bytes.TrimSpace(responseBody)) == 0 {
			return nil, fmt.Errorf("大模型响应为空")
		}
		trimmed := bytes.TrimSpace(responseBody)
		if bytes.HasPrefix(trimmed, []byte("data:")) || bytes.HasPrefix(trimmed, []byte(":")) {
			return parseStreamingResponse(bytes.NewReader(responseBody), config.Model, onDelta)
		}
		return parseCompletionResponse(responseBody, config.Model, onDelta)
	}

	return parseStreamingResponse(resp.Body, config.Model, onDelta)
}

func apiErrorFromBody(statusCode int, responseBody []byte) error {
	var apiErr struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(responseBody, &apiErr) == nil && apiErr.Error != nil && apiErr.Error.Message != "" {
		return fmt.Errorf("大模型响应异常 HTTP %d: %s", statusCode, apiErr.Error.Message)
	}
	return fmt.Errorf("大模型响应异常 HTTP %d", statusCode)
}

func parseCompletionResponse(responseBody []byte, model string, onDelta func(string) error) (*ChatResult, error) {
	var result completionResponse
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return nil, fmt.Errorf("解析大模型响应失败: %w", err)
	}
	if result.Error != nil && result.Error.Message != "" {
		return nil, fmt.Errorf("大模型响应异常: %s", result.Error.Message)
	}
	if len(result.Choices) == 0 {
		return nil, fmt.Errorf("大模型响应中没有候选答案")
	}

	message := result.Choices[0].Message
	if message.Role == "" {
		message.Role = "assistant"
	}
	if onDelta != nil && message.Content != "" {
		if err := onDelta(message.Content); err != nil {
			return nil, err
		}
	}

	chatResult := &ChatResult{
		Message: message,
		Model:   model,
	}
	if result.Usage != nil {
		chatResult.Usage = ChatUsage{
			PromptTokens:     result.Usage.PromptTokens,
			CompletionTokens: result.Usage.CompletionTokens,
			TotalTokens:      result.Usage.TotalTokens,
		}
	}
	return chatResult, nil
}

func parseStreamingResponse(body io.Reader, model string, onDelta func(string) error) (*ChatResult, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)

	var (
		dataLines  []string
		content    strings.Builder
		toolCalls  = make(map[int]*toolCallAccumulator)
		idToIndex  = make(map[string]int)
		usage      ChatUsage
		result     = &ChatResult{Model: model}
		sawChoice  bool
		sawData    bool
		lastIndex  = -1
		nextIndex  = 0
		streamDone bool
	)

	processPayload := func(payload string) (bool, error) {
		payload = strings.TrimSpace(payload)
		if payload == "" {
			return false, nil
		}
		if payload == "[DONE]" {
			return true, nil
		}
		sawData = true

		var chunk streamChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return false, fmt.Errorf("解析大模型流式响应失败: %w", err)
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return false, fmt.Errorf("大模型响应异常: %s", chunk.Error.Message)
		}
		if chunk.Usage != nil {
			usage = ChatUsage{
				PromptTokens:     chunk.Usage.PromptTokens,
				CompletionTokens: chunk.Usage.CompletionTokens,
				TotalTokens:      chunk.Usage.TotalTokens,
			}
		}
		for _, choice := range chunk.Choices {
			sawChoice = true
			if choice.Delta.Content != "" {
				content.WriteString(choice.Delta.Content)
				if onDelta != nil {
					if err := onDelta(choice.Delta.Content); err != nil {
						return false, err
					}
				}
			}
			for _, tc := range choice.Delta.ToolCalls {
				index := lastIndex
				switch {
				case tc.Index != nil:
					index = *tc.Index
				case tc.ID != "":
					if existing, ok := idToIndex[tc.ID]; ok {
						index = existing
					} else {
						index = nextIndex
						nextIndex++
					}
				case index < 0:
					index = nextIndex
					nextIndex++
				}
				if index >= nextIndex {
					nextIndex = index + 1
				}
				lastIndex = index
				if tc.ID != "" {
					idToIndex[tc.ID] = index
				}

				acc := toolCalls[index]
				if acc == nil {
					acc = &toolCallAccumulator{}
					toolCalls[index] = acc
				}
				if tc.ID != "" {
					acc.id = tc.ID
				}
				if tc.Type != "" {
					acc.typ = tc.Type
				}
				if tc.Function.Name != "" {
					acc.name.WriteString(tc.Function.Name)
				}
				if tc.Function.Arguments != "" {
					acc.arguments.WriteString(tc.Function.Arguments)
				}
			}
		}
		return false, nil
	}

	processBuffered := func() (bool, error) {
		if len(dataLines) == 0 {
			return false, nil
		}
		payload := strings.Join(dataLines, "\n")
		dataLines = nil
		return processPayload(payload)
	}

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			done, err := processBuffered()
			if err != nil {
				return nil, err
			}
			if done {
				streamDone = true
				break
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "data:") {
			value := strings.TrimPrefix(line, "data:")
			if strings.HasPrefix(value, " ") {
				value = value[1:]
			}
			dataLines = append(dataLines, value)
		}
	}
	if !streamDone {
		done, err := processBuffered()
		if err != nil {
			return nil, err
		}
		if done {
			streamDone = true
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取大模型流式响应失败: %w", err)
	}
	if !sawData && !sawChoice {
		return nil, fmt.Errorf("大模型流式响应为空")
	}

	result.Message.Role = "assistant"
	result.Message.Content = content.String()
	indices := make([]int, 0, len(toolCalls))
	for index := range toolCalls {
		indices = append(indices, index)
	}
	sort.Ints(indices)
	for _, index := range indices {
		acc := toolCalls[index]
		if acc == nil {
			continue
		}
		call := ToolCall{ID: acc.id, Type: acc.typ}
		if call.Type == "" {
			call.Type = "function"
		}
		call.Function.Name = acc.name.String()
		call.Function.Arguments = acc.arguments.String()
		result.Message.ToolCalls = append(result.Message.ToolCalls, call)
	}
	result.Usage = usage
	return result, nil
}
