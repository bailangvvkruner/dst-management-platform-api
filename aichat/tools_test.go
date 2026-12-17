package aichat

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testChatConfig(serverURL string) ChatConfig {
	return ChatConfig{
		BaseURL:               serverURL,
		Model:                 "test-model",
		Temperature:           0.2,
		MaxTokens:             128,
		RequestTimeoutSeconds: 5,
	}
}

func decodeRequestBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read request body: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	return payload
}

func assertStreamRequest(t *testing.T, payload map[string]any) {
	t.Helper()
	if stream, ok := payload["stream"].(bool); !ok || !stream {
		t.Fatalf("expected stream=true, got %#v", payload["stream"])
	}
	options, ok := payload["stream_options"].(map[string]any)
	if !ok || options["include_usage"] != true {
		t.Fatalf("expected stream_options.include_usage=true, got %#v", payload["stream_options"])
	}
}

func sseData(w http.ResponseWriter, payload string) {
	_, _ = io.WriteString(w, "data: "+payload+"\n\n")
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

func TestChatWithToolsUsesStreamingAndAssemblesToolCalls(t *testing.T) {
	var requestPayload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Accept"); got != "text/event-stream" {
			t.Errorf("unexpected Accept header: %s", got)
		}
		requestPayload = decodeRequestBody(t, r)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		sseData(w, `{"choices":[{"index":0,"delta":{"role":"assistant","content":"排查中"}}]}`)
		sseData(w, `{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"get_logs","arguments":"{\"room"}}]}}]}`)
		sseData(w, `{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"ID\":1}"}}]}}]}`)
		sseData(w, `{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`)
		sseData(w, `[DONE]`)
	}))
	defer server.Close()

	var contentDeltas []string
	result, err := NewChatClient().ChatWithTools(
		context.Background(),
		testChatConfig(server.URL+"/v1"),
		[]Message{{Role: "user", Content: "检查日志"}},
		[]Tool{{Type: "function", Function: ToolFunction{Name: "get_logs", Description: "get logs", Parameters: json.RawMessage(`{"type":"object"}`)}}},
		ChatOptions{Temperature: 0.2, MaxTokens: 256, Timeout: 5 * time.Second, ToolChoice: "auto", OnDelta: func(delta string) error {
			contentDeltas = append(contentDeltas, delta)
			return nil
		}},
	)
	if err != nil {
		t.Fatalf("ChatWithTools failed: %v", err)
	}
	assertStreamRequest(t, requestPayload)
	if _, ok := requestPayload["tools"]; !ok {
		t.Fatalf("expected tools in request, got %#v", requestPayload)
	}
	if result.Message.Content != "排查中" {
		t.Fatalf("unexpected content: %q", result.Message.Content)
	}
	if len(result.Message.ToolCalls) != 1 {
		t.Fatalf("expected one tool call, got %#v", result.Message.ToolCalls)
	}
	call := result.Message.ToolCalls[0]
	if call.ID != "call_1" || call.Type != "function" || call.Function.Name != "get_logs" || call.Function.Arguments != `{"roomID":1}` {
		t.Fatalf("unexpected tool call: %#v", call)
	}
	if result.Usage.PromptTokens != 10 || result.Usage.CompletionTokens != 5 || result.Usage.TotalTokens != 15 {
		t.Fatalf("unexpected usage: %#v", result.Usage)
	}
	if result.Model != "test-model" {
		t.Fatalf("unexpected model: %q", result.Model)
	}
	if strings.Join(contentDeltas, "") != "排查中" {
		t.Fatalf("unexpected content deltas: %#v", contentDeltas)
	}
}

func TestChatTextStreamsAndCombinesContent(t *testing.T) {
	var requestPayload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestPayload = decodeRequestBody(t, r)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		sseData(w, `{"choices":[{"index":0,"delta":{"content":"你"}}]}`)
		sseData(w, `{"choices":[{"index":0,"delta":{"content":"好"}}]}`)
		sseData(w, `{"choices":[],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`)
		sseData(w, `[DONE]`)
	}))
	defer server.Close()

	text, usage, err := NewChatClient().ChatText(context.Background(), testChatConfig(server.URL), []Message{{Role: "user", Content: "hi"}}, ChatOptions{})
	if err != nil {
		t.Fatalf("ChatText failed: %v", err)
	}
	assertStreamRequest(t, requestPayload)
	if text != "你好" {
		t.Fatalf("unexpected text: %q", text)
	}
	if usage.TotalTokens != 5 {
		t.Fatalf("unexpected usage: %#v", usage)
	}
}

func TestChatStreamReturnsUsageAndDeltas(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertStreamRequest(t, decodeRequestBody(t, r))
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		sseData(w, `{"choices":[{"index":0,"delta":{"content":"第一条"}}]}`)
		sseData(w, `{"choices":[{"index":0,"delta":{"content":"第二条"}}]}`)
		sseData(w, `{"choices":[],"usage":{"prompt_tokens":4,"completion_tokens":6,"total_tokens":10}}`)
		sseData(w, `[DONE]`)
	}))
	defer server.Close()

	var deltas []string
	usage, err := NewChatClient().ChatStream(context.Background(), testChatConfig(server.URL), []Message{{Role: "user", Content: "hi"}}, ChatOptions{}, func(delta string) error {
		deltas = append(deltas, delta)
		return nil
	})
	if err != nil {
		t.Fatalf("ChatStream failed: %v", err)
	}
	if strings.Join(deltas, "") != "第一条第二条" {
		t.Fatalf("unexpected deltas: %#v", deltas)
	}
	if usage.TotalTokens != 10 {
		t.Fatalf("unexpected usage: %#v", usage)
	}
}

func TestChatWithToolsStreamError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertStreamRequest(t, decodeRequestBody(t, r))
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		sseData(w, `{"error":{"message":"quota exceeded"}}`)
	}))
	defer server.Close()

	_, err := NewChatClient().ChatWithTools(context.Background(), testChatConfig(server.URL), []Message{{Role: "user", Content: "hi"}}, nil, ChatOptions{})
	if err == nil || !strings.Contains(err.Error(), "quota exceeded") {
		t.Fatalf("expected stream error, got %v", err)
	}
}

func TestChatWithToolsAcceptsJSONFallback(t *testing.T) {
	var requestPayload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestPayload = decodeRequestBody(t, r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"fallback"}}],"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`)
	}))
	defer server.Close()

	result, err := NewChatClient().ChatWithTools(context.Background(), testChatConfig(server.URL), []Message{{Role: "user", Content: "hi"}}, nil, ChatOptions{})
	if err != nil {
		t.Fatalf("fallback failed: %v", err)
	}
	assertStreamRequest(t, requestPayload)
	if result.Message.Content != "fallback" || result.Usage.TotalTokens != 3 {
		t.Fatalf("unexpected fallback result: %#v", result)
	}
}
