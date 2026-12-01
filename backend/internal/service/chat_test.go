package service

import (
	"bizpilot/agent/llm"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestShopChatPayloadValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*types.ShopChatInput)
		code   string
	}{
		{"first turn", func(*types.ShopChatInput) {}, "MODEL_NOT_CONFIGURED"},
		{"string conversation", func(in *types.ShopChatInput) { in.ConversationID = json.RawMessage(`"chat-123"`) }, "MODEL_NOT_CONFIGURED"},
		{"numeric conversation", func(in *types.ShopChatInput) { in.ConversationID = json.RawMessage(`123`) }, "MODEL_NOT_CONFIGURED"},
		{"wrong shop", func(in *types.ShopChatInput) { in.Context.ShopID = 2 }, "INVALID_ARGUMENT"},
		{"non-stream", func(in *types.ShopChatInput) { in.Stream = false }, "INVALID_ARGUMENT"},
		{"empty module", func(in *types.ShopChatInput) { in.Context.Module = "" }, "INVALID_ARGUMENT"},
		{"bad path", func(in *types.ShopChatInput) { in.Context.Path = "sales" }, "INVALID_ARGUMENT"},
		{"null conversation", func(in *types.ShopChatInput) { in.ConversationID = json.RawMessage(`null`) }, "INVALID_ARGUMENT"},
		{"object conversation", func(in *types.ShopChatInput) { in.ConversationID = json.RawMessage(`{}`) }, "INVALID_ARGUMENT"},
		{"empty conversation", func(in *types.ShopChatInput) { in.ConversationID = json.RawMessage(`" "`) }, "INVALID_ARGUMENT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := types.ShopChatInput{ChatInput: types.ChatInput{Stream: true, Messages: []llm.Message{{Role: "user", Content: "你好"}}}, Context: types.ChatContext{ShopID: 1, Module: "sales", Path: "/sales"}}
			tc.change(&in)
			_, _, err := New(nil).OpenShopChatStream(context.Background(), 1, in)
			var business *types.BusinessError
			if !errors.As(err, &business) || business.Code != tc.code {
				t.Fatalf("want %s, got %v", tc.code, err)
			}
		})
	}
}
