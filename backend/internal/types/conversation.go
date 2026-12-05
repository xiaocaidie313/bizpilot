package types

import (
	"encoding/json"
	"time"
)

type Conversation struct {
	OwnerID     uint      `gorm:"not null;default:0;uniqueIndex:conversation_scope" json:"owner_id,omitempty"`
	ScopeType   string    `gorm:"not null;default:legacy;uniqueIndex:conversation_scope" json:"scope_type"`
	ScopeID     *uint     `gorm:"uniqueIndex:conversation_scope" json:"scope_id"`
	ID          uint      `gorm:"primaryKey" json:"id"`
	ShopID      uint      `gorm:"index;not null;uniqueIndex:conversation_scope" json:"shop_id"`
	Shop        Shop      `gorm:"foreignKey:ShopID" json:"-"`
	Title       string    `json:"title"`
	NextSeq     int64     `json:"next_seq"`
	ActiveRunID *uint     `json:"active_run_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `gorm:"index" json:"updated_at"`
}
type ConversationInput struct {
	ScopeType string `json:"scope_type,omitempty"`
	ScopeID   *uint  `json:"scope_id,omitempty"`
	Title     string `json:"title"`
}
type ConversationMessage struct {
	ID             uint         `gorm:"primaryKey" json:"id"`
	ConversationID uint         `gorm:"index;uniqueIndex:conversation_message_seq" json:"conversation_id"`
	Conversation   Conversation `gorm:"foreignKey:ConversationID" json:"-"`
	Seq            int64        `gorm:"uniqueIndex:conversation_message_seq" json:"seq"`
	RunID          uint         `gorm:"index" json:"run_id"`
	Role           string       `json:"role"`
	ContentJSON    string       `gorm:"type:text" json:"-"`
	CreatedAt      time.Time    `json:"created_at"`
}
type ConversationMessageView struct {
	ID             uint            `json:"id"`
	ConversationID uint            `json:"conversation_id"`
	Seq            int64           `json:"seq"`
	RunID          uint            `json:"run_id"`
	Role           string          `json:"role"`
	ContentJSON    json.RawMessage `json:"content_json"`
	CreatedAt      time.Time       `json:"created_at"`
}
type AgentRun struct {
	ID               uint         `gorm:"primaryKey" json:"id"`
	ShopID           uint         `gorm:"index" json:"shop_id"`
	ConversationID   uint         `gorm:"index;uniqueIndex:conversation_request" json:"conversation_id"`
	Conversation     Conversation `gorm:"foreignKey:ConversationID" json:"-"`
	ClientRequestID  string       `gorm:"size:128;uniqueIndex:conversation_request" json:"client_request_id"`
	RequestHash      string       `json:"-"`
	UserMessageID    uint         `json:"user_message_id"`
	RetryOfRunID     *uint        `json:"retry_of_run_id"`
	Status           string       `gorm:"index" json:"status"`
	Model            string       `json:"model"`
	ContextJSON      string       `gorm:"type:text" json:"-"`
	PartialContent   string       `gorm:"type:text" json:"partial_content"`
	ModelRequests    int          `json:"model_requests"`
	ToolExecutions   int          `json:"tool_executions"`
	PromptTokens     *int         `json:"prompt_tokens"`
	CompletionTokens *int         `json:"completion_tokens"`
	ContextEstimate  int          `json:"context_estimate"`
	ErrorCode        string       `json:"error_code"`
	ErrorMessage     string       `json:"error_message"`
	LeaseUntil       time.Time    `gorm:"index" json:"-"`
	CreatedAt        time.Time    `json:"created_at"`
	FinishedAt       *time.Time   `json:"finished_at"`
}
type AgentToolCall struct {
	ID             uint       `gorm:"primaryKey" json:"id"`
	ConversationID uint       `gorm:"index" json:"conversation_id"`
	RunID          uint       `gorm:"index;uniqueIndex:run_provider_call" json:"run_id"`
	Run            AgentRun   `gorm:"foreignKey:RunID" json:"-"`
	ProviderCallID string     `gorm:"uniqueIndex:run_provider_call" json:"provider_call_id"`
	Name           string     `json:"name"`
	Label          string     `json:"label"`
	ArgumentsJSON  string     `gorm:"type:text" json:"-"`
	ResultJSON     string     `gorm:"type:text" json:"-"`
	Status         string     `json:"status"`
	ErrorCode      string     `json:"error_code"`
	ErrorMessage   string     `json:"error_message"`
	StartedAt      *time.Time `json:"started_at"`
	DurationMS     int64      `json:"duration_ms"`
	CreatedAt      time.Time  `json:"created_at"`
	FinishedAt     *time.Time `json:"finished_at"`
}
type AgentToolCallView struct {
	ID             uint            `json:"id"`
	RunID          uint            `json:"run_id"`
	ProviderCallID string          `json:"provider_call_id"`
	Name           string          `json:"name"`
	Label          string          `json:"label"`
	Arguments      json.RawMessage `json:"arguments"`
	Result         json.RawMessage `json:"result,omitempty"`
	Status         string          `json:"status"`
	ErrorCode      string          `json:"error_code"`
	ErrorMessage   string          `json:"error_message"`
	DurationMS     int64           `json:"duration_ms"`
	CreatedAt      time.Time       `json:"created_at"`
}
type AgentRunView struct {
	AgentRun
	ToolCalls   []AgentToolCallView `json:"tool_calls"`
	PageContext json.RawMessage     `json:"page_context"`
}
type PersistentChatInput struct {
	Message         string      `json:"message"`
	ClientRequestID string      `json:"client_request_id"`
	RetryOfRunID    *uint       `json:"retry_of_run_id"`
	Context         ChatContext `json:"context"`
	MaxTokens       int         `json:"max_tokens,omitempty"`
	Temperature     *float64    `json:"temperature,omitempty"`
}
type ConversationSummary struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	ConversationID  uint      `gorm:"uniqueIndex:summary_version" json:"conversation_id"`
	Version         uint      `gorm:"uniqueIndex:summary_version" json:"version"`
	CoveredUntilSeq int64     `json:"covered_until_seq"`
	SummaryJSON     string    `gorm:"type:text" json:"-"`
	Method          string    `json:"method"`
	CreatedAt       time.Time `json:"created_at"`
}
