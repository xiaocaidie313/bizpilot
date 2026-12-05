package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/agent/llm"
	"bizpilot/internal/types"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

// OpenShopChatStream adapts the workspace contract without forwarding UI
// metadata or conversation labels to the model provider.
func (s *Service) OpenShopChatStream(ctx context.Context, shop uint, in types.ShopChatInput) (types.ChatStream, json.RawMessage, error) {
	if !in.Stream {
		return nil, nil, bad("此接口要求 stream=true")
	}
	if in.Context.ShopID != shop {
		return nil, nil, bad("context.shop_id 必须与路径中的 shop_id 一致")
	}
	if strings.TrimSpace(in.Context.Module) == "" || !strings.HasPrefix(in.Context.Path, "/") {
		return nil, nil, bad("context.module 和 context.path 必填，path 必须以 / 开头")
	}
	id := in.ConversationID
	if len(id) == 0 {
		var token [16]byte
		if _, err := rand.Read(token[:]); err != nil {
			return nil, nil, err
		}
		id, _ = json.Marshal(hex.EncodeToString(token[:]))
	} else {
		var value any
		if json.Unmarshal(id, &value) != nil {
			return nil, nil, bad("conversation_id 必须是字符串或数字")
		}
		switch v := value.(type) {
		case string:
			if strings.TrimSpace(v) == "" || len(v) > 128 {
				return nil, nil, bad("conversation_id 必须是 1 到 128 字节的字符串")
			}
		case float64:
			// JSON numbers are already finite. Preserve their original encoding.
		default:
			return nil, nil, bad("conversation_id 必须是字符串或数字")
		}
	}
	if err := validateChat(in.ChatInput); err != nil {
		return nil, nil, err
	}
	for _, message := range in.Messages {
		if message.Role != llm.RoleUser && message.Role != llm.RoleAssistant {
			return nil, nil, bad("经营助手历史只接收 user 和 assistant 消息")
		}
	}
	if err := s.checkInventorySignalContext(ctx, shop, in.Context.InventorySignal); err != nil {
		return nil, nil, err
	}
	stream, err := s.openInventoryStream(ctx, shop, in)
	return stream, id, err
}

func validateChat(in types.ChatInput) error {
	if len(in.Messages) == 0 {
		return bad("messages 不能为空")
	}
	for _, message := range in.Messages {
		if message.Role != llm.RoleUser && message.Role != llm.RoleAssistant && message.Role != llm.RoleSystem {
			return bad("messages.role 只支持 system、user、assistant")
		}
		if strings.TrimSpace(message.Content) == "" {
			return bad("messages.content 不能为空")
		}
	}
	if in.MaxTokens < 0 {
		return bad("max_tokens 不能为负数")
	}
	if t := in.Temperature; t != nil && (math.IsNaN(*t) || math.IsInf(*t, 0) || *t < 0 || *t > 2) {
		return bad("temperature 必须在 0 到 2 之间")
	}
	if in.StreamOptions != nil && !in.Stream {
		return bad("stream_options 仅用于流式请求")
	}
	return nil
}
func (s *Service) Chat(ctx context.Context, in types.ChatInput) (*llm.ChatResponse, error) {
	if err := validateChat(in); err != nil {
		return nil, err
	}
	if s.chat == nil {
		return nil, chatUnavailable()
	}
	response, err := s.chat.Chat(ctx, in.LLMRequest())
	if err != nil {
		return nil, ChatError(err)
	}
	return response, nil
}
func (s *Service) OpenChatStream(ctx context.Context, in types.ChatInput) (types.ChatStream, error) {
	if err := validateChat(in); err != nil {
		return nil, err
	}
	if s.chat == nil {
		return nil, chatUnavailable()
	}
	stream, err := s.chat.OpenStream(ctx, in)
	if err != nil {
		return nil, ChatError(err)
	}
	return stream, nil
}
func chatUnavailable() error {
	return &types.BusinessError{Status: 503, Code: "MODEL_NOT_CONFIGURED", Message: "模型未配置，请检查 agent/.env"}
}

