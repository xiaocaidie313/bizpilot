package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/types"
	"errors"
	"fmt"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestPersistentAgentFailureClassification(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code string
	}{
		{inventory.ErrEmptyResponse, "AGENT_EMPTY_RESPONSE"},
		{inventory.ErrOutputTruncated, "AGENT_OUTPUT_TRUNCATED"},
		{inventory.ErrInvalidResponse, "AGENT_INVALID_RESPONSE"},
		{&inventory.LimitError{Resource: "model_requests"}, "AGENT_LIMIT_REACHED"},
		{&inventory.ProviderError{Status: 402}, "MODEL_INSUFFICIENT_BALANCE"},
		{&inventory.ProviderError{Status: 429}, "MODEL_RATE_LIMITED"},
	} {
		var business *types.BusinessError
		if !errors.As(ChatError(fmt.Errorf("wrapped: %w", tc.err)), &business) || business.Code != tc.code {
			t.Fatalf("wanted %s: %v", tc.code, business)
		}
	}
}

func TestStoredModelMessageRetainsFinishReasonWithoutReasoning(t *testing.T) {
	message := cleanModelMessage(&schema.Message{Role: schema.Assistant, ReasoningContent: "private", Extra: map[string]any{"secret": "private"}, ResponseMeta: &schema.ResponseMeta{FinishReason: "length", Usage: &schema.TokenUsage{CompletionTokens: 2048}}})
	if message.ReasoningContent != "" || message.Extra != nil || message.ResponseMeta == nil || message.ResponseMeta.FinishReason != "length" || message.ResponseMeta.Usage.CompletionTokens != 2048 {
		t.Fatal("unsafe or incomplete stored response metadata", message)
	}
}
