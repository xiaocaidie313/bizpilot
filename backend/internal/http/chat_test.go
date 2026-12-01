package http

import (
	"bizpilot/agent/llm"
	"bizpilot/internal/model"
	"bizpilot/internal/service"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func chatRouter(t *testing.T, upstream *httptest.Server, timeout time.Duration) *httptest.Server {
	t.Helper()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "secret-provider-key", Model: "server-model", Timeout: timeout})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(NewRouter(service.New(nil, client)))
	t.Cleanup(server.Close)
	return server
}
func postChat(t *testing.T, base, body string) *http.Response {
	t.Helper()
	response, err := http.Post(base+"/api/v1/chat/completions", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return response
}
func TestChatNonStreaming(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&body)
		if string(body["stream"]) != "false" || string(body["model"]) != `"server-model"` {
			t.Error("not using configured non-streaming model")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"chat-1","model":"server-model","choices":[{"index":0,"message":{"role":"assistant","content":"你好"},"finish_reason":"stop"}],"usage":{"total_tokens":9}}`)
	}))
	defer upstream.Close()
	backend := chatRouter(t, upstream, time.Second)
	response := postChat(t, backend.URL, `{"messages":[{"role":"user","content":"你好"}]}`)
	defer response.Body.Close()
	var result llm.ChatResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 || len(result.Choices) != 1 || result.Choices[0].Message.Content != "你好" {
		t.Fatalf("unexpected response: %+v", result)
	}
}

// 真正的增量输出----上游还没结束时，客户端已经收到第一块
func TestChatStreamsBeforeUpstreamCompletes(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"第一块\"}}]}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"第二块\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer upstream.Close()
	defer close(release)
	backend := chatRouter(t, upstream, 2*time.Second)
	response := postChat(t, backend.URL, `{"messages":[{"role":"user","content":"开始"}],"stream":true}`)
	defer response.Body.Close()
	if response.StatusCode != 200 || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") || response.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatal("SSE headers missing")
	}
	reader := bufio.NewReader(response.Body)
	first, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(first, "第一块") {
		t.Fatalf("first chunk was buffered: %q %v", first, err)
	}
	release <- struct{}{}
	rest, err := io.ReadAll(reader)
	if err != nil || !bytes.Contains(rest, []byte("第二块")) || !bytes.Contains(rest, []byte("data: [DONE]")) {
		t.Fatalf("stream did not complete: %s %v", rest, err)
	}
}

func TestChatClientDisconnectCancelsProvider(t *testing.T) {
	canceled := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"开始\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(canceled)
	}))
	defer upstream.Close()
	backend := chatRouter(t, upstream, 2*time.Second)
	response := postChat(t, backend.URL, `{"messages":[{"role":"user","content":"开始"}],"stream":true}`)
	_, _ = bufio.NewReader(response.Body).ReadString('\n')
	_ = response.Body.Close()
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("provider request was not canceled")
	}
}

func TestChatErrors(t *testing.T) {
	for _, test := range []struct {
		name       string
		status     int
		body       string
		wantStatus int
		code       string
	}{
		{"authentication", 401, `{"error":{"message":"secret-provider-key"}}`, 502, "MODEL_CONFIGURATION_ERROR"},
		{"insufficient balance", 402, `{"code":30001,"message":"secret-provider-key"}`, 402, "MODEL_INSUFFICIENT_BALANCE"},
		{"rate limit", 429, `{"error":{"message":"secret-provider-key"}}`, 429, "MODEL_RATE_LIMITED"},
		{"stream truncation", 200, "data: {\"choices\":[{\"delta\":{\"content\":\"一半\"}}]}\n\n", 200, "MODEL_STREAM_INTERRUPTED"},
	} {
		t.Run(test.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if test.status == 200 {
					w.Header().Set("Content-Type", "text/event-stream")
				} else {
					w.Header().Set("Content-Type", "application/json")
				}
				w.WriteHeader(test.status)
				_, _ = io.WriteString(w, test.body)
			}))
			defer upstream.Close()
			backend := chatRouter(t, upstream, time.Second)
			response := postChat(t, backend.URL, `{"messages":[{"role":"user","content":"开始"}],"stream":true}`)
			defer response.Body.Close()
			body, _ := io.ReadAll(response.Body)
			if response.StatusCode != test.wantStatus || !bytes.Contains(body, []byte(test.code)) || bytes.Contains(body, []byte("secret-provider-key")) {
				t.Fatalf("wrong or leaking error: status=%d body=%s", response.StatusCode, body)
			}
			if test.status == 200 {
				if !bytes.Contains(body, []byte("event: error")) || bytes.Contains(body, []byte("data: [DONE]")) {
					t.Fatal("truncated stream should have an error event without DONE")
				}
			} else if !strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
				t.Fatal("pre-stream errors must remain JSON")
			}
		})
	}
}

func TestChatValidationAndMissingModel(t *testing.T) {
	router := NewRouter(service.New(nil))
	for _, body := range []string{`{"messages":[]}`, `{"messages":[{"role":"tool","content":"x"}]}`, `{"messages":[{"role":"user","content":" "}]}`, `{"messages":[{"role":"user","content":"x"}],"max_tokens":-1}`, `{"messages":[{"role":"user","content":"x"}],"temperature":3}`, `{"messages":[{"role":"user","content":"x"}],"model":"caller-model"}`} {
		result := request(router, "POST", "/api/v1/chat/completions", []byte(body), "")
		if result.Code != 400 {
			t.Fatalf("expected bad input: %s", result.Body.String())
		}
	}
	result := request(router, "POST", "/api/v1/chat/completions", []byte(`{"messages":[{"role":"user","content":"x"}],"stream":true}`), "")
	if result.Code != 503 || !strings.Contains(result.Body.String(), "MODEL_NOT_CONFIGURED") {
		t.Fatalf("unconfigured model: %s", result.Body.String())
	}
}

// 真实模型联调----只在显式启用时读取配置并发送极短对话
func TestLiveChat(t *testing.T) {
	if os.Getenv("BIZPILOT_LIVE_MODEL_TEST") != "1" {
		t.Skip("set BIZPILOT_LIVE_MODEL_TEST=1 for an opt-in live check")
	}
	client, err := model.NewFromEnv(os.Getenv("AGENT_ENV_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	backend := httptest.NewServer(NewRouter(service.New(nil, client)))
	defer backend.Close()
	request, err := http.NewRequestWithContext(context.Background(), "POST", backend.URL+"/api/v1/chat/completions", strings.NewReader(`{"messages":[{"role":"user","content":"只回复OK"}],"stream":true,"max_tokens":16}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		raw, _ := io.ReadAll(response.Body)
		t.Fatalf("model connection failed: HTTP %d %s", response.StatusCode, raw)
	}
	scanner := bufio.NewScanner(response.Body)
	chunks, content := 0, 0
	done := false
	for scanner.Scan() {
		line := scanner.Text()
		if line == "event: error" {
			t.Fatal("live stream returned error event")
		}
		if line == "data: [DONE]" {
			done = true
			break
		}
		if strings.HasPrefix(line, "data: ") {
			var value struct {
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
				} `json:"choices"`
			}
			if err = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &value); err != nil {
				t.Fatal(err)
			}
			chunks++
			for _, choice := range value.Choices {
				content += len(choice.Delta.Content)
			}
		}
	}
	if err = scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if !done || chunks == 0 || content == 0 {
		t.Fatalf("incomplete live stream: chunks=%d content_bytes=%d done=%t", chunks, content, done)
	}
	t.Logf("live SSE verified: chunks=%d content_bytes=%d DONE=%t", chunks, content, done)
}