// 模型错误----只返回可处理的错误码 不向客户端暴露密钥和上游诊断正文
func ChatError(err error) error {
	var business *types.BusinessError
	if errors.As(err, &business) {
		return business
	}
	var limit *inventory.LimitError
	if errors.As(err, &limit) {
		maximum := limit.Maximum
		if maximum == 0 {
			maximum = inventory.MaxModelRequests
		}
		message := fmt.Sprintf("本轮分析达到模型请求上限（%d 次），已停止。已查询的依据保留在对话中", maximum)
		if limit.Resource == "tool_calls" {
			maximum = limit.Maximum
			if maximum == 0 {
				maximum = inventory.MaxToolCalls
			}
			message = fmt.Sprintf("本轮分析达到工具调用上限（%d 次），已停止。已查询的依据保留在对话中", maximum)
		}
		return &types.BusinessError{Status: 422, Code: "AGENT_LIMIT_REACHED", Message: message}
	}
	if errors.Is(err, inventory.ErrToolProtocol) {
		return &types.BusinessError{Status: 502, Code: "AGENT_TOOL_PROTOCOL_ERROR", Message: "模型未正确提交工具调用，未确认保存成功；已查询依据保留，请重新生成或查看已有草稿"}
	}
	if errors.Is(err, inventory.ErrEmptyResponse) {
		return &types.BusinessError{Status: 502, Code: "AGENT_EMPTY_RESPONSE", Message: "模型未返回正文或工具调用，自动恢复后仍未完成；已查询依据保留，尚未保存的方案不会视为已完成"}
	}
	if errors.Is(err, inventory.ErrOutputTruncated) {
		return &types.BusinessError{Status: 502, Code: "AGENT_OUTPUT_TRUNCATED", Message: "模型输出被截断，自动恢复后仍未完成；已查询依据保留，草稿保存未获成功确认，可重新生成"}
	}
	if errors.Is(err, inventory.ErrMissingOpportunityEvidence) {
		return &types.BusinessError{Status: 502, Code: "OPPORTUNITY_EVIDENCE_REQUIRED", Message: "本轮尚未读取该机会的最新依据，调查未完成；请重试核对证据"}
	}
	if errors.Is(err, inventory.ErrInvalidResponse) {
		return &types.BusinessError{Status: 502, Code: "AGENT_INVALID_RESPONSE", Message: "分析未返回完整答案，已查询的依据保留在对话中"}
	}
	if errors.Is(err, inventory.ErrMissingProductEvidence) {
		return &types.BusinessError{Status: 502, Code: "AGENT_MISSING_EVIDENCE", Message: "本次调查未取得目标商品的最新信息，已停止回答。已完成的查询依据仍保留，可重新生成"}
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &types.BusinessError{Status: 504, Code: "MODEL_TIMEOUT", Message: "模型响应超时，请稍后重试"}
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return &types.BusinessError{Status: 502, Code: "MODEL_STREAM_INTERRUPTED", Message: "模型响应意外中断，请重试"}
	}
	if errors.Is(err, types.ErrModelProtocol) {
		return &types.BusinessError{Status: 502, Code: "MODEL_INVALID_RESPONSE", Message: "模型返回了无效的响应"}
	}
	status := 0
	var transport *types.ModelHTTPError
	var upstream *llm.APIError
	var agentProvider *inventory.ProviderError
	if errors.As(err, &agentProvider) {
		status = agentProvider.Status
	}
	if errors.As(err, &transport) {
		status = transport.Status
	}
	if errors.As(err, &upstream) {
		status = upstream.StatusCode
	}
	if status == 429 {
		return &types.BusinessError{Status: 429, Code: "MODEL_RATE_LIMITED", Message: "模型请求过于频繁，请稍后重试"}
	}
	if status == 402 {
		return &types.BusinessError{Status: 402, Code: "MODEL_INSUFFICIENT_BALANCE", Message: "模型账户余额不足，请补充额度后重试"}
	}
	if status == 401 || status == 403 || status == 404 {
		return &types.BusinessError{Status: 502, Code: "MODEL_CONFIGURATION_ERROR", Message: "模型服务认证或模型配置无效，请检查服务端配置"}
	}
	if status != 0 {
		return &types.BusinessError{Status: 502, Code: "MODEL_UPSTREAM_ERROR", Message: "模型服务暂时无法处理请求"}
	}
	var execution *inventory.ExecutionError
	if errors.As(err, &execution) {
		return &types.BusinessError{Status: 502, Code: "AGENT_RUN_FAILED", Message: "本轮分析未完成，已查询的依据保留在对话中，请调整问题后重试"}
	}
	return &types.BusinessError{Status: 502, Code: "MODEL_CONNECTION_FAILED", Message: "无法连接模型服务，请稍后重试"}
}
