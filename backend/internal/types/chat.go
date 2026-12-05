package types

import (
	"bizpilot/agent/llm"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// 聊天请求----多轮对话由调用方携带完整 messages
type ChatInput struct {
	Messages      []llm.Message      `json:"messages"`
	Temperature   *float64           `json:"temperature,omitempty"`
	MaxTokens     int                `json:"max_tokens,omitempty"`
	Stream        bool               `json:"stream,omitempty"`
	StreamOptions *ChatStreamOptions `json:"stream_options,omitempty"`
}
type ChatStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

// ShopChatInput matches the workspace's POST SSE payload. History remains
// client-owned; conversation_id is a correlation label, not stored history.
type ShopChatInput struct {
	ChatInput
	Context        ChatContext     `json:"context"`
	ConversationID json.RawMessage `json:"conversation_id,omitempty"`
}

type ChatContext struct {
	Page                  string                  `json:"page,omitempty"`
	Entity                *PageEntity             `json:"entity,omitempty"`
	SelectedDecisionID    *uint                   `json:"selected_decision_id,omitempty"`
	SelectedTopicID       *uint                   `json:"selected_topic_id,omitempty"`
	SelectedSKUID         *uint                   `json:"selected_sku_id,omitempty"`
	RelatedOpportunityID  *uint                   `json:"related_opportunity_id,omitempty"`
	Simulation            *PageSimulation         `json:"simulation,omitempty"`
	ShopID                uint                    `json:"shop_id"`
	Module                string                  `json:"module"`
	Path                  string                  `json:"path"`
	InventorySignal       *InventorySignalContext `json:"inventory_signal,omitempty"`
	SelectedProductID     *uint                   `json:"selected_product_id,omitempty"`
	SelectedOpportunityID *uint                   `json:"selected_opportunity_id,omitempty"`
	SelectedTaskID        *uint                   `json:"selected_task_id,omitempty"`
	DateRange             *ChatDateRange          `json:"date_range,omitempty"`
	Filters               map[string]string       `json:"filters,omitempty"`
}
type ChatDateRange struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

func (in ChatInput) LLMRequest() llm.ChatRequest {
	return llm.ChatRequest{Messages: in.Messages, Temperature: in.Temperature, MaxTokens: in.MaxTokens}
}

// 模型边界----服务层不依赖 HTTP 连接和 SSE 解析
type ChatModel interface {
	Chat(context.Context, llm.ChatRequest) (*llm.ChatResponse, error)
	OpenStream(context.Context, ChatInput) (ChatStream, error)
}
type ChatStream interface {
	Next() (json.RawMessage, error)
	Close() error
}
type ModelHTTPError struct{ Status int }

func (e *ModelHTTPError) Error() string {
	return fmt.Sprintf("model provider returned HTTP %d", e.Status)
}

var ErrModelProtocol = errors.New("invalid model stream response")
