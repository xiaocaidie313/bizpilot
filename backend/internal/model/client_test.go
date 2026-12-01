package model

import (
	"bizpilot/agent/llm"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func input() types.ChatInput {
	return types.ChatInput{Messages: []llm.Message{{Role: "user", Content: "你好"}}, Stream: true}
}
func configured(t *testing.T, server *httptest.Server, timeout time.Duration) *Client {
	t.Helper()
	client, err := New(llm.Config{BaseURL: server.URL + "/v1/", APIKey: "test-secret", Model: "configured-model", Timeout: timeout})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// SSE 解析----注释、CRLF、多行 data 和 usage-only 事件都能读取
func TestStreamFrames(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-secret" || r.Header.Get("Accept") != "text/event-stream" {
			t.Error("upstream headers or path mismatch")
		}
		var body struct {
			Model       string   `json:"model"`
			Stream      bool     `json:"stream"`
			MaxTokens   int      `json:"max_tokens"`
			Temperature *float64 `json:"temperature"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Model != "configured-model" || !body.Stream || body.MaxTokens != 10 || body.Temperature == nil || *body.Temperature != 0 {
			t.Error("configured model or generation settings were lost")
		}
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		_, _ = io.WriteString(w, ": hello\r\nevent: ping\r\n\r\ndata: {\r\ndata: \"choices\":[{\"delta\":{\"reasoning_content\":\"想一想\"}}]\r\ndata: }\r\n\r\ndata: {\"choices\":[{\"delta\":{\"content\":\"你好\"},\"finish_reason\":\"stop\"}]}\n\ndata: {\"choices\":[],\"usage\":{\"total_tokens\":12}}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	client := configured(t, server, time.Second)
	in := input()
	zero := 0.0
	in.Temperature = &zero
	in.MaxTokens = 10
	stream, err := client.OpenStream(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	var frames []string
	for {
		frame, e := stream.Next()
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		if strings.Contains(string(frame), "\n") {
			t.Fatal("multiline JSON must be compacted before forwarding")
		}
		frames = append(frames, string(frame))
	}
	if len(frames) != 3 || !strings.Contains(frames[0], "reasoning_content") || !strings.Contains(frames[1], "你好") || !strings.Contains(frames[2], "usage") {
		t.Fatalf("unexpected frames: %v", frames)
	}
}

func TestStreamFailureModes(t *testing.T) {
	for _, test := range []struct {
		name, contentType, body string
		status                  int
		want                    error
		atOpen                  bool
	}{
		{"http error", "application/json", `{"error":{"message":"test-secret"}}`, 401, &types.ModelHTTPError{Status: 401}, true},
		{"not SSE", "application/json", `{"choices":[]}`, 200, types.ErrModelProtocol, true},
		{"invalid JSON", "text/event-stream", "data: invalid\n\n", 200, types.ErrModelProtocol, false},
		{"error event", "text/event-stream", "event: error\ndata: {\"error\":{\"message\":\"test-secret\"}}\n\n", 200, types.ErrModelProtocol, false},
		{"truncated", "text/event-stream", "data: {\"choices\":[]}\n\n", 200, io.ErrUnexpectedEOF, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", test.contentType)
				w.WriteHeader(test.status)
				_, _ = io.WriteString(w, test.body)
			}))
			defer server.Close()
			stream, err := configured(t, server, time.Second).OpenStream(context.Background(), input())
			if !test.atOpen {
				if err != nil {
					t.Fatal(err)
				}
				defer stream.Close()
				for {
					_, err = stream.Next()
					if err != nil {
						break
					}
				}
			}
			if strings.Contains(errString(err), "test-secret") {
				t.Fatal("upstream secret leaked into an error")
			}
			var httpErr *types.ModelHTTPError
			if errors.As(test.want, &httpErr) {
				var actual *types.ModelHTTPError
				if !errors.As(err, &actual) || actual.Status != httpErr.Status {
					t.Fatalf("wrong upstream error: %v", err)
				}
			} else if !errors.Is(err, test.want) {
				t.Fatalf("expected %v, got %v", test.want, err)
			}
		})
	}
}
func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestStreamTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body); <-r.Context().Done() }))
	defer server.Close()
	_, err := configured(t, server, 30*time.Millisecond).OpenStream(context.Background(), input())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline cause lost: %v", err)
	}
}
func TestLoadAgentEnvironment(t *testing.T) {
	for _, key := range []string{"LLM_BASE_URL", "LLM_API_KEY", "LLM_MODEL", "LLM_TIMEOUT"} {
		t.Setenv(key, "")
	} // godotenv 不覆盖已有变量，包括空值
	for _, key := range []string{"LLM_BASE_URL", "LLM_API_KEY", "LLM_MODEL", "LLM_TIMEOUT"} {
		_ = os.Unsetenv(key)
	}
	path := filepath.Join(t.TempDir(), "agent.env")
	if err := os.WriteFile(path, []byte("LLM_BASE_URL=http://localhost:1234/v1\nLLM_API_KEY=private-key\nLLM_MODEL=file-model\nLLM_TIMEOUT=2s\n"), 0600); err != nil {
		t.Fatal(err)
	}
	client, err := NewFromEnv(path)
	if err != nil {
		t.Fatal(err)
	}
	if client.model != "file-model" || client.timeout != 2*time.Second {
		t.Fatal("agent configuration was not loaded")
	}
	t.Setenv("LLM_MODEL", "environment-model")
	client, err = NewFromEnv(path)
	if err != nil || client.model != "environment-model" {
		t.Fatal("existing environment should take precedence")
	}
}
