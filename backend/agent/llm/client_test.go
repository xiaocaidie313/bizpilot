package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := NewClient(Config{BaseURL: server.URL + "/v1/", APIKey: "test-key", Model: "test-model"})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func chatInput() ChatRequest {
	return ChatRequest{Messages: []Message{{Role: RoleUser, Content: "你好"}}}
}

func TestChatProtocol(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("missing auth or JSON content type")
		}
		var payload struct {
			Model string `json:"model"`
			ChatRequest
			Stream bool `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if payload.Model != "test-model" || payload.Stream || len(payload.Messages) != 2 || payload.Messages[1].Content != "你好" || payload.MaxTokens != 100 || payload.Temperature == nil || *payload.Temperature != 0 {
			t.Errorf("unexpected payload: %+v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"chat-1","model":"test-model","choices":[{"index":0,"message":{"role":"assistant","content":"你好！"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}`)
	})
	temperature := 0.0
	response, err := client.Chat(context.Background(), ChatRequest{
		Messages:    []Message{{Role: RoleSystem, Content: "用中文回答"}, {Role: RoleUser, Content: "你好"}},
		Temperature: &temperature, MaxTokens: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.ID != "chat-1" || response.Choices[0].Message.Content != "你好！" || response.Usage.TotalTokens != 12 || response.Choices[0].FinishReason != "stop" {
		t.Fatalf("unexpected response: %+v", response)
	}
}

func TestChatProviderErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body, message string
		status              int
	}{
		{"unauthorized", `{"error":{"message":"invalid key","type":"authentication_error","code":401}}`, "invalid key", 401},
		{"rate limit", `{"error":{"message":"slow down","code":"rate_limit"}}`, "slow down", 429},
		{"gateway HTML", "<html>gateway failed</html>", "Bad Gateway", 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Request-ID", "request-1")
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			})
			_, err := client.Chat(context.Background(), chatInput())
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != tc.status || apiErr.Message != tc.message || apiErr.RequestID != "request-1" {
				t.Fatalf("unexpected API error: %v", err)
			}
		})
	}
}

func TestChatInvalidResponse(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"invalid JSON", "not json", "decode response"},
		{"no choices", `{"choices":[]}`, "no choices"},
		{"too large", strings.Repeat(" ", maxResponseBytes+1), "response exceeds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, tc.body) })
			_, err := client.Chat(context.Background(), chatInput())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

func TestChatCancellationAndTimeout(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		// Read the body so the server observes a disconnected client promptly.
		io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Chat(ctx, chatInput()); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	client.timeout = 100 * time.Millisecond
	if _, err := client.Chat(context.Background(), chatInput()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected configured timeout, got %v", err)
	}
	client.timeout = time.Minute
	ctx, cancel = context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := client.Chat(ctx, chatInput()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected caller deadline, got %v", err)
	}
}

func TestInvalidConfigAndInput(t *testing.T) {
	valid := Config{BaseURL: "https://example.com/v1", APIKey: "key", Model: "model"}
	for _, change := range []func(*Config){
		func(c *Config) { c.BaseURL = "" },
		func(c *Config) { c.BaseURL = "https://user:password@example.com" },
		func(c *Config) { c.BaseURL = "https://example.com?key=secret" },
		func(c *Config) { c.APIKey = "" },
		func(c *Config) { c.APIKey = "key\r\nheader" },
		func(c *Config) { c.Model = " " },
		func(c *Config) { c.Timeout = -time.Second },
	} {
		cfg := valid
		change(&cfg)
		if _, err := NewClient(cfg); err == nil {
			t.Fatal("expected invalid config to be rejected")
		}
	}
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) { t.Error("invalid input reached server") })
	negative := -0.1
	for _, input := range []ChatRequest{
		{},
		{Messages: []Message{{Role: "tool", Content: "test"}}},
		{Messages: []Message{{Role: RoleUser, Content: " "}}},
		{Messages: chatInput().Messages, MaxTokens: -1},
		{Messages: chatInput().Messages, Temperature: &negative},
	} {
		if _, err := client.Chat(context.Background(), input); err == nil {
			t.Fatal("expected invalid input to be rejected")
		}
	}
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("LLM_BASE_URL", " https://example.com/v1 ")
	t.Setenv("LLM_API_KEY", "test-key")
	t.Setenv("LLM_MODEL", "test-model")
	t.Setenv("LLM_TIMEOUT", "")
	cfg, err := ConfigFromEnv()
	if err != nil || cfg.Timeout != defaultTimeout || cfg.BaseURL != "https://example.com/v1" || cfg.APIKey != "test-key" || cfg.Model != "test-model" {
		t.Fatalf("unexpected config: %+v, %v", cfg, err)
	}
	t.Setenv("LLM_TIMEOUT", "2m")
	if cfg, err = ConfigFromEnv(); err != nil || cfg.Timeout != 2*time.Minute {
		t.Fatalf("unexpected timeout: %s, %v", cfg.Timeout, err)
	}
	for _, value := range []string{"bad", "0s", "-1s"} {
		t.Setenv("LLM_TIMEOUT", value)
		if _, err := ConfigFromEnv(); err == nil {
			t.Fatalf("expected invalid timeout %q to be rejected", value)
		}
	}
}
