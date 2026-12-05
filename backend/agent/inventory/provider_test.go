package inventory

import (
	"bizpilot/agent/llm"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"
)

func TestStreamingProviderStatusRemainsTypedThroughRunner(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(402)
		fmt.Fprint(w, `{"error":{"message":"private provider diagnostic","type":"billing"}}`)
	}))
	defer upstream.Close()
	chat, err := NewModel(context.Background(), llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "fixture", Model: "fixture", Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, err = chat.Stream(context.Background(), []*schema.Message{schema.UserMessage("test")})
	var provider *ProviderError
	if !errors.As(err, &provider) || provider.Status != 402 {
		t.Fatalf("opening: %T %v", err, err)
	}
	request := queryInput()
	request.Trace, request.Streaming = true, true
	err = Run(context.Background(), chat, request, nil, func(Event) error { return nil })
	if !errors.As(err, &provider) || provider.Status != 402 {
		t.Fatalf("runner: %T %v", err, err)
	}
}
